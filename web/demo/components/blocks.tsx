import { EdigoComponent, editable, type Blok, type BlokComponentProps, type ComponentMap } from "@edigo/sdk-react";

function PageBlock({ blok, components }: BlokComponentProps) {
  const body = Array.isArray(blok.body) ? (blok.body as Blok[]) : [];
  return (
    <article {...editable(blok)}>
      {body.map((child, i) => (
        <EdigoComponent key={typeof child._uid === "string" ? child._uid : i} blok={child} components={components} />
      ))}
    </article>
  );
}

function Hero({ blok }: BlokComponentProps) {
  const image = typeof blok.image === "string" ? blok.image : null;
  return (
    <section className="hero" {...editable(blok)}>
      {image !== null ? <img src={`${image}?w=1280&format=auto`} alt="" /> : null}
      <div className="hero-text">
        <h1>{String(blok.headline ?? "")}</h1>
        <p>{String(blok.tagline ?? "")}</p>
      </div>
    </section>
  );
}

function TextSection({ blok }: BlokComponentProps) {
  return (
    <section className="text-section" {...editable(blok)}>
      <h2>{String(blok.heading ?? "")}</h2>
      <p>{String(blok.body ?? "")}</p>
    </section>
  );
}

export const components: ComponentMap = {
  page: PageBlock,
  hero: Hero,
  "text-section": TextSection,
};

// The story root carries no component key (the content type lives on the
// story itself), so synthesize the root blok for the renderer.
export function rootBlok(story: { content_type: string; content: Record<string, unknown> }): Blok {
  return { ...story.content, component: story.content_type };
}
