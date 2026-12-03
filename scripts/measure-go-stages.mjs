import { writeFile } from "node:fs/promises";
const base = process.argv[2];
if (!base) throw new Error("Pass benchmark Worker URL");
const results = [];
const stages = [
  "boot",
  "copy",
  "parse",
  "layout",
  "draw",
  "outline",
  "composite",
  "png",
  "transfer",
];
for (let round = 0; round < 3; round++) {
  for (const stage of stages) {
    const cases = ["boot", "copy", "parse"].includes(stage) ? [0] : [0, 2];
    for (const id of cases) {
      const counts = stage === "boot" ? [0] : stage === "copy" ? [0, 3] : [0, 10];
      if (round % 2) counts.reverse();
      for (const n of counts) {
        const query = new URLSearchParams({
          stage,
          case: String(id),
          repeats: String(n),
          round: String(round),
          run: "stages-v2",
        });
        const response = await fetch(`${base}?${query}`, { signal: AbortSignal.timeout(15000) });
        const body = await response.text();
        await new Promise((resolve) => setTimeout(resolve, 650));
        results.push({ query: String(query), status: response.status, body });
      }
    }
  }
  console.log(`round ${round + 1}: ${results.length} requests`);
  await writeFile("benchmarks/go-stage-responses.json", JSON.stringify(results, null, 2) + "\n");
}
