import { createHash, timingSafeEqual } from "node:crypto";
import { draftMode } from "next/headers";
import { NextRequest, NextResponse } from "next/server";

function digest(value: string): Buffer {
  return createHash("sha256").update(value, "utf8").digest();
}

// Redirect target normalization: same-origin paths only — single leading
// "/", no "//" or backslashes (scheme-relative escapes), and the secret
// never survives into the redirect URL [B9].
function safePath(raw: string | null): string {
  const candidate = raw ?? "/";
  if (!candidate.startsWith("/") || candidate.startsWith("//") || candidate.includes("\\")) return "/";
  let parsed: URL;
  try {
    parsed = new URL(candidate, "http://placeholder.invalid");
  } catch {
    return "/";
  }
  parsed.searchParams.delete("secret");
  return parsed.pathname + parsed.search;
}

export async function GET(request: NextRequest) {
  // Fail closed: an unset or too-short secret disables previews entirely,
  // before any comparison happens [B8].
  const configured = process.env.EDIGO_PREVIEW_SECRET ?? "";
  if (configured.length < 16) return new NextResponse(null, { status: 404 });

  const given = request.nextUrl.searchParams.get("secret") ?? "";
  // Constant-time comparison over equal-length sha256 digests [B8].
  if (!timingSafeEqual(digest(given), digest(configured))) {
    return new NextResponse(null, { status: 404 });
  }

  (await draftMode()).enable();
  const target = safePath(request.nextUrl.searchParams.get("slug"));
  // Relative Location: same-origin by construction [B9] — and immune to the
  // standalone server reporting its bind address (0.0.0.0) as nextUrl.origin.
  return new NextResponse(null, { status: 307, headers: { Location: target } });
}
