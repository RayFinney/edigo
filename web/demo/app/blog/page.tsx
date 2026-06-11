import Link from "next/link";
import { draftMode } from "next/headers";
import { fetchStories, type Story } from "@edigo/sdk-react";
import { assetSrcSet, assetUrl } from "../../lib/images";
import { SiteFooter, SiteHeader } from "../../components/chrome";

export const dynamic = "force-dynamic";

function str(value: unknown): string {
  return typeof value === "string" ? value : "";
}

function formatDate(iso: string | null | undefined, lang?: string): string {
  if (!iso) return "";
  return new Intl.DateTimeFormat(lang === "de" ? "de-DE" : "en-US", { dateStyle: "long" }).format(new Date(iso));
}

function PostCard({ story, lang }: { story: Story; lang?: string }) {
  const cover = assetUrl(story.content.cover);
  const href = `/${story.full_slug}${lang === "de" ? "?lang=de" : ""}`;
  return (
    <Link
      href={href}
      className="group overflow-hidden rounded-2xl border border-slate-200 bg-white shadow-sm transition-shadow hover:shadow-md"
    >
      {cover !== "" ? (
        <img
          src={`${cover}?w=768&format=auto`}
          srcSet={assetSrcSet(cover)}
          sizes="(min-width: 768px) 50vw, 100vw"
          alt=""
          className="aspect-video w-full object-cover"
        />
      ) : null}
      <div className="p-6">
        <p className="text-xs text-slate-500">{formatDate(story.published_at, lang)}</p>
        <h2 className="mt-2 text-xl font-semibold tracking-tight text-slate-900 group-hover:underline">
          {str(story.content.title)}
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-slate-600">{str(story.content.excerpt)}</p>
      </div>
    </Link>
  );
}

export default async function BlogIndex(props: { searchParams: Promise<{ lang?: string | string[] }> }) {
  const search = await props.searchParams;
  const lang = typeof search.lang === "string" ? search.lang : undefined;
  const { isEnabled: draft } = await draftMode();

  const baseUrl = process.env.EDIGO_BASE_URL;
  const token = draft ? process.env.EDIGO_PREVIEW_TOKEN : process.env.EDIGO_DELIVERY_TOKEN;

  let stories: Story[] = [];
  if (baseUrl && token) {
    try {
      const list = await fetchStories({
        baseUrl,
        token,
        version: draft ? "draft" : "published",
        language: lang,
        startsWith: "blog/",
        contentType: "blog-post",
        perPage: 100,
      });
      stories = list.stories.toSorted((a, b) => (b.published_at ?? "").localeCompare(a.published_at ?? ""));
    } catch {
      stories = [];
    }
  }

  return (
    <>
      <SiteHeader path="/blog" lang={lang} />
      <main className="mx-auto max-w-6xl px-6 py-16">
        <h1 className="text-4xl font-bold tracking-tight text-slate-900">Blog</h1>
        <p className="mt-3 text-slate-600">
          {lang === "de" ? "Neuigkeiten und Notizen aus dem edigo-Projekt." : "News and notes from the edigo project."}
        </p>
        {stories.length > 0 ? (
          <div className="mt-12 grid gap-8 md:grid-cols-2">
            {stories.map((story) => (
              <PostCard key={story.uuid} story={story} lang={lang} />
            ))}
          </div>
        ) : (
          <p className="mt-12 text-slate-500">
            {lang === "de" ? "Noch keine Beiträge veröffentlicht." : "No posts published yet."}
          </p>
        )}
      </main>
      <SiteFooter lang={lang} />
    </>
  );
}
