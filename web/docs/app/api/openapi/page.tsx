import { readFile } from "node:fs/promises";
import path from "node:path";
import { load } from "js-yaml";

export const dynamic = "force-dynamic";

// Same fixed path as the /openapi.yaml route handler.
const specFile = path.resolve(process.cwd(), "..", "..", "docs", "api", "openapi.yaml");

const METHODS = ["get", "post", "put", "patch", "delete"] as const;

interface Operation {
  method: string;
  path: string;
  summary: string;
}

export default async function OpenApiPage() {
  const spec = load(await readFile(specFile, "utf8")) as {
    info?: { title?: string; version?: string };
    tags?: { name: string; description?: string }[];
    paths?: Record<string, Record<string, { tags?: string[]; summary?: string }>>;
  };

  const groups = new Map<string, Operation[]>();
  for (const [route, item] of Object.entries(spec.paths ?? {})) {
    for (const method of METHODS) {
      const op = item[method];
      if (!op) continue;
      const tag = op.tags?.[0] ?? "Other";
      if (!groups.has(tag)) groups.set(tag, []);
      groups.get(tag)!.push({ method: method.toUpperCase(), path: route, summary: op.summary ?? "" });
    }
  }
  // Section order follows the spec's tag list; unlisted tags go last.
  const tagOrder = (spec.tags ?? []).map((t) => t.name);
  const sections = [...groups.entries()].sort(
    (a, b) =>
      (tagOrder.indexOf(a[0]) + 1 || tagOrder.length + 1) -
      (tagOrder.indexOf(b[0]) + 1 || tagOrder.length + 1),
  );
  const descriptions = new Map((spec.tags ?? []).map((t) => [t.name, t.description ?? ""]));

  return (
    <article className="doc">
      <h1>
        {spec.info?.title ?? "OpenAPI"} <small className="spec-version">v{spec.info?.version}</small>
      </h1>
      <p>
        Machine-readable spec: <a href="/openapi.yaml">Download openapi.yaml</a>
      </p>
      {sections.map(([tag, ops]) => (
        <section key={tag}>
          <h2>{tag}</h2>
          {descriptions.get(tag) ? <p>{descriptions.get(tag)}</p> : null}
          <ul className="op-list">
            {ops.map((op) => (
              <li key={op.method + op.path} className="op">
                <span className={`method method-${op.method.toLowerCase()}`}>{op.method}</span>
                <code>{op.path}</code>
                <span className="op-summary">{op.summary}</span>
              </li>
            ))}
          </ul>
        </section>
      ))}
    </article>
  );
}
