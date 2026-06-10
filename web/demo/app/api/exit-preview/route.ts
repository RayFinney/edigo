import { draftMode } from "next/headers";
import { NextResponse } from "next/server";

export async function GET() {
  (await draftMode()).disable();
  // Relative Location: same-origin by construction, container-safe.
  return new NextResponse(null, { status: 307, headers: { Location: "/" } });
}
