import { readFile } from "node:fs/promises";
import path from "node:path";

export const dynamic = "force-dynamic";

// One fixed path, mirroring lib/docs.ts root resolution — never derived
// from the request.
const specFile = path.resolve(process.cwd(), "..", "..", "docs", "api", "openapi.yaml");

export async function GET() {
  const body = await readFile(specFile, "utf8");
  return new Response(body, {
    headers: { "content-type": "application/yaml; charset=utf-8" },
  });
}
