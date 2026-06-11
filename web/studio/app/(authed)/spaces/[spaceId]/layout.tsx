"use client";

import Link from "next/link";
import { useParams, usePathname, useRouter } from "next/navigation";
import { ChevronsUpDown, FileText, Image, LayoutDashboard, Settings, Shapes } from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { ApiError } from "@/lib/api";
import { useSpace, useSpaces } from "@/lib/queries";
import { cn } from "@/lib/utils";

const SECTIONS = [
  { seg: "", label: "Dashboard", icon: LayoutDashboard },
  { seg: "content", label: "Content", icon: FileText },
  { seg: "content-types", label: "Content types", icon: Shapes },
  { seg: "assets", label: "Assets", icon: Image },
  { seg: "settings", label: "Settings", icon: Settings },
];

export default function SpaceLayout({ children }: { children: React.ReactNode }) {
  const { spaceId } = useParams<{ spaceId: string }>();
  const pathname = usePathname();
  const router = useRouter();
  const space = useSpace(spaceId);
  const spaces = useSpaces();

  if (space.isError) {
    const status = space.error instanceof ApiError ? space.error.status : 0;
    return (
      <div className="mx-auto max-w-md p-12 text-center">
        <h1 className="mb-2 text-lg font-semibold">
          {status === 403 ? "No access" : "Space not found"}
        </h1>
        <p className="mb-4 text-sm text-muted-foreground">
          {status === 403
            ? "You are not a member of this space."
            : "This space does not exist or could not be loaded."}
        </p>
        <Button variant="outline" onClick={() => router.push("/")}>
          Back to spaces
        </Button>
      </div>
    );
  }

  // current section segment, e.g. /spaces/<id>/content/story/x -> "content"
  const rest = pathname.split("/").slice(3);
  const active = SECTIONS.some((s) => s.seg === rest[0]) ? rest[0] : "";

  // The visual editor is a focused, full-width view: no side navigation
  // while editing (design-system Studio kit) — the editor's own top bar
  // carries the way back to Content.
  if (rest[0] === "content" && rest[1] === "story" && rest[3] === "visual") {
    return <>{children}</>;
  }

  return (
    <div className="flex min-h-[calc(100vh-3rem)]">
      <aside className="flex w-56 flex-col border-r bg-muted/30">
        <div className="p-3">
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button variant="outline" className="w-full justify-between">
                <span className="truncate">{space.data?.name ?? "…"}</span>
                <ChevronsUpDown className="size-4 opacity-50" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent className="w-52">
              {(spaces.data ?? []).map((s) => (
                <DropdownMenuItem
                  key={s.id}
                  onClick={() => router.push(`/spaces/${s.id}${active ? `/${active}` : ""}`)}
                >
                  {s.name}
                </DropdownMenuItem>
              ))}
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
        <nav className="grid gap-1 px-2">
          {SECTIONS.map(({ seg, label, icon: Icon }) => (
            <Link
              key={label}
              href={`/spaces/${spaceId}${seg ? `/${seg}` : ""}`}
              className={cn(
                "flex items-center gap-2 rounded-md px-3 py-2 text-sm",
                active === seg
                  ? "bg-[var(--brand-subtle)] font-semibold text-[var(--brand-subtle-text)]"
                  : "text-muted-foreground hover:bg-accent",
              )}
            >
              <Icon className={cn("size-4", active === seg && "text-[var(--brand)]")} />
              {label}
            </Link>
          ))}
        </nav>
      </aside>
      <main className="min-w-0 flex-1 p-6">{children}</main>
    </div>
  );
}
