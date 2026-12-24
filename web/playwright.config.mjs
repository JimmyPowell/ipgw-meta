import { defineConfig } from "@playwright/test";

const browser = process.env.IPGW_TEST_BROWSER;

export default defineConfig({
  testDir: "./e2e",
  outputDir: "../build/playwright",
  workers: 2,
  use: {
    // "webkit" selects the engine family used by the Linux and macOS desktop apps.
    ...(browser === "webkit" ? { browserName: "webkit" } : { browserName: "chromium", channel: browser || undefined }),
    serviceWorkers: "block",
    viewport: { width: 1280, height: 860 },
  },
});
