import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

// While developing, this app runs on http://localhost:5173 and forwards the API
// calls to the Go server (started with "aemeath dev").
const api = "http://localhost:3000";

// changeOrigin: false keeps the browser's Host (localhost:5173) on the
// forwarded request. The CSRF check compares the Origin header with the
// Host; with Vite's default the Host becomes localhost:3000 and every write
// would be refused as cross-origin.
const forward = { target: api, changeOrigin: false };

export default defineConfig({
  plugins: [react()],
  server: {
    proxy: {
      "/api": forward,
      "^/r/": forward, // the short links
      "/docs": forward,
      "/openapi.json": forward,
    },
  },
});
