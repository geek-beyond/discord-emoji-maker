import { initialize, verify, handle, view, render } from "./app/runtime";
import { readSession, claimSession, finishSession, purgeSessions } from "./app/sessions";
import { createEmoji, editOriginal, fromBase64, registrationError, toBase64 } from "./app/discord";
import type { Effect, Envelope, Session } from "./app/types";

function message(content: string): Record<string, unknown> {
  return { content, components: [], embeds: [] };
}
function ephemeral(content: string): Response {
  return Response.json({
    type: 4,
    data: { ...message(content), flags: 64, allowed_mentions: { parse: [] } },
  });
}
async function boundedBody(request: Request): Promise<string> {
  const reader = request.body?.getReader();
  if (!reader) return "";
  const chunks: Uint8Array[] = [];
  let length = 0;
  for (;;) {
    const { done, value } = await reader.read();
    if (done) break;
    length += value.byteLength;
    if (length > 32_768) {
      await reader.cancel();
      throw new RangeError("Body too large");
    }
    chunks.push(value);
  }
  const all = new Uint8Array(length);
  let offset = 0;
  for (const chunk of chunks) {
    all.set(chunk, offset);
    offset += chunk.length;
  }
  return new TextDecoder("utf-8", { fatal: true }).decode(all);
}
async function generate(i: Envelope, s: Session, env: Env): Promise<void> {
  let png: Uint8Array;
  try {
    png = render(s);
  } catch (error) {
    // The renderer's errors contain only validated input/font diagnostics.
    s.state = "failed";
    await finishSession(env.DB, s, "rendering", null);
    await editOriginal(
      i,
      message(
        `${error instanceof Error ? error.message : "画像生成に失敗しました。"}\n/emoji で作り直してください。`,
      ),
    );
    return;
  }
  s.state = "ready";
  if (!(await finishSession(env.DB, s, "rendering", toBase64(png)))) return;
  await editOriginal(i, view(s), png);
}
async function register(i: Envelope, s: Session, env: Env, png: string | null): Promise<void> {
  if (!png) {
    s.state = "failed";
    await finishSession(env.DB, s, "registering", null);
    await editOriginal(i, message("画像が見つかりません。/emoji で作り直してください。"));
    return;
  }
  let emoji: { id: string; name: string };
  try {
    emoji = await createEmoji(env.DISCORD_BOT_TOKEN, s.guildId, s.name, png);
  } catch (error) {
    const failure = registrationError(error);
    s.state = failure.uncertain ? "unknown" : "ready";
    await finishSession(env.DB, s, "registering", png);
    const data = failure.uncertain
      ? message(failure.message)
      : { ...view(s), content: failure.message };
    await editOriginal(i, data, failure.uncertain ? undefined : fromBase64(png));
    return;
  }
  // Once Discord has created the emoji, errors in persistence or preview updates
  // must never put the session back into a retryable state.
  s.state = "registered";
  await finishSession(env.DB, s, "registering", null);
  await editOriginal(i, message(`登録しました：<:${emoji.name}:${emoji.id}>`));
}
async function runEffect(i: Envelope, effect: Effect, env: Env, png: string | null): Promise<void> {
  const s = effect.session;
  if (!s) return;
  if (effect.action === "render") await generate(i, s, env);
  else if (effect.action === "register") await register(i, s, env, png);
  else if (effect.action === "cancel") await editOriginal(i, message("キャンセルしました。"));
}
export default {
  async fetch(request, env, ctx) {
    const path = new URL(request.url).pathname;
    if (path === "/health" && request.method === "GET") return Response.json({ status: "ok" });
    if (path !== "/interactions") return new Response("Not found", { status: 404 });
    if (request.method !== "POST")
      return new Response("Method not allowed", { status: 405, headers: { Allow: "POST" } });
    if (!env.DISCORD_PUBLIC_KEY || !env.DISCORD_APPLICATION_ID)
      return new Response("Not configured", { status: 503 });
    let raw: string;
    try {
      raw = await boundedBody(request);
    } catch (error) {
      return new Response("Invalid body", { status: error instanceof RangeError ? 413 : 400 });
    }
    const signature = request.headers.get("X-Signature-Ed25519");
    const timestamp = request.headers.get("X-Signature-Timestamp");
    if (!signature || !timestamp) return new Response("Invalid signature", { status: 401 });
    try {
      await initialize();
      if (!verify(raw, env.DISCORD_PUBLIC_KEY, signature, timestamp))
        return new Response("Invalid signature", { status: 401 });
      const i = JSON.parse(raw) as Envelope;
      if (i.application_id !== env.DISCORD_APPLICATION_ID)
        return new Response("Invalid application", { status: 401 });
      const sid = i.data?.custom_id?.split(":")[1];
      const stored = sid && /^\d{1,32}$/.test(sid) ? await readSession(env.DB, sid) : null;
      const effect = handle(raw, stored?.payload);
      if (effect.action && effect.session) {
        if (!(await claimSession(env.DB, effect.session, effect.expectedRevision)))
          return ephemeral("処理済み、または古い操作です。最新の画面を確認してください。");
        ctx.waitUntil(
          runEffect(i, effect, env, stored?.png ?? null).catch(() => {
            // Do not log webhook URLs, request bodies, tokens, or user text.
            console.error(
              JSON.stringify({
                event: "effect_failed",
                interactionId: i.id,
                action: effect.action,
              }),
            );
          }),
        );
      }
      return Response.json(effect.response);
    } catch {
      console.error(JSON.stringify({ event: "interaction_failed" }));
      return ephemeral("処理に失敗しました。少し待ってから /emoji でやり直してください。");
    }
  },
  async scheduled(_event, env, ctx) {
    ctx.waitUntil(purgeSessions(env.DB));
  },
} satisfies ExportedHandler<Env>;
