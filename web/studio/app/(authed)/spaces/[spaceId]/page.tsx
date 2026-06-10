"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { Badge } from "@/components/ui/badge";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { useContentTypes, useSpace } from "@/lib/queries";

export default function SpaceDashboard() {
  const { spaceId } = useParams<{ spaceId: string }>();
  const space = useSpace(spaceId);
  const types = useContentTypes(spaceId);

  if (space.data === undefined) {
    return <p className="text-sm text-muted-foreground">Loading…</p>;
  }

  return (
    <div className="mx-auto max-w-3xl">
      <div className="mb-6">
        <h1 className="text-xl font-semibold">{space.data.name}</h1>
        <p className="text-sm text-muted-foreground">
          {space.data.slug} · default language <Badge variant="secondary">{space.data.default_language}</Badge>{" "}
          · languages {space.data.languages.join(", ")}
        </p>
      </div>
      <div className="grid gap-4 sm:grid-cols-2">
        <Link href={`/spaces/${spaceId}/content`}>
          <Card className="transition-colors hover:bg-accent">
            <CardHeader>
              <CardTitle className="text-base">Content</CardTitle>
              <CardDescription>Browse and edit the story tree</CardDescription>
            </CardHeader>
          </Card>
        </Link>
        <Link href={`/spaces/${spaceId}/content-types`}>
          <Card className="transition-colors hover:bg-accent">
            <CardHeader>
              <CardTitle className="text-base">Content types</CardTitle>
              <CardDescription>
                {types.data !== undefined ? `${types.data.length} types defined` : "Schema builder"}
              </CardDescription>
            </CardHeader>
          </Card>
        </Link>
        <Link href={`/spaces/${spaceId}/assets`}>
          <Card className="transition-colors hover:bg-accent">
            <CardHeader>
              <CardTitle className="text-base">Assets</CardTitle>
              <CardDescription>Upload and organize media</CardDescription>
            </CardHeader>
          </Card>
        </Link>
        <Link href={`/spaces/${spaceId}/settings`}>
          <Card className="transition-colors hover:bg-accent">
            <CardHeader>
              <CardTitle className="text-base">Settings</CardTitle>
              <CardDescription>Tokens, webhooks, roles, members</CardDescription>
            </CardHeader>
          </Card>
        </Link>
      </div>
      <Card className="mt-6">
        <CardHeader>
          <CardTitle className="text-base">Delivery</CardTitle>
        </CardHeader>
        <CardContent className="text-sm text-muted-foreground">
          Published content is served from <code className="rounded bg-muted px-1">/cdn/v1/stories</code> with a
          delivery token — create one under Settings → Tokens.
        </CardContent>
      </Card>
    </div>
  );
}
