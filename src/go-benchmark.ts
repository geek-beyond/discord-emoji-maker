import "./vendor/go-wasm-exec.js";
import module from "../go-renderer/renderer.wasm";
import fontData from "../assets/NotoSansJP-Bold.otf";
interface GoRuntime {
  importObject: WebAssembly.Imports;
  run(instance: WebAssembly.Instance): Promise<void>;
}
declare const Go: { new (): GoRuntime };
declare const goRenderEmoji: (text: string, font: Uint8Array) => Uint8Array | string;
declare const goBenchEmoji: (
  text: string,
  font: Uint8Array,
  stage: string,
  repeats: number,
) => number | string;
let fontLoaded = false;
let initialization: Promise<void> | undefined;
let count = 0;
const cases = [
  "了解",
  "Hello123",
  "あいうえおかきくけこ\nさしすせそたちつてと\nなにぬねのはひふへほ",
];
export default {
  async fetch(request: Request): Promise<Response> {
    const params = new URL(request.url).searchParams;
    const id = Number(params.get("case") ?? 0);
    const stage = params.get("stage") ?? "full";
    const repeats = Number(params.get("repeats") ?? 0);
    if (
      ![
        "boot",
        "noop",
        "copy",
        "parse",
        "layout",
        "draw",
        "outline",
        "composite",
        "png",
        "transfer",
        "full",
      ].includes(stage) ||
      !Number.isInteger(repeats) ||
      repeats < 0 ||
      repeats > 100 ||
      (stage === "copy" && repeats > 5)
    )
      return new Response("Invalid benchmark", { status: 400 });
    const text = cases[id];
    if (!text) return new Response("Invalid case", { status: 400 });
    const cold = count++ === 0;
    initialization ??= (async () => {
      const go = new Go();
      const instance = await WebAssembly.instantiate(module, go.importObject);
      void go.run(instance);
    })();
    await initialization;
    if (stage !== "full") {
      const fontCold = !fontLoaded;
      const value =
        stage === "boot" ? 0 : goBenchEmoji(text, new Uint8Array(fontData), stage, repeats);
      if (typeof value === "string") throw new Error(value);
      if (!["boot", "noop", "copy"].includes(stage)) fontLoaded = true;
      console.log(JSON.stringify({ mode: "go-stages", case: id, stage, repeats, cold, fontCold }));
      return Response.json({ stage, repeats, cold, fontCold });
    }
    const png = goRenderEmoji(text, new Uint8Array(fontData));
    if (typeof png === "string") throw new Error(png);
    console.log(JSON.stringify({ mode: "go", case: id, cold, bytes: png.length }));
    return new Response(new Uint8Array(png), {
      headers: { "content-type": "image/png", "x-cold": String(cold) },
    });
  },
};
