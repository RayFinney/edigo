import type { Metadata } from "next";
import Link from "next/link";
import "highlight.js/styles/github-dark.min.css";
import "./globals.css";
import { listDocs } from "../lib/docs";

export const metadata: Metadata = {
  title: "edigo docs",
  description: "Documentation for edigo, the open self-hostable headless CMS",
};

export default async function RootLayout({ children }: { children: React.ReactNode }) {
  const pages = await listDocs();
  const rootPages = pages.filter((p) => p.slug.length <= 1);
  const apiPages = pages.filter((p) => p.slug[0] === "api" && p.slug.length === 2);
  return (
    <html lang="en">
      <body>
        <div className="shell">
          <aside className="sidebar">
            <Link className="brand" href="/">
              edigo docs
            </Link>
            <nav>
              <div className="nav-section">Guide</div>
              {rootPages.map((p) => (
                <Link key={p.slug.join("/") || "index"} href={"/" + p.slug.join("/")}>
                  {p.title}
                </Link>
              ))}
              <div className="nav-section">API reference</div>
              {apiPages.map((p) => (
                <Link key={p.slug.join("/")} href={"/" + p.slug.join("/")}>
                  {p.title}
                </Link>
              ))}
              <Link href="/api/openapi">OpenAPI reference</Link>
            </nav>
          </aside>
          <main className="content">{children}</main>
        </div>
      </body>
    </html>
  );
}
