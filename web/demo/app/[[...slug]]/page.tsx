import Link from "next/link";
import { draftMode } from "next/headers";
import { notFound } from "next/navigation";
import { EdigoComponent, fetchStory, type Story } from "@edigo/sdk-react";
import ClientBridge from "../../components/ClientBridge";
import { components, rootBlok } from "../../components/blocks";

export const dynamic = "force-dynamic";

function editorOrigins(): string[] {
  return (process.env.NEXT_PUBLIC_EDIGO_EDITOR_ORIGINS ?? "")
    .split(",")
    .map((s) => s.trim())
    .filter(Boolean);
}

function Setup({ note }: { note: string }) {
  return (
    <div className="setup">
      <h1>edigo demo</h1>
      <p>{note}</p>
      <p>
        Run <code>pnpm --filter demo seed</code> against a running edigo (needs <code>EDIGO_ROOT_TOKEN</code>), then
        start this app with the env lines it prints: <code>EDIGO_BASE_URL</code>, <code>EDIGO_DELIVERY_TOKEN</code>,{" "}
        <code>EDIGO_PREVIEW_TOKEN</code>, <code>EDIGO_PREVIEW_SECRET</code>.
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
        <div className="draft-banner">
          Draft preview — <a href="/api/exit-preview">exit</a>
        </div>
      ) : null}
      <header className="site-header">
        <Link className="brand" href="/">
          edigo demo
        </Link>
        <nav>
          <Link href={path}>en</Link>
          <Link href={`${path}?lang=de`}>de</Link>
        </nav>
      </header>
      {draft ? (
        <ClientBridge story={story} allowedOrigins={editorOrigins()} />
      ) : (
        <EdigoComponent blok={rootBlok(story)} components={components} />
      )}
    </>
  );
}
