import { notFound } from "next/navigation";
import Markdown from "react-markdown";
import remarkGfm from "remark-gfm";
import rehypeHighlight from "rehype-highlight";
import { readDoc } from "../../lib/docs";

export const dynamic = "force-dynamic";

// Rewrites relative cross-doc links (getting-started.md, ../i18n.md,
// api/management.md#stories) to app routes; absolute URLs, anchors, and
// non-.md paths pass through untouched.
function rewriteHref(href: string, dir: string[]): string {
  if (/^[a-z][a-z0-9+.-]*:/i.test(href) || href.startsWith("/") || href.startsWith("#")) return href;
  const [pathPart, hash] = href.split("#");
  if (!pathPart.endsWith(".md")) return href;
  const segments = [...dir];
  for (const part of pathPart.slice(0, -3).split("/")) {
    if (part === "..") segments.pop();
    else if (part !== "." && part !== "") segments.push(part);
  }
  let route = "/" + segments.join("/");
  if (route === "/index") route = "/";
  return route + (hash ? "#" + hash : "");
}

export default async function DocPage(props: { params: Promise<{ slug?: string[] }> }) {
  const { slug } = await props.params;
  const doc = await readDoc(slug ?? []);
  if (doc === null) notFound(); // unknown or traversal slugs alike [B7]
  const dir = doc.page.slug.slice(0, -1);
  return (
    <article className="doc">
      {/* react-markdown defaults: raw HTML in markdown stays inert — no rehype-raw [B14] */}
      <Markdown
        remarkPlugins={[remarkGfm]}
        rehypePlugins={[rehypeHighlight]}
        components={{
          a: ({ href, children, ...rest }) => (
            <a href={rewriteHref(href ?? "", dir)} {...rest}>
              {children}
            </a>
          ),
        }}
      >
        {doc.markdown}
      </Markdown>
    </article>
  );
}
