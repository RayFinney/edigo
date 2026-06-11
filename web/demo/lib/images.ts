// Image helpers for edigo asset values. A field may hold either a plain URL
// string (link fields) or the delivery-resolved asset ref object
// {id, filename, url, alt} (asset fields) — both shapes resolve here. The
// asset pipeline accepts w/format query params, so one source URL expands
// into a srcset.

const WIDTHS = [480, 768, 1280, 1920];

export function assetUrl(value: unknown): string {
  if (typeof value === "string") return value;
  if (typeof value === "object" && value !== null) {
    const url = (value as { url?: unknown }).url;
    if (typeof url === "string") return url;
  }
  return "";
}

export function assetAlt(value: unknown, fallback = ""): string {
  if (typeof value === "object" && value !== null) {
    const alt = (value as { alt?: unknown }).alt;
    if (typeof alt === "string" && alt !== "") return alt;
  }
  return fallback;
}

export function assetSrcSet(url: string): string {
  return WIDTHS.map((w) => `${url}?w=${w}&format=auto ${w}w`).join(", ");
}
