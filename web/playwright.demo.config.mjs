import { defineConfig } from "@playwright/test";

export default defineConfig({
  testDir: "./demo-e2e",
  outputDir: "../build/playwright-site",
  workers: 2,
  use: {
    baseURL: "http://127.0.0.1:4387",
    channel: process.env.IPGW_TEST_BROWSER || undefined,
    serviceWorkers: "block",
    contextOptions: { reducedMotion: "reduce" },
    viewport: { width: 1360, height: 900 },
  },
  webServer: {
    command: "npm --prefix ../site run preview -- --host 127.0.0.1 --port 4387",
    url: "http://127.0.0.1:4387",
  },
});
