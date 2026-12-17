import { defineConfig } from "@playwright/test";

export default defineConfig({
  testDir: "./e2e",
  outputDir: "../build/playwright",
  workers: 2,
  use: {
    browserName: "chromium",
    channel: process.env.IPGW_TEST_BROWSER || undefined,
    serviceWorkers: "block",
    viewport: { width: 1280, height: 860 },
  },
});
