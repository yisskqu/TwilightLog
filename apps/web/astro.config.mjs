import { defineConfig } from "astro/config";
import react from "@astrojs/react";
import sitemap from "@astrojs/sitemap";

const site = process.env.SITE_URL ?? "https://www.twilightlog.com";
const apiOrigin = process.env.API_ORIGIN ?? "http://localhost:8080";

export default defineConfig({
  site,
  // Astro 7 defaults to JSX-style whitespace stripping, which can glue inline
  // elements together. Keep HTML-aware compression so Chinese copy spacing is
  // unchanged from v5.
  compressHTML: true,
  // 视觉评审时隐藏开发工具栏，避免底部浮动按钮遮挡页面。
  devToolbar: { enabled: false },
  // Search is deliberately noindex, so it must not be advertised in the sitemap.
  integrations: [react(), sitemap({ filter: (page) => !page.includes("/search") })],
  server: {
    host: "127.0.0.1",
    port: 4321,
  },
  vite: {
    server: {
      proxy: {
        "/api": apiOrigin,
        "/assets": apiOrigin,
        "/healthz": apiOrigin,
        "/readyz": apiOrigin,
      },
    },
  },
});
