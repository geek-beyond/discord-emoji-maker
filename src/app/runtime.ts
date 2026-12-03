import "../../build/wasm_exec.js";
import module from "../../build/bot.wasm";
import font from "../../assets/NotoSansJP-Bold.otf";
import type { Effect, Session } from "./types";
interface GoRuntime {
  importObject: WebAssembly.Imports;
  run(instance: WebAssembly.Instance): Promise<void>;
}
declare const Go: { new (): GoRuntime };
declare const emojiVerify: (
  body: string,
  key: string,
  signature: string,
  timestamp: string,
  now: number,
) => boolean;
declare const emojiHandle: (body: string, session: string, now: number) => string;
declare const emojiView: (session: string) => string;
declare const emojiRender: (session: string, font: Uint8Array) => string | Uint8Array;
let ready: Promise<void> | undefined;
export async function initialize(): Promise<void> {
  ready ??= (async () => {
    const go = new Go();
    const instance = await WebAssembly.instantiate(module, go.importObject);
    // Go remains suspended in main, and its callbacks are retained for this isolate.
    void go.run(instance).catch(() => {
      ready = undefined;
    });
  })();
  await ready;
}
export function verify(body: string, key: string, signature: string, timestamp: string): boolean {
  return emojiVerify(body, key, signature, timestamp, Math.floor(Date.now() / 1000));
}
export function handle(body: string, stored?: string): Effect {
  const result = JSON.parse(
    emojiHandle(body, stored ?? "", Math.floor(Date.now() / 1000)),
  ) as Effect & { error?: string };
  if (result.error) throw new Error("Invalid interaction");
  return result;
}
export function view(session: Session): Record<string, unknown> {
  return JSON.parse(emojiView(JSON.stringify(session))) as Record<string, unknown>;
}
export function render(session: Session): Uint8Array {
  const output = emojiRender(JSON.stringify(session), new Uint8Array(font));
  if (typeof output === "string") throw new Error(output);
  return output;
}
