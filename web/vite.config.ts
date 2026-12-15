import react from "@vitejs/plugin-react";
import { defineConfig, loadEnv } from "vite";

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, ".", "BREWDROP_");
  return {
    plugins: [react()],
    server: {
      port: 5173,
      proxy: {
        "/orders-api": {
          target: env.BREWDROP_ORDERS ?? "http://localhost:3001",
          rewrite: (path: string) => path.replace(/^\/orders-api/, ""),
        },
        "/fulfillment-api": {
          target: env.BREWDROP_FULFILLMENT ?? "http://localhost:8000",
          rewrite: (path: string) => path.replace(/^\/fulfillment-api/, ""),
        },
        "/tracking-api": {
          target: env.BREWDROP_TRACKING ?? "http://127.0.0.1:8081",
          rewrite: (path: string) => path.replace(/^\/tracking-api/, ""),
        },
        "/demo/": env.BREWDROP_DEMO ?? "http://127.0.0.1:8082",
      },
    },
  };
});
