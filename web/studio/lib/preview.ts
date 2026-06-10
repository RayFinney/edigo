import type { PreviewTarget } from "./types";

// Longest-prefix match over the space's preview targets (segment-boundary
// semantics like RBAC path rules; "" matches everything), then {slug}
// substitution. The home story maps to the empty path so root templates like
// …&slug=/{slug} resolve to …&slug=/ (V2).

function prefixMatches(fullSlug: string, prefix: string): boolean {
  if (prefix === "") return true;
  return fullSlug === prefix || fullSlug.startsWith(prefix + "/");
}

export interface ResolvedPreview {
  url: string;
  origin: string; // the pinned frame origin for the bridge
  target: PreviewTarget;
}

export function resolvePreviewUrl(targets: PreviewTarget[], fullSlug: string): ResolvedPreview | null {
  let best: PreviewTarget | null = null;
  for (const t of targets) {
    if (!prefixMatches(fullSlug, t.prefix)) continue;
    if (best === null || t.prefix.length > best.prefix.length) best = t;
  }
  if (best === null) return null;
  const slugPath = fullSlug === "home" ? "" : fullSlug;
  const url = best.template.replaceAll("{slug}", slugPath);
  let origin: string;
  try {
    origin = new URL(url).origin;
  } catch {
    return null;
  }
  return { url, origin, target: best };
}

// Client-side mirror of the server validation (server authoritative) [V1].
export function templateError(template: string): string | null {
  if (template === "") return "required";
  if (template.length > 500) return "max 500 chars";
  let u: URL;
  try {
    u = new URL(template);
  } catch {
    return "must be an absolute URL";
  }
  if (u.protocol !== "http:" && u.protocol !== "https:") return "must be http(s)";
  if (!template.includes("{slug}")) return "must contain {slug}";
  return null;
}

export function prefixError(prefix: string): string | null {
  if (prefix.length > 100) return "max 100 chars";
  if (!/^[a-z0-9-/]*$/.test(prefix)) return "must match [a-z0-9-/]*";
  return null;
}
