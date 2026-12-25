import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

// While developing, this app runs on http://localhost:5173 and forwards the API
// calls to the Go server (started with "aemeath dev").
const api = "http://localhost:3000";

// changeOrigin: false keeps the browser's Host (localhost:5173) on the
// forwarded request. Aemeath's CSRF check compares it with the Origin; with
// Vite's default it would be localhost:3000, and every login refused.
const forward = { target: api, changeOrigin: false };

export default defineConfig({
  plugins: [react()],
  server: {
    proxy: {
      "/api": forward,
      "/docs": forward,
      "/openapi.json": forward,
    },
  },
});
