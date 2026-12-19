// With a local site preview running: node web/demo-e2e/capture-features.mjs [port]
import { strict as assert } from "node:assert";
import { writeFile } from "node:fs/promises";
import { chromium, expect } from "@playwright/test";

const port = Number(process.argv[2] ?? 4321);
assert(Number.isInteger(port) && port > 0 && port < 65536);
const origin = "http://127.0.0.1:" + port;
const demo = origin + "/app-demo/demo.html";
const output = new URL("../../site/public/screenshots/", import.meta.url);
const browser = await chromium.launch({
  channel: process.env.IPGW_TEST_BROWSER || (process.platform === "win32" ? "msedge" : undefined),
  headless: true,
});
const captures = new Map();

async function capture(feature, colorScheme) {
  const tray = feature === "tray";
  const viewport = tray ? { width: 332, height: 360 } : { width: 1440, height: 900 };
  const context = await browser.newContext({
    viewport, colorScheme, deviceScaleFactor: 2, reducedMotion: "reduce",
    locale: "zh-CN", timezoneId: "Asia/Shanghai", serviceWorkers: "block",
  });
  const problems = [];
  await context.route("**/*", route => {
    const url = new URL(route.request().url());
    if (url.origin === origin && (url.pathname.startsWith("/app-demo/") || url.pathname === "/logo.png"))
      return route.continue();
    problems.push("unexpected request");
    return route.abort();
  });
  const page = await context.newPage();
  page.on("pageerror", e => problems.push(e.name));
  page.on("response", r => { if (r.status() >= 400) problems.push(r.status()); });
  // Keep the synthetic data and selected day identical across all four captures.
  const time = new Date("2026-12-18T20:30:00+08:00");
  await page.clock.setFixedTime(time);
  await page.addInitScript(value => Object.defineProperty(performance, "timeOrigin", { value }), time.getTime());
  await page.goto(demo + (tray ? "?view=tray" : ""));
  await expect(page.getByText("已在线", { exact: true }).first()).toBeVisible();
  const dark = colorScheme === "dark";
  await expect.poll(() => page.locator("html").evaluate(el => el.classList.contains("dark"))).toBe(dark);
  const target = page.locator(tray ? "#root > .h-dvh" : '.v-panel[aria-label="上网流量"]');
  if (tray) {
    await expect(target.getByText("2/2 在线", { exact: false })).toBeVisible();
    for (const label of ["campus", "lab-nas", "登录", "扫码", "注销", "自动重连"])
      await expect(target.getByText(label, { exact: true })).toBeInViewport({ ratio: 1 });
  } else {
    await page.getByRole("button", { name: "套餐与账单", exact: true }).click();
    await expect(target.locator(".calendar-cells button[data-date]")).toHaveCount(365);
    await expect(target.locator(".annual i[data-level]")).toHaveCount(5);
    await target.scrollIntoViewIfNeeded();
    for (const date of ["2026-01-01", "2026-12-31"])
      await expect(target.locator('[data-date="' + date + '"]')).toBeInViewport({ ratio: 1 });
  }
  await page.evaluate(() => document.fonts.ready);
  const data = await target.screenshot({ animations: "disabled", scale: "device" });
  const size = [data.readUInt32BE(16), data.readUInt32BE(20)];
  if (tray) assert.deepEqual(size, [664, 720]);
  assert.deepEqual(problems, []);
  await context.close();
  return { data, size };
}

try {
  for (const feature of ["heatmap", "tray"]) {
    const light = await capture(feature, "light");
    const dark = await capture(feature, "dark");
    assert.deepEqual(light.size, dark.size);
    assert(!light.data.equals(dark.data));
    captures.set("feature-" + feature + "-light.png", light);
    captures.set("feature-" + feature + "-dark.png", dark);
  }
} finally {
  await browser.close();
}
for (const [file, { data, size }] of captures) {
  await writeFile(new URL(file, output), data);
  console.log(file, size.join("×"));
}
