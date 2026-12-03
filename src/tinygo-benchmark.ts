import "./vendor/tinygo-wasm-exec.js";
import module from "../go-renderer/renderer-tinygo.wasm";
import fontData from "../assets/NotoSansJP-Bold.otf";
interface GoRuntime {
  importObject: WebAssembly.Imports;
  run(instance: WebAssembly.Instance): Promise<void>;
}
declare const Go: { new (): GoRuntime };
declare const goRenderEmoji: (text: string, font: Uint8Array) => Uint8Array | string;
let initialization: Promise<void> | undefined;
let count = 0;
const cases = [
  "了解",
  "Hello123",
  "あいうえおかきくけこ\nさしすせそたちつてと\nなにぬねのはひふへほ",
];
export default {
  async fetch(request: Request): Promise<Response> {
    const id = Number(new URL(request.url).searchParams.get("case") ?? 0);
    const text = cases[id];
    if (!text) return new Response("Invalid case", { status: 400 });
    const cold = count++ === 0;
    initialization ??= (async () => {
      const go = new Go();
      const instance = await WebAssembly.instantiate(module, go.importObject);
      void go.run(instance);
    })();
    await initialization;
    const png = goRenderEmoji(text, new Uint8Array(fontData));
    if (typeof png === "string") throw new Error(png);
    console.log(JSON.stringify({ mode: "go", case: id, cold, bytes: png.length }));
    return new Response(new Uint8Array(png), {
      headers: { "content-type": "image/png", "x-cold": String(cold) },
    });
  },
};
