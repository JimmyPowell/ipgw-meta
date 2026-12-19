import { test, expect } from "./fixture.mjs";

const website = "https://ipgw-meta.unbalancedcat.cn/";
const link = page => page.getByRole("link", { name: "IPGW-Meta 官网", exact: true });
const copy = page => page.getByRole("button", { name: "复制网址", exact: true });
const openHelp = "desktop/open-help";

test("desktop opens only the fixed website target and offers a copy on failure", async ({ app, page, context }) => {
  const requests = [];
  await context.route("https://**", route => route.abort());
  await page.addInitScript(() => {
    Object.defineProperty(navigator, "clipboard", {
      value: { writeText: async text => { window.copiedWebsite = text; } },
    });
  });
  await app.start({
    desktop: true,
    fixtures: { [openHelp]: { opened: true } },
    failure(op, request) {
      if (op !== openHelp) return;
      requests.push([request.method(), request.postDataJSON()]);
      if (requests.length === 1) return { status: 500, error: { code: "open_failed" } };
    },
  });
  await app.navigate("设置与安全", "版本与安全更新");
  await expect(link(page)).toHaveAttribute("href", website);
  await expect(copy(page)).toHaveCount(0);
  await link(page).press("Enter");
  await expect(page.getByText(website, { exact: true })).toBeVisible();
  await copy(page).click();
  expect(await page.evaluate(() => window.copiedWebsite)).toBe(website);
  await link(page).click();
  await expect(copy(page)).toHaveCount(0);
  expect(requests).toEqual([["POST", { target: "website" }], ["POST", { target: "website" }]]);
  expect(context.pages()).toHaveLength(1);
});

test("wide WebUI opens the website in an isolated tab without an update check", async ({ app, page, context }) => {
  // New tabs do not inherit the page fixture's route interception.
  await context.route("https://**", route => route.fulfill({ contentType: "text/html", body: "Offline" }));
  await app.start();
  await app.navigate("设置与安全", "版本与安全更新");
  const [tab] = await Promise.all([context.waitForEvent("page"), link(page).click()]);
  await expect(tab).toHaveURL(website);
  expect(await tab.evaluate(() => [window.opener, document.referrer])).toEqual([null, ""]);
  await tab.close();
  expect(app.operations).not.toContain(openHelp);
  expect(app.operations).not.toContain("update/check");
});

for (const [version, badge] of [["dev-beta", "DEV"], ["ui-v1.0.0-beta", "BETA"], ["ui-v1.0.0", ""]]) {
  test("mobile About shows the website and runtime channel for " + version, async ({ app, page }) => {
    await page.setViewportSize({ width: 320, height: 710 });
    await app.start({
      response(op, _, data) {
        if (op === "auth/status") return { ...data, version };
      },
    });
    await app.navigate("系统", "通用偏好");
    await expect(link(page)).toHaveCount(0);
    await app.navigate("关于", "版本与安全更新");
    const tag = page.locator("main").getByText(/^(DEV|BETA)$/);
    if (badge) await expect(tag).toHaveText(badge);
    else await expect(tag).toHaveCount(0);
    await expect(link(page)).toHaveAttribute("href", website);
    // Simulate a browser refusing navigation, including on a non-secure LAN
    // origin where the Clipboard API may be unavailable.
    await link(page).evaluate(el => {
      el.addEventListener("click", event => event.preventDefault(), { once: true });
      Object.defineProperty(navigator, "clipboard", { value: undefined });
    });
    await link(page).click();
    await copy(page).click();
    await expect(page.getByRole("alert")).toContainText("复制官网网址失败");
    await expect(page.getByText(website, { exact: true })).toHaveCSS("user-select", "text");
    expect(await page.locator("main").evaluate(el => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(1);
    expect(app.operations).not.toContain(openHelp);
  });
}
