import type { NextConfig } from "next";

// The browser only ever talks to the studio origin: these two literal
// rewrites proxy the CMS APIs so the SameSite=Lax session cookie and the
// X-CSRF-Token flow work unchanged. EDIGO_BASE_URL is server-side only and
// must never appear in client bundles [S3, S9].
const base = (process.env.EDIGO_BASE_URL ?? "http://localhost:8080").replace(/\/+$/, "");

const nextConfig: NextConfig = {
  // standalone output only for container builds: the file tracing needs
  // symlinks that Windows dev environments often can't create
  ...(process.env.BUILD_STANDALONE === "1" ? { output: "standalone" as const } : {}),
  async rewrites() {
    return [
      { source: "/mgmt/v1/:path*", destination: `${base}/mgmt/v1/:path*` },
      { source: "/cdn/v1/:path*", destination: `${base}/cdn/v1/:path*` },
    ];
  },
};

export default nextConfig;
