"use client";

import Link from "next/link";
import { Card, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { useSpaces } from "@/lib/queries";

export default function SpacePickerPage() {
  const spaces = useSpaces();

  return (
    <main className="mx-auto w-full max-w-3xl p-6">
      <h1 className="mb-4 text-xl font-semibold">Spaces</h1>
      {spaces.isPending ? <p className="text-sm text-muted-foreground">Loading…</p> : null}
      {spaces.isError ? <p className="text-sm text-destructive">Could not load spaces.</p> : null}
      {spaces.data !== undefined ? (
        spaces.data.length === 0 ? (
          <Card>
            <CardHeader>
              <CardTitle>No spaces yet</CardTitle>
              <CardDescription>
                You are not a member of any space. Ask an administrator to add you, or bootstrap one
                with the root token via the management API (see docs/studio.md).
              </CardDescription>
            </CardHeader>
          </Card>
        ) : (
          <div className="grid gap-3 sm:grid-cols-2">
            {spaces.data.map((s) => (
              <Link key={s.id} href={`/spaces/${s.id}`}>
                <Card className="transition-colors hover:bg-accent">
                  <CardHeader>
                    <CardTitle className="text-base">{s.name}</CardTitle>
                    <CardDescription>
                      {s.slug} · {s.languages.join(", ")}
                    </CardDescription>
                  </CardHeader>
                </Card>
              </Link>
            ))}
          </div>
        )
      ) : null}
    </main>
  );
}
