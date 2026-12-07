import react from "@vitejs/plugin-react";
import { defineConfig, loadEnv } from "vite";

// https://vite.dev/config/
export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), "");
  const hestiaTarget = env.VITE_HESTIA_URL || "http://localhost:8090";

  return {
    plugins: [react()],
    server: {
      // Same-origin /api keeps the session cookie, SSE streams and <audio src>
      // requests working without CORS configuration on the Hestia server.
      proxy: {
        "/api": {
          target: hestiaTarget,
          changeOrigin: true,
        },
      },
    },
  };
});
