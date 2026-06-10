import { draftMode } from "next/headers";
import { notFound } from "next/navigation";
import { EdigoComponent, fetchStory, type Story } from "@edigo/sdk-react";
import ClientBridge from "../../components/ClientBridge";
import { components, rootBlok } from "../../components/blocks";
import { SiteFooter, SiteHeader } from "../../components/chrome";

export const dynamic = "force-dynamic";

function editorOrigins(): string[] {
  return (process.env.NEXT_PUBLIC_EDIGO_EDITOR_ORIGINS ?? "")
    .split(",")
    .map((s) => s.trim())
    .filter(Boolean);
}

function Setup({ note }: { note: string }) {
  return (
    <div className="mx-auto my-16 max-w-2xl rounded-2xl border border-slate-200 bg-white p-8 shadow-sm">
      <h1 className="text-2xl font-bold tracking-tight">edigo demo</h1>
      <p className="mt-3 text-slate-600">{note}</p>
      <p className="mt-3 leading-relaxed text-slate-600">
        Run <code className="rounded bg-slate-100 px-1.5 py-0.5 text-sm">pnpm --filter demo seed</code> against a
        running edigo (needs <code className="rounded bg-slate-100 px-1.5 py-0.5 text-sm">EDIGO_ROOT_TOKEN</code>),
        then start this app with the env lines it prints: <code className="rounded bg-slate-100 px-1.5 py-0.5 text-sm">EDIGO_BASE_URL</code>,{" "}
        <code className="rounded bg-slate-100 px-1.5 py-0.5 text-sm">EDIGO_DELIVERY_TOKEN</code>,{" "}
        <code className="rounded bg-slate-100 px-1.5 py-0.5 text-sm">EDIGO_PREVIEW_TOKEN</code>,{" "}
        <code className="rounded bg-slate-100 px-1.5 py-0.5 text-sm">EDIGO_PREVIEW_SECRET</code>.
      </p>
    </div>
  );
}

export default async function Page(props: {
  params: Promise<{ slug?: string[] }>;
  searchParams: Promise<{ lang?: string | string[] }>;
}) {
  const { slug } = await props.params;
  const search = await props.searchParams;
  const lang = typeof search.lang === "string" ? search.lang : undefined;
  const { isEnabled: draft } = await draftMode();
  const fullSlug = slug !== undefined && slug.length > 0 ? slug.join("/") : "home";

  const baseUrl = process.env.EDIGO_BASE_URL;
  const token = draft ? process.env.EDIGO_PREVIEW_TOKEN : process.env.EDIGO_DELIVERY_TOKEN;
  if (!baseUrl || !token) {
    return <Setup note="The CMS connection is not configured yet." />;
  }

  let story: Story | null;
  try {
    story = await fetchStory(fullSlug, {
      baseUrl,
      token,
      version: draft ? "draft" : "published",
      language: lang,
    });
  } catch {
    return <Setup note={`The CMS at ${baseUrl} is unreachable or rejected the request.`} />;
  }
  if (story === null) notFound();

  const path = "/" + (slug?.join("/") ?? "");
  return (
    <>
      {draft ? (
        <div className="bg-amber-100 py-1.5 text-center text-sm text-amber-900">
          Draft preview —{" "}
          <a className="font-semibold underline" href="/api/exit-preview">
            exit
          </a>
        </div>
      ) : null}
      <SiteHeader path={path} lang={lang} />
      <main>
        {draft ? (
          <ClientBridge story={story} allowedOrigins={editorOrigins()} />
        ) : (
          <EdigoComponent blok={rootBlok(story)} components={components} />
        )}
      </main>
      <SiteFooter lang={lang} />
    </>
  );
}
