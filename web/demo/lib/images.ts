// Responsive image helper for edigo asset URLs: the asset pipeline accepts
// w/format query params, so a single source URL expands into a srcset.

const WIDTHS = [480, 768, 1280, 1920];

export function assetSrcSet(url: string): string {
  return WIDTHS.map((w) => `${url}?w=${w}&format=auto ${w}w`).join(", ");
}
