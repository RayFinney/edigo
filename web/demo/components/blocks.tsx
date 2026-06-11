import { EdigoComponent, editable, editableField, type Blok, type BlokComponentProps, type ComponentMap } from "@edigo/sdk-react";
import { assetAlt, assetSrcSet, assetUrl } from "../lib/images";

function str(value: unknown): string {
  return typeof value === "string" ? value : "";
}

function bloks(value: unknown): Blok[] {
  return Array.isArray(value) ? (value as Blok[]) : [];
}

function renderBloks(children: Blok[], components: ComponentMap) {
  return children.map((child, i) => (
    <EdigoComponent key={typeof child._uid === "string" ? child._uid : i} blok={child} components={components} />
  ));
}

function PageBlock({ blok, components }: BlokComponentProps) {
  return <article {...editable(blok)}>{renderBloks(bloks(blok.body), components)}</article>;
}

function Hero({ blok }: BlokComponentProps) {
  const image = assetUrl(blok.image);
  const cta = { label: str(blok.cta_label), link: str(blok.cta_link) };
  const secondary = { label: str(blok.secondary_cta_label), link: str(blok.secondary_cta_link) };
  return (
    <section className="relative isolate overflow-hidden bg-slate-950" {...editable(blok)}>
      {image !== "" ? (
        <img
          src={`${image}?w=1920&format=auto`}
          srcSet={assetSrcSet(image)}
          sizes="100vw"
          alt=""
          className="absolute inset-0 -z-10 h-full w-full object-cover"
        />
      ) : null}
      <div className="absolute inset-0 -z-10 bg-gradient-to-t from-slate-950/85 via-slate-950/45 to-slate-950/25" />
      <div className="mx-auto max-w-6xl px-6 py-28 md:py-40">
        <h1 {...editableField("headline")} className="max-w-3xl text-4xl font-bold tracking-tight text-white md:text-6xl">{str(blok.headline)}</h1>
        <p {...editableField("tagline")} className="mt-5 max-w-2xl text-lg text-slate-200 md:text-xl">{str(blok.tagline)}</p>
        {cta.label !== "" || secondary.label !== "" ? (
          <div className="mt-9 flex flex-wrap items-center gap-4">
            {cta.label !== "" ? (
              <a
                href={cta.link || "#"}
                className="rounded-full bg-accent-500 px-6 py-3 text-sm font-semibold text-white transition-colors hover:bg-accent-400"
              >
                {cta.label}
              </a>
            ) : null}
            {secondary.label !== "" ? (
              <a
                href={secondary.link || "#"}
                className="rounded-full px-6 py-3 text-sm font-semibold text-white ring-1 ring-white/40 transition-colors hover:bg-white/10"
              >
                {secondary.label}
              </a>
            ) : null}
          </div>
        ) : null}
      </div>
    </section>
  );
}

function FeatureGrid({ blok, components }: BlokComponentProps) {
  const heading = str(blok.heading);
  return (
    <section className="mx-auto max-w-6xl px-6 py-20" {...editable(blok)}>
      {heading !== "" ? (
        <h2 {...editableField("heading")} className="text-center text-3xl font-semibold tracking-tight text-slate-900">{heading}</h2>
      ) : null}
      <div className="mt-12 grid gap-6 sm:grid-cols-2 lg:grid-cols-3">
        {renderBloks(bloks(blok.features), components)}
      </div>
    </section>
  );
}

function Feature({ blok }: BlokComponentProps) {
  const icon = str(blok.icon);
  return (
    <div className="rounded-2xl border border-slate-200 bg-white p-6 shadow-sm" {...editable(blok)}>
      {icon !== "" ? (
        <div aria-hidden className="flex h-10 w-10 items-center justify-center rounded-lg bg-accent-50 text-xl">
          {icon}
        </div>
      ) : null}
      <h3 {...editableField("title")} className="mt-4 font-semibold text-slate-900">{str(blok.title)}</h3>
      <p {...editableField("body")} className="mt-2 text-sm leading-relaxed text-slate-600">{str(blok.body)}</p>
    </div>
  );
}

