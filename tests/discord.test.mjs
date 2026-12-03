import { test } from "node:test";
import assert from "node:assert/strict";
import {
  discordRequest,
  DiscordError,
  registrationError,
  toBase64,
  fromBase64,
} from "../src/app/discord.ts";
test("preserve rate limit and capacity error classification without retrying", async () => {
  for (const [status, code] of [
    [429, undefined],
    [403, 50013],
    [400, 30008],
  ]) {
    let calls = 0;
    await assert.rejects(
      discordRequest("/test", {}, async () => {
        calls++;
        return Response.json({ code }, { status });
      }),
      (error) => {
        assert.ok(error instanceof DiscordError);
        assert.equal(error.status, status);
        assert.equal(error.code, code);
        assert.equal(registrationError(error).uncertain, false);
        return true;
      },
    );
    assert.equal(calls, 1);
  }
});
test("network and server failures are uncertain and not retryable", async () => {
  for (const fetcher of [
    async () => {
      throw new Error("network");
    },
    async () => new Response("failure", { status: 502 }),
  ]) {
    await assert.rejects(discordRequest("/test", {}, fetcher), (error) => {
      assert.equal(registrationError(error).uncertain, true);
      return true;
    });
  }
});
test("PNG storage roundtrip works beyond the spread argument size limit", () => {
  const data = Uint8Array.from({ length: 256 * 1024 }, (_, i) => i % 256);
  assert.deepEqual(fromBase64(toBase64(data)), data);
});
