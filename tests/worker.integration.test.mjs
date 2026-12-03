import { test } from "node:test";
import assert from "node:assert/strict";
import { createRequire } from "node:module";
import { readFileSync, readdirSync } from "node:fs";
import { resolve } from "node:path";
import { generateKeyPairSync, sign } from "node:crypto";
const require = createRequire(import.meta.url);
const { Miniflare, convertV4MiniflareOptions } = createRequire(
  require.resolve("wrangler/package.json"),
)("miniflare");

test("signed Discord interactions render, edit, and register only once in the Worker runtime", async () => {
  const { publicKey, privateKey } = generateKeyPairSync("ed25519");
  const key = publicKey.export({ type: "spki", format: "der" }).subarray(-32).toString("hex");
  const calls = [];
  const directory = resolve("build/bundle");
  const modules = readdirSync(directory)
    .sort((a, b) => (a === "worker.js" ? -1 : b === "worker.js" ? 1 : 0))
    .filter((file) => /\.(m?js|wasm|otf)$/.test(file))
    .map((file) => ({
      type: file.endsWith(".wasm") ? "CompiledWasm" : file.endsWith(".otf") ? "Data" : "ESModule",
      path: resolve(directory, file),
      contents: readFileSync(resolve(directory, file)),
    }));
  const mf = new Miniflare(
    convertV4MiniflareOptions({
      modules,
      modulesRoot: directory,
      compatibilityDate: "2026-11-25",
      d1Databases: ["DB"],
      bindings: {
        DISCORD_APPLICATION_ID: "123456789012345678",
        DISCORD_PUBLIC_KEY: key,
        DISCORD_BOT_TOKEN: "test-only-token",
      },
      outboundService: async (request) => {
        const path = new URL(request.url).pathname;
        calls.push({
          path,
          body: request.headers.get("content-type")?.startsWith("application/json")
            ? await request.json()
            : await request.formData(),
        });
        if (path === "/api/v10/guilds/guild/emojis")
          return Response.json({ id: "987654321098765432", name: "roger" });
        return Response.json({ id: "preview" });
      },
    }),
  );
  try {
    const db = await mf.getD1Database("DB");
    await db.exec(readFileSync("migrations/0001_sessions.sql", "utf8").replaceAll("\n", " "));
    let sequence = 100000000000000000n;
    async function send(type, data, extra = {}) {
      const payload = {
        id: String(sequence++),
        application_id: "123456789012345678",
        type,
        guild_id: "guild",
        token: "test-only-interaction",
        app_permissions: "8796093022208",
        member: { user: { id: "user" }, permissions: "8796093022208" },
        data,
        ...extra,
      };
      const raw = JSON.stringify(payload);
      const stamp = String(Math.floor(Date.now() / 1000));
      const signature = sign(null, Buffer.from(stamp + raw), privateKey).toString("hex");
      const response = await mf.dispatchFetch("http://worker/interactions", {
        method: "POST",
        headers: {
          "content-type": "application/json",
          "x-signature-ed25519": signature,
          "x-signature-timestamp": stamp,
        },
        body: raw,
      });
      assert.equal(response.status, 200);
      return { payload, result: await response.json() };
    }
    assert.equal((await send(1, {})).result.type, 1);
    const bad = await mf.dispatchFetch("http://worker/interactions", {
      method: "POST",
      body: "{}",
    });
    assert.equal(bad.status, 401);
    assert.equal((await send(2, { name: "emoji" })).result.type, 9);
    const created = await send(5, {
      custom_id: "create",
      components: [
        { type: 18, component: { type: 4, custom_id: "text", value: "了解" } },
        { type: 18, component: { type: 4, custom_id: "name", value: "roger" } },
      ],
    });
    assert.equal(created.result.type, 5);
    const sid = created.payload.id;
    async function settled(state) {
      for (let n = 0; n < 750; n++) {
        const row = await db.prepare("SELECT * FROM sessions WHERE id = ?").bind(sid).first();
        if (row?.state === state) return row;
        await new Promise((resolve) => setTimeout(resolve, 20));
      }
      const row = await db.prepare("SELECT state FROM sessions WHERE id = ?").bind(sid).first();
      assert.fail(
        `session did not reach ${state}: ${JSON.stringify({ row, paths: calls.map((c) => c.path) })}`,
      );
    }
    let row = await settled("ready");
    assert.ok(row.png);
    assert.equal(row.revision, 0);
    const image = Buffer.from(row.png, "base64");
    assert.equal(image.toString("hex", 0, 8), "89504e470d0a1a0a");
    assert.equal(image.readUInt32BE(16), 128);
    assert.equal(image.readUInt32BE(20), 128);
    const denied = await send(
      3,
      { custom_id: `register:${sid}:0` },
      { member: { user: { id: "other" }, permissions: "8796093022208" } },
    );
    assert.equal(denied.result.type, 4);
    const updates = await Promise.all([
      send(3, { custom_id: `color:${sid}:0`, values: ["#ef4444"] }),
      send(3, { custom_id: `color:${sid}:0`, values: ["#ef4444"] }),
    ]);
    assert.deepEqual(updates.map(({ result }) => result.type).sort(), [4, 6]);
    row = await settled("ready");
    assert.equal(row.revision, 1);
    assert.notEqual(row.png, image.toString("base64"));
    const stale = await send(3, { custom_id: `register:${sid}:0` });
    assert.equal(stale.result.type, 4);
    const registered = await send(3, { custom_id: `register:${sid}:1` });
    assert.equal(registered.result.type, 6);
    await settled("registered");
    const duplicate = await send(3, { custom_id: `register:${sid}:1` });
    assert.equal(duplicate.result.type, 4);
    assert.equal(calls.filter((c) => c.path.endsWith("/emojis")).length, 1);
    const preview = calls.find((c) => typeof c.body.get === "function");
    assert.ok(preview, "preview must reach Discord");
    assert.equal(preview.body.get("files[0]").type, "image/png");
    const previewData = JSON.parse(preview.body.get("payload_json"));
    assert.deepEqual(previewData.allowed_mentions.parse, []);
    assert.equal(previewData.attachments[0].filename, "emoji.png");
    const createCall = calls.find((c) => c.path.endsWith("/emojis"));
    assert.ok(createCall.body.image.startsWith("data:image/png;base64,"));
  } finally {
    await mf.dispose();
  }
});
