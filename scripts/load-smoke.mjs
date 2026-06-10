// Delivery-path load smoke. For testing YOUR OWN stack only (local/dev) —
// never run this against production or third-party hosts (R21).
//
//   node scripts/load-smoke.mjs --url http://localhost:8080/cdn/v1/stories/home `
//        --token <delivery token> [--asset http://localhost:8080/cdn/v1/assets/<id>/<file>?w=640&format=auto] `
//        [--workers 8] [--requests 500]

import { performance } from "node:perf_hooks";

function arg(name, def) {
  const i = process.argv.indexOf("--" + name);
  return i !== -1 && process.argv[i + 1] !== undefined ? process.argv[i + 1] : def;
}

const url = arg("url", "http://localhost:8080/cdn/v1/stories/home");
const assetUrl = arg("asset", "");
const token = arg("token", "");
const workers = Number(arg("workers", "8"));
const total = Number(arg("requests", "500"));

const host = new URL(url).hostname;
if (!["localhost", "127.0.0.1", "[::1]", "::1"].includes(host) && !process.argv.includes("--remote")) {
  console.error("load-smoke: refusing non-localhost target without --remote (own stacks only, R21)");
  process.exit(1);
}

async function run(label, target, headers) {
  const durations = [];
  let errors = 0;
  let next = 0;
  const started = performance.now();
  await Promise.all(
    Array.from({ length: workers }, async () => {
      while (true) {
        const i = next++;
        if (i >= total) return;
        const t0 = performance.now();
        try {
          const res = await fetch(target, { headers });
          await res.arrayBuffer();
          if (res.status !== 200) errors++;
        } catch {
          errors++;
        }
        durations.push(performance.now() - t0);
      }
    }),
  );
  const wall = (performance.now() - started) / 1000;
  durations.sort((a, b) => a - b);
  const pct = (p) => durations[Math.min(durations.length - 1, Math.floor((p / 100) * durations.length))].toFixed(1);
  console.log(
    `${label}: ${total} requests, ${workers} workers, ${wall.toFixed(2)}s wall, ` +
      `${(total / wall).toFixed(0)} rps, p50 ${pct(50)}ms, p95 ${pct(95)}ms, p99 ${pct(99)}ms, errors ${errors}`,
  );
}

const headers = token !== "" ? { authorization: `Bearer ${token}` } : {};
await run("stories", url, headers);
if (assetUrl !== "") await run("asset-transform", assetUrl, {});
