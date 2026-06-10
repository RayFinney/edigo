import type { NextConfig } from "next";

// The demo is embeddable only by itself and the configured editor origins;
// everything else is refused at the browser level [B16].
const editorOrigins = (process.env.NEXT_PUBLIC_EDIGO_EDITOR_ORIGINS ?? "")
  .split(",")
  .map((s) => s.trim())
  .filter(Boolean);

const nextConfig: NextConfig = {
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
