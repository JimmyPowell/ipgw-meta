// With a local site preview running: node web/demo-e2e/capture-documents.mjs [port] [--repository]
import { strict as assert } from "node:assert";
import { mkdir, writeFile } from "node:fs/promises";
import { chromium, expect } from "@playwright/test";
import versions from "../../site/src/download-versions.json" with { type: "json" };

const port = Number(process.argv[2] ?? 4321);
assert(Number.isInteger(port) && port > 0 && port < 65536);
const origin = "http://127.0.0.1:" + port;
const output = new URL("../../site/public/screenshots/", import.meta.url);
const repository = process.argv.includes("--repository");
assert.match(versions.ui, /^ui-v\d+\.\d+\.\d+(?:-beta)?$/);
const archive = new URL("../../docs/assets/screenshots/" + versions.ui + "/", import.meta.url);
const browser = await chromium.launch({
  channel: process.env.IPGW_TEST_BROWSER || (process.platform === "win32" ? "msedge" : undefined),
  headless: true,
});
const captures = new Map();
const problems = [];
const button = (scope, name) => scope.getByRole("button", { name, exact: true });
const align = target => target.evaluate(el => el.scrollIntoView({ block: "start", behavior: "instant" }));

async function openDemo(view = "desktop") {
  const tray = view === "tray";
  const mobile = view === "mobile";
  const context = await browser.newContext({
    viewport: tray ? { width: 332, height: 360 } : mobile ? { width: 390, height: 844 } : { width: 1328, height: 728 },
    colorScheme: "light", deviceScaleFactor: 2, reducedMotion: "reduce",
    locale: "zh-CN", timezoneId: "Asia/Shanghai", serviceWorkers: "block",
  });
  await context.route("**/*", route => {
    const url = new URL(route.request().url());
    if (url.origin === origin && (url.pathname.startsWith("/app-demo/") || url.pathname === "/logo.png"))
      return route.continue();
    problems.push("unexpected request");
    return route.abort();
  });
  const page = await context.newPage();
  page.setDefaultTimeout(8000);
  page.on("pageerror", e => problems.push(e.name));
  page.on("response", r => { if (r.status() >= 400) problems.push(r.status()); });
  // The demo uses performance.timeOrigin for its shared history and Date
  // for the selected year. Pin both to the same instant.
  const time = new Date("2026-12-18T20:30:00+08:00");
  await page.clock.setFixedTime(time);
  await page.addInitScript(value => Object.defineProperty(performance, "timeOrigin", { value }), time.getTime());
  await page.goto(origin + "/app-demo/demo.html" + (tray ? "?view=tray" : ""));
  await expect(page.getByText("已在线", { exact: true }).first()).toBeVisible();
  return page;
}

async function capture(page, name, themes = ["light", "dark"]) {
  await page.mouse.move(0, 0);
  await expect(button(page, "关闭提示")).toBeHidden();
  await page.evaluate(() => document.fonts.ready);
  const { width, height } = page.viewportSize();
  // Change only the OS colour preference in the same live scene. Keep the
  // app's own preference on "follow system", even on the settings page.
  const content = await page.locator("body").innerText();
  for (const colorScheme of themes) {
    await page.emulateMedia({ colorScheme });
    const dark = colorScheme === "dark";
    await expect.poll(() => page.locator("html").evaluate(el => el.classList.contains("dark"))).toBe(dark);
    const data = await page.screenshot({ animations: "disabled", scale: "device" });
    assert.deepEqual([data.readUInt32BE(16), data.readUInt32BE(20)], [width * 2, height * 2]);
    assert(content === await page.locator("body").innerText(), name + " scene changed");
    if (dark) assert(!data.equals(captures.get(name + ".png")));
    captures.set(name + (dark ? "-dark.png" : ".png"), data);
  }
  console.log(name, width * 2 + "×" + height * 2);
}

