import {defineConfig} from "vite";
import vue from "@vitejs/plugin-vue";
import {fileURLToPath, URL} from "node:url";

// Backend serves frontend/dist/index.html (SPA) and frontend/dist/ statically,
// so Vite root is frontend/ and output goes to frontend/dist.
export default defineConfig({
  root: "frontend",
  base: "/",
  plugins: [vue()],
  resolve: {
    alias: {
      "@": fileURLToPath(new URL("./frontend/src", import.meta.url)),
    },
  },
  build: {
    outDir: "dist",
    emptyOutDir: true,
  },
  server: {
    proxy: {
      "/api": "http://localhost:8080",
      "/attachments": "http://localhost:8080",
      "/static": "http://localhost:8080",
    },
  },
});
