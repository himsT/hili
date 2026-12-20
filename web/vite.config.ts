import { defineConfig } from "vite";

// No React plugin: Vite's esbuild handles TSX with the automatic JSX runtime.
// This drops the Babel dependency tree; dev changes do a full reload.
export default defineConfig({
  esbuild: { jsx: "automatic" },
  server: {
    port: 5173,
    proxy: {
      "/api": "http://127.0.0.1:8080",
    },
  },
  build: {
    target: "es2022",
    cssCodeSplit: true,
    sourcemap: false,
    manifest: true,
  },
});