try {
  const page = await openDemo();
  await expect(page.getByText("在线 2/2", { exact: false }).first()).toBeVisible();
  await capture(page, "overview");

  await button(page, "设置与安全").click();
  await expect(page.getByRole("heading", { name: "通用偏好" })).toBeVisible();
  const history = page.locator("#history-settings");
  await expect(history.getByRole("combobox", { name: "管理历史账号" })).toContainText("campus");
  await capture(page, "settings");
  await history.getByRole("button", { name: /^持久保存/ }).click();
  await align(history);
  await expect(history.getByRole("switch", { name: "保存每日流量" })).toBeInViewport();
  await capture(page, "history-settings");

  await button(page, "套餐与账单").click();
  const vault = page.locator(".vault");
  await expect(vault.locator(".calendar-cells button[data-date]")).toHaveCount(365);
  await expect(vault.locator('.calendar-cells button[data-level="4"]').first()).toBeVisible();
  await align(vault);
  await expect(vault.locator('[data-date="2026-12-31"]')).toBeInViewport();
  await capture(page, "heatmap");
  await button(vault, "结算账单").click();
  await expect(vault.locator('[aria-label="结算流量"] .chart-reading')).toContainText("2026-11-30");
  await align(vault);
  await expect(vault.locator("tbody tr").first()).toBeInViewport();
  await capture(page, "bills");

  // Demonstrate a paused rule by selecting a different preconfigured demo
  // account for WLAN. Keep automatic switching off.
  await button(page, "自动重连").click();
  const wifi = page.locator("#keepalive-rule-2");
  await wifi.locator('[title="编辑规则参数"]').click();
  await page.getByRole("combobox", { name: "目标账号配置" }).click();
  await page.getByRole("option", { name: /campus/ }).click();
  await button(page, "授权并保存").click();
  await expect(wifi).toContainText("已暂停");
  await button(page, "关闭提示").click();
  await capture(page, "reconnect");

  await button(page, "网络网卡").click();
  const wlan = page.getByRole("row").filter({ hasText: "10.10.32.56" });
  await expect(wlan).toContainText("在线");
  await button(wlan, "下线").click();
  await expect(wlan).toContainText("离线");
  await button(page, "关闭提示").click();
  await capture(page, "network");

  await button(page, "日志").click();
  await expect(page.getByText("已检查并注销所选演示出口")).toBeVisible();
  await button(page, "开启磁盘记录").click();
  await expect(button(page, "暂停记录")).toBeVisible();
  await button(page, "关闭提示").click();
  await capture(page, "logs");
  await page.context().close();

  const tray = await openDemo("tray");
  await expect(tray.getByText("2/2 在线", { exact: false })).toBeVisible();
  await expect(tray.getByText("自动重连", { exact: true })).toBeInViewport({ ratio: 1 });
  await capture(tray, "tray");
  await tray.context().close();

  if (repository) {
    // Use the responsive WebUI, without the website's simulated phone bezel.
    const phone = await openDemo("mobile");
    await expect(button(phone, "状态")).toBeVisible();
    await capture(phone, "mobile-overview", ["light"]);
    await button(phone, "套餐与账单").click();
    await button(phone, "结算账单").click();
    await expect(phone.locator(".vault")).toContainText("BILL-");
    const trigger = phone.locator(".history-tools .date-choice");
    await align(phone.locator(".history-tools"));
    await trigger.click();
    const calendar = phone.locator(".ip-calendar");
    await button(calendar, "近 30 天").click();
    await expect(button(calendar, "近 30 天")).toHaveAttribute("aria-pressed", "true");
    await expect(calendar).toBeInViewport({ ratio: 1 });
    await capture(phone, "mobile-billing", ["light"]);
    await button(calendar, "取消").click();
    await button(phone, "系统").click();
    await button(phone, "关于").click();
    const main = phone.locator("main");
    await expect(main).toContainText(versions.ui);
    await expect(main.getByText("BETA", { exact: true })).toBeVisible();
    await expect(main.getByText("IPGW-Meta 官网", { exact: false })).toBeInViewport();
    await capture(phone, "mobile-about", ["light"]);
  }
  assert.deepEqual(problems, []);
} finally {
  await browser.close();
}
if (repository) await mkdir(archive, { recursive: true });
for (const [file, data] of captures) {
  if (!file.startsWith("mobile-")) await writeFile(new URL(file, output), data);
  if (repository && (!file.endsWith("-dark.png") || file === "overview-dark.png"))
    await writeFile(new URL(file, archive), data);
}
