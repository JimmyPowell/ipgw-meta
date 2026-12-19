import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";

export default defineConfig({
  plugins: [react(), tailwindcss()],
  base: "/app-demo/",
  publicDir: false,
  build: {
    outDir: "../site/public/app-demo",
    emptyOutDir: true,
    rollupOptions: {
      // The landing page imports the heatmap eagerly. Let Rollup split its
      // shared dependencies instead of forcing them into the app's lazy chunks.
      input: "demo.html",
    },
  },
});
