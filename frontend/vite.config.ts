import path from "node:path";
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

export default defineConfig({
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: { "@": path.resolve(__dirname, "./src") },
  },
  // `vite preview` serves the production build. With PREVIEW_CSP set it also
  // sends that Content-Security-Policy, so the policy in vercel.json can be
  // tried against the real bundle before it is deployed.
  preview: {
    proxy: {
      "/api": { target: process.env.API_PROXY_TARGET ?? "http://localhost:8080", changeOrigin: false },
    },
    headers: process.env.PREVIEW_CSP ? { "Content-Security-Policy": process.env.PREVIEW_CSP } : {},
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
