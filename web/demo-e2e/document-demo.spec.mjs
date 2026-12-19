import { test, expect } from "@playwright/test";

const button = (scope, name) => scope.getByRole("button", { name, exact: true });
const open = (page, tab) => page.locator('main [data-demo-scene="' + tab + '"]');
const modal = page => page.locator("dialog.ipgw-doc-demo");
const desktop = page => modal(page).frameLocator(".desktop-window iframe");

test("document CLI is lazy, keeps the article position and resumes a single remaining interval", async ({ page, baseURL }) => {
  const issues = [];
  page.on("pageerror", error => issues.push(error.message));
  await page.route("**/*", route => {
    const { origin, pathname } = new URL(route.request().url());
    if (origin === baseURL && !pathname.startsWith("/api/")) return route.continue();
    issues.push("unexpected request");
    return route.abort();
  });
  await page.clock.install();
  await page.goto("/getting-started/cli/");
  const dialog = modal(page);
  await expect(dialog.locator("iframe")).toHaveCount(0);
  await page.locator("[data-find]:visible").first().click();
  const field = page.locator(".ipgw-find input");
  await field.fill("doctor");
  const count = page.locator(".ipgw-find output");
  await expect(count).toHaveText(/^1 \/ \d+/);
  const counter = await count.textContent();
  const trigger = open(page, "cli");
  await trigger.evaluate(element => element.scrollIntoView({ block: "center", behavior: "instant" }));
  const before = await page.evaluate(() => [location.href, scrollY]);
  await trigger.click();
  const output = dialog.locator(".xterm-accessibility-tree");
  await expect(output).toContainText("Username");
  const app = desktop(page).locator("body");
  await app.evaluate(() => {
    window.ticks = 0;
    window.disconnects = 0;
    window.addEventListener("message", ({ data }) => {
      if (data?.type !== "ipgw-demo:cli") return;
      if (data.phase === "tick") window.ticks++;
      if (data.phase === "disconnect") window.disconnects++;
    });
  });
  const ticks = () => app.evaluate(() => window.ticks);
  await button(dialog, "保活演示").click();
  await expect(output).toContainText("保活已启动");
  await button(dialog, "模拟断线").click();
  await expect.poll(() => app.evaluate(() => window.disconnects)).toBe(1);
  await expect(output).toContainText("等待下轮检查");
  await page.clock.fastForward(5000);
  await button(dialog, "关闭全屏体验").click();
  await expect(dialog).toBeHidden();
  await expect(trigger).toBeFocused();
  await expect(field).toHaveValue("doctor");
  await expect(count).toHaveText(counter);
  expect(await page.evaluate(() => [location.href, scrollY])).toEqual(before);
  await page.clock.fastForward(30000);
  expect(await ticks()).toBe(0);

  await trigger.click();
  await expect(button(dialog, "停止保活")).toBeVisible();
  await page.clock.fastForward(6500);
  expect(await ticks()).toBe(0);
  await page.clock.fastForward(4500);
  await expect(output).toContainText(/等待下轮检查[\s\S]*已重新登录/);
  expect(await ticks()).toBe(1);
  expect(await app.evaluate(() => window.disconnects)).toBe(1);
  await button(dialog, "停止保活").click();
  await expect(output).toContainText("保活已停止");
  await page.keyboard.press("Escape");
  await expect(dialog).toBeHidden();
  await trigger.click();
  await expect(button(dialog, "保活演示")).toBeVisible();
  await page.clock.fastForward(30000);
  expect(await ticks()).toBe(1);
  await dialog.locator("textarea.xterm-helper-textarea").press("ArrowUp");
  await expect(output).toContainText(/keepalive run[^]*--interval 15\s*$/);
  await button(dialog, "退出全屏").click();
  await expect(dialog).toBeHidden();
  await page.locator(".nav-demo").click();
  await expect(dialog.locator(".simulator")).toHaveAttribute("data-active", "desktop");
  await expect(button(desktop(page), "扫码登录")).toBeVisible();
  await button(dialog, "关闭全屏体验").click();
  await expect(page.locator(".nav-demo")).toBeFocused();
  expect(issues).toEqual([]);
});

test("a nested rule editor consumes Escape before the document overlay", async ({ page }) => {
  await page.goto("/guides/network-and-reconnect/");
  await open(page, "reconnect").click();
  const frame = desktop(page);
  await button(frame, "添加规则").click();
  const editor = frame.getByText("添加自动重连规则", { exact: true });
  await expect(editor).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(editor).toBeHidden();
  await expect(modal(page)).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(modal(page)).toBeHidden();
});

test("a pending simulated scan remains pending while the document is visible", async ({ page }) => {
  await page.clock.install();
  await page.goto("/getting-started/desktop-gui/");
  const trigger = open(page, "desktop");
  await trigger.click();
  const frame = desktop(page);
  const scan = frame.locator(".demo-qr");
  // Both frames can finish the shared scan. Closing the dialog is synchronous,
  // but React sends their pause/resume messages after rendering.
  const dialog = modal(page);
  await expect(dialog.frameLocator(".phone-window iframe").locator("main")).toBeAttached();
  await expect(button(frame, "扫码登录")).toBeVisible();
  const frames = dialog.locator("iframe");
  await frames.evaluateAll(elements => {
    for (const { contentWindow: view } of elements) {
      view.addEventListener("message", ({ data }) => {
        if (data?.type === "ipgw-demo:pause") view.demoPaused = data.paused;
      });
    }
  });
  const paused = () => frames.evaluateAll(elements => elements.map(el => el.contentWindow.demoPaused));
  await page.clock.pauseAt(Date.now() + 2000);
  await button(frame, "扫码登录").click();
  await expect(scan).toBeVisible();
  await page.clock.fastForward(1000);
  await button(dialog, "关闭全屏体验").click();
  await expect(dialog).toBeHidden();
  await expect.poll(paused).toEqual([true, true]);
  await page.clock.fastForward(30000);
  await expect(scan).toBeAttached();
  await trigger.click();
  await expect.poll(paused).toEqual([false, false]);
  await expect(scan).toBeVisible();
  // Of the 2,200 ms scan, about 1,200 ms should remain after reopening.
  await page.clock.fastForward(1000);
  await expect(scan).toBeVisible();
  await page.clock.fastForward(500);
  await expect(scan).not.toBeAttached();
  await expect(frame.locator("main")).toContainText("模拟扫码登录完成");
});

test("retrying the frame keeps the simulated session and opens the requested mobile scene", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 840 });
  await page.clock.install();
  await page.route("**/app-demo/demo.html", route => route.abort(), { times: 1 });
  await page.goto("/getting-started/web-docker/");
  await open(page, "mobile").click();
  const dialog = modal(page);
  const phone = dialog.frameLocator(".phone-window iframe");
  await expect(phone.locator("main")).toBeAttached();
  const scope = () => page.evaluate(() => JSON.parse(sessionStorage.getItem("ipgw-demo.snapshot.v3")).scope);
  const original = await scope();
  await page.clock.fastForward(13000);
  await button(dialog, "演示未能加载，点击重试").click();
  await expect(phone.locator(".apple-liquid-dock")).toBeVisible();
  await expect(button(dialog, "移动 WebUI")).toHaveAttribute("aria-pressed", "true");
  expect(await scope()).toBe(original);
  await button(dialog, "退出全屏").click();
  await expect(dialog).toBeHidden();
});
