import { PHASE_DEVELOPMENT_SERVER } from "next/constants.js";

// Keep local setup/login requests connected to the default Go server even
// when the environment variable was not explicitly exported.
const backend = process.env.NYA_API_BACKEND || "http://127.0.0.1:8080";

export default function nextConfig(phase) {
  const development = phase === PHASE_DEVELOPMENT_SERVER;
  const config = {
    reactStrictMode: true,
    output: development ? undefined : "export",
    distDir: development ? ".next-dev" : ".next",
    images: { unoptimized: true },
  };
  if (development) {
    config.rewrites = async () => [
      { source: "/api/:path*", destination: `${backend}/api/:path*` },
      { source: "/health", destination: `${backend}/health` },
    ];
  }
  return config;
}
