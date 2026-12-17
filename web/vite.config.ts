import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";

export default defineConfig({
  plugins: [react(), tailwindcss()],
  build: {
    outDir: "../internal/webui/dist",
    emptyOutDir: true,
    minify: "terser",
    terserOptions: {
      module: true,
      compress: { passes: 2 },
    },
    rollupOptions: {
      output: {
        // Do not pull the controllers or the UI kit into a lazy feature via
        // transitive imports. Smaller related views share a compression context.
        onlyExplicitManualChunks: true,
        manualChunks(id) {
          if (/\/node_modules\/(react|react-dom|scheduler)\//.test(id) || id.includes("commonjsHelpers.js"))
            return "react";
          if (id.includes("/node_modules/lucide-react/")) return "icons";
          if (!id.includes("/src/")) return;
          const name = id
            .split("/")
            .pop()
            ?.replace(/\.tsx?$/, "");
          switch (name) {
            case "SessionsPage":
            case "ProfilesPage":
            case "NetworkPage":
            case "ReconnectPage":
            case "BindIPField":
            case "ProfileEditDialog":
            case "KeepAliveRuleDialog":
              return "management";
            case "AccountPage":
            case "HistoryCenter":
            case "HistoryControls":
            case "HistoryView":
            case "dates":
            case "DatePicker":
            case "trends":
            case "SeriesChart":
            case "TrafficHeatmap":
              return "history";
            case "AboutPage":
            case "SettingsPage":
            case "AuthRecoveryCard":
            case "ConfigDirectoryBadge":
            case "clipboard":
            case "DiagnosticsExport":
            case "WebSecurityCard":
            case "VersionCard":
            case "HistorySettings":
            case "useHistoryEditor":
              return "system";
          }
        },
      },
    },
  },
  server: {
    port: 5173,
    proxy: {
      "/api": {
        target: "http://127.0.0.1:19234",
        changeOrigin: false,
      },
    },
  },
});
