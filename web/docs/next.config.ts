import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  // standalone output only for container builds (Windows dev environments
  // often lack symlink rights for the file tracing)
  ...(process.env.BUILD_STANDALONE === "1" ? { output: "standalone" as const } : {}),
};

export default nextConfig;
