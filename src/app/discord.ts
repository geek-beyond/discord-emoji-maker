import type { Envelope } from "./types";

const api = "https://discord.com/api/v10";
export class DiscordError extends Error {
  status: number;
  code?: number;
  uncertain: boolean;
  constructor(status: number, code?: number, uncertain = false) {
    super("Discord request failed");
    this.status = status;
    this.code = code;
    this.uncertain = uncertain;
  }
}
export async function discordRequest(
  path: string,
  init: RequestInit,
  fetcher: typeof fetch = fetch,
): Promise<Response> {
  let response: Response;
  try {
    response = await fetcher(`${api}${path}`, { ...init, signal: AbortSignal.timeout(12_000) });
  } catch {
    throw new DiscordError(0, undefined, true);
  }
  if (response.ok) return response;
  const data = (await response.json().catch(() => ({}))) as { code?: number };
  throw new DiscordError(response.status, data.code, response.status >= 500);
}
export function registrationError(error: unknown): { message: string; uncertain: boolean } {
  if (!(error instanceof DiscordError) || error.uncertain) {
    return {
      message:
        "登録結果を確認できませんでした。サーバーの絵文字一覧を確認してください。重複を避けるため、この画面から再登録はできません。",
      uncertain: true,
    };
  }
  let message = "登録できませんでした。入力とサーバーの設定を確認してから再試行してください。";
  if (error.status === 403) message = "Botの絵文字作成権限を確認してください。";
  else if (error.code === 30008) message = "サーバーの絵文字登録枠がいっぱいです。";
  else if (error.status === 429)
    message = "Discordの登録制限に達しました。しばらく待ってから再試行してください。";
  else if (error.status === 401) message = "Botの認証設定を確認してください。";
  return { message, uncertain: false };
}
export function toBase64(bytes: Uint8Array): string {
  let binary = "";
  for (let offset = 0; offset < bytes.length; offset += 0x8000)
    binary += String.fromCharCode(...bytes.subarray(offset, offset + 0x8000));
  return btoa(binary);
}
export function fromBase64(value: string): Uint8Array {
  return Uint8Array.from(atob(value), (char) => char.charCodeAt(0));
}
export async function editOriginal(
  i: Envelope,
  data: Record<string, unknown>,
  png?: Uint8Array,
): Promise<void> {
  const payload = {
    ...data,
    allowed_mentions: { parse: [] },
    attachments: png ? [{ id: 0, filename: "emoji.png" }] : [],
  };
  let body: BodyInit;
  let headers: Record<string, string> | undefined;
  if (png) {
    const form = new FormData();
    form.set("payload_json", JSON.stringify(payload));
    form.set("files[0]", new Blob([new Uint8Array(png)], { type: "image/png" }), "emoji.png");
    body = form;
  } else {
    body = JSON.stringify(payload);
    headers = { "Content-Type": "application/json" };
  }
  await discordRequest(`/webhooks/${i.application_id}/${i.token}/messages/@original`, {
    method: "PATCH",
    headers,
    body,
  });
}
export async function createEmoji(
  token: string,
  guildId: string,
  name: string,
  image: string,
): Promise<{ id: string; name: string }> {
  const response = await discordRequest(`/guilds/${guildId}/emojis`, {
    method: "POST",
    headers: { Authorization: `Bot ${token}`, "Content-Type": "application/json" },
    body: JSON.stringify({ name, image: `data:image/png;base64,${image}` }),
  });
  // A malformed success response also has an uncertain outcome. Never auto-retry.
  const value = (await response.json()) as { id?: string; name?: string };
  if (!value.id || !value.name) throw new DiscordError(0, undefined, true);
  return { id: value.id, name: value.name };
}
