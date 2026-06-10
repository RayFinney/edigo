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
