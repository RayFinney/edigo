import type { NextConfig } from "next";

// The demo is embeddable only by itself and the configured editor origins;
// everything else is refused at the browser level [B16].
const editorOrigins = (process.env.NEXT_PUBLIC_EDIGO_EDITOR_ORIGINS ?? "")
  .split(",")
  .map((s) => s.trim())
  .filter(Boolean);

const nextConfig: NextConfig = {
  // standalone output only for container builds (Windows dev environments
  // often lack symlink rights for the file tracing)
  ...(process.env.BUILD_STANDALONE === "1" ? { output: "standalone" as const } : {}),
  async rewrites() {
    // Delivery resolves asset fields to path-only URLs (/cdn/v1/assets/…);
    // proxying them makes those URLs work from this origin in both
    // server-rendered and draft (client-rendered) pages.
    const base = (process.env.EDIGO_BASE_URL ?? "http://localhost:8080").replace(/\/+$/, "");
    return [{ source: "/cdn/v1/assets/:path*", destination: `${base}/cdn/v1/assets/:path*` }];
  },
  async headers() {
    return [
      {
        source: "/:path*",
        headers: [
          {
            key: "Content-Security-Policy",
            value: `frame-ancestors 'self'${editorOrigins.length > 0 ? " " + editorOrigins.join(" ") : ""}`,
          },
        ],
      },
    ];
  },
};

export default nextConfig;
