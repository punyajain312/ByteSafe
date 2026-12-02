import path from "node:path";
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

export default defineConfig({
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: { "@": path.resolve(__dirname, "./src") },
  },
  server: {
    // In development the browser talks only to Vite, and Vite forwards /api to
    // the Go server. The app and the API then share one origin, exactly as
    // they do in production, so the refresh cookie is a first-party cookie.
    proxy: {
      "/api": { target: process.env.API_PROXY_TARGET ?? "http://localhost:8080", changeOrigin: false },
    },
  },
});
