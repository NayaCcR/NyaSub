import path from "node:path";
import { fileURLToPath } from "node:url";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const backend = process.env.NYA_API_BACKEND || "http://127.0.0.1:8080";

export default defineConfig({
  plugins: [react()],
  resolve: {
    alias: {
      "@": path.resolve(__dirname, "./src"),
    },
    dedupe: ["react", "react-dom"],
  },
  server: {
    port: 3000,
    fs: {
      allow: [path.resolve(__dirname, ".."), path.resolve(__dirname, "../../NyaStack")],
    },
    proxy: {
      "/api": {
        target: backend,
        changeOrigin: false,
      },
      "/health": {
        target: backend,
        changeOrigin: false,
      },
      "/ready": {
        target: backend,
        changeOrigin: false,
      },
      "/s/": {
        target: backend,
        changeOrigin: false,
      },
      "/internal/": {
        target: backend,
        changeOrigin: false,
      },
    },
  },
  build: {
    outDir: "out",
    emptyOutDir: true,
    sourcemap: false,
    rollupOptions: {
      output: {
        manualChunks(id) {
          if (id.includes("rules-data/app-routing-snapshot")) {
            return "rules-snapshot";
          }
          if (id.includes("node_modules/@tanstack/")) {
            return "vendor-tanstack";
          }
          if (
            id.includes("node_modules/react/") ||
            id.includes("node_modules/react-dom/") ||
            id.includes("node_modules/scheduler/")
          ) {
            return "vendor-react";
          }
          if (id.includes("node_modules/lucide-react/") || id.includes("node_modules/qrcode/")) {
            return "vendor-icons-qr";
          }
          return undefined;
        },
      },
    },
  },
});
