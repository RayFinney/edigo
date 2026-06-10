import { createElement, type ComponentType, type ReactElement } from "react";

export interface Blok {
  component?: string;
  _uid?: string;
  [key: string]: unknown;
}

export interface BlokComponentProps {
  blok: Blok;
  components: ComponentMap;
}

// Mapped components receive `components` back so they can recurse into
// nested blok arrays with <EdigoComponent> themselves.
export type ComponentMap = Record<string, ComponentType<BlokComponentProps>>;

function isDev(): boolean {
  return typeof process !== "undefined" && process.env?.NODE_ENV !== "production";
}

// Renders one blok through the component map. Dispatch is own-property only,
// so blok.component values like "constructor" never reach the prototype
// chain [B5]. Unknown components render a dev-visible placeholder (name as a
// text child — React escapes it) and nothing in production [B17].
export function EdigoComponent({ blok, components }: BlokComponentProps): ReactElement | null {
  if (blok === null || typeof blok !== "object" || typeof blok.component !== "string") return null;
  const name = blok.component;
  if (!Object.hasOwn(components, name)) {
    if (isDev()) {
      return createElement(
        "div",
        { style: { padding: "8px", border: "1px dashed #999", color: "#999", fontFamily: "monospace" } },
        `[edigo] unknown component: ${name}`,
      );
    }
    return null;
  }
  return createElement(components[name], { blok, components });
}
