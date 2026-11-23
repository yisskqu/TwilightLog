import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

export default defineConfig({
  plugins: [react()],
  // /assets 在生产由 Caddy 反向代理到 API（公开衍生图），
  // 后台产物改用 /static，避免与管理站静态资源冲突。
  build: {
    assetsDir: "static",
  },
  server: {
    port: 5173,
    proxy: {
      "/api": "http://localhost:8080",
      "/assets": "http://localhost:8080",
      "/healthz": "http://localhost:8080",
      "/readyz": "http://localhost:8080",
    },
  },
});