function Quote({ blok }: BlokComponentProps) {
  const attribution = str(blok.attribution);
  return (
    <section className="bg-slate-50" {...editable(blok)}>
      <figure className="mx-auto max-w-3xl px-6 py-20 text-center">
        <blockquote {...editableField("text")} className="text-2xl font-medium italic leading-snug text-slate-900 md:text-3xl">
          &ldquo;{str(blok.text)}&rdquo;
        </blockquote>
        {attribution !== "" ? <figcaption {...editableField("attribution")} className="mt-6 text-sm text-slate-500">— {attribution}</figcaption> : null}
      </figure>
    </section>
  );
}

function Cta({ blok }: BlokComponentProps) {
  const label = str(blok.button_label);
  return (
    <section className="bg-accent-600" {...editable(blok)}>
      <div className="mx-auto max-w-3xl px-6 py-20 text-center">
        <h2 {...editableField("heading")} className="text-3xl font-semibold tracking-tight text-white">{str(blok.heading)}</h2>
        <p {...editableField("body")} className="mt-4 text-accent-50">{str(blok.body)}</p>
        {label !== "" ? (
          <a
            href={str(blok.button_link) || "#"}
            className="mt-8 inline-block rounded-full bg-white px-6 py-3 text-sm font-semibold text-accent-700 transition-colors hover:bg-accent-50"
          >
            {label}
          </a>
        ) : null}
      </div>
    </section>
  );
}

function TextSection({ blok }: BlokComponentProps) {
  return (
    <section className="mx-auto max-w-2xl px-6 py-12" {...editable(blok)}>
      <h2 {...editableField("heading")} className="text-2xl font-semibold tracking-tight text-slate-900">{str(blok.heading)}</h2>
      <p {...editableField("body")} className="mt-4 leading-relaxed whitespace-pre-line text-slate-600">{str(blok.body)}</p>
    </section>
  );
}

function ImageBlock({ blok }: BlokComponentProps) {
  const image = assetUrl(blok.image);
  const caption = str(blok.caption);
  return (
    <figure className="mx-auto max-w-4xl px-6 py-10" {...editable(blok)}>
      {image !== "" ? (
        <img
          src={`${image}?w=1280&format=auto`}
          srcSet={assetSrcSet(image)}
          sizes="(min-width: 1024px) 896px, 100vw"
          alt={str(blok.alt) || assetAlt(blok.image)}
          className="w-full rounded-2xl"
        />
      ) : null}
      {caption !== "" ? <figcaption {...editableField("caption")} className="mt-3 text-center text-sm text-slate-500">{caption}</figcaption> : null}
    </figure>
  );
}

function BlogPost({ blok, components }: BlokComponentProps) {
  const cover = assetUrl(blok.cover);
  const excerpt = str(blok.excerpt);
  return (
    <article {...editable(blok)}>
      <div className="mx-auto max-w-4xl px-6 pt-12">
        {cover !== "" ? (
          <img
            src={`${cover}?w=1280&format=auto`}
            srcSet={assetSrcSet(cover)}
            sizes="(min-width: 1024px) 896px, 100vw"
            alt=""
            className="aspect-video w-full rounded-2xl object-cover"
          />
        ) : null}
        <h1 {...editableField("title")} className="mt-10 text-3xl font-bold tracking-tight text-slate-900 md:text-5xl">{str(blok.title)}</h1>
        {excerpt !== "" ? <p {...editableField("excerpt")} className="mt-4 text-lg text-slate-600">{excerpt}</p> : null}
      </div>
      <div className="pb-12">{renderBloks(bloks(blok.body), components)}</div>
    </article>
  );
}

export const components: ComponentMap = {
  page: PageBlock,
  hero: Hero,
  "feature-grid": FeatureGrid,
  feature: Feature,
  quote: Quote,
  cta: Cta,
  "text-section": TextSection,
  image: ImageBlock,
  "blog-post": BlogPost,
};

// The story root carries no component key (the content type lives on the
// story itself), so synthesize the root blok for the renderer.
export function rootBlok(story: { content_type: string; content: Record<string, unknown> }): Blok {
  return { ...story.content, component: story.content_type };
}
