import Link from "next/link";

// Shared page chrome. Server-rendered; `path`/`lang` keep the language
// switcher pointing at the current page.

function withLang(href: string, lang?: string): string {
  return lang === "de" ? `${href}?lang=de` : href;
}

export function SiteHeader({ path, lang }: { path: string; lang?: string }) {
  const langLink = "rounded-full px-2.5 py-0.5 text-xs font-medium transition-colors";
  return (
    <header className="sticky top-0 z-40 border-b border-slate-200/70 bg-white/75 backdrop-blur-md">
      <div className="mx-auto flex h-14 max-w-6xl items-center justify-between px-6">
        <Link href={withLang("/", lang)} className="text-lg font-bold tracking-tight text-slate-900">
          edigo<span className="text-accent-500">.</span>demo
        </Link>
        <div className="flex items-center gap-6">
          <nav className="flex items-center gap-5 text-sm font-medium text-slate-600">
            <Link href={withLang("/", lang)} className="transition-colors hover:text-slate-900">
              Home
            </Link>
            <Link href={withLang("/blog", lang)} className="transition-colors hover:text-slate-900">
              Blog
            </Link>
          </nav>
          <nav aria-label="Language" className="flex items-center gap-1 rounded-full border border-slate-200 bg-white/60 p-0.5">
            <Link
              href={path}
              className={`${langLink} ${lang !== "de" ? "bg-slate-900 text-white" : "text-slate-500 hover:text-slate-900"}`}
            >
              en
            </Link>
            <Link
              href={`${path}?lang=de`}
              className={`${langLink} ${lang === "de" ? "bg-slate-900 text-white" : "text-slate-500 hover:text-slate-900"}`}
            >
              de
            </Link>
          </nav>
        </div>
      </div>
    </header>
  );
}

export function SiteFooter({ lang }: { lang?: string }) {
  return (
    <footer className="border-t border-slate-200 bg-slate-50">
      <div className="mx-auto flex max-w-6xl flex-col items-center gap-4 px-6 py-10 sm:flex-row sm:justify-between">
        <div>
          <p className="text-sm font-bold tracking-tight text-slate-900">
            edigo<span className="text-accent-500">.</span>demo
          </p>
          <p className="mt-1 text-xs text-slate-500">Built with edigo — an open, self-hostable headless CMS.</p>
        </div>
        <nav className="flex items-center gap-5 text-sm text-slate-600">
          <Link href={withLang("/", lang)} className="transition-colors hover:text-slate-900">
            Home
          </Link>
          <Link href={withLang("/blog", lang)} className="transition-colors hover:text-slate-900">
            Blog
          </Link>
        </nav>
      </div>
    </footer>
  );
}
