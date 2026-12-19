import { test, expect } from "@playwright/test";
import versions from "../../site/src/download-versions.json" with { type: "json" };

test("desktop and mobile website links stay inside the demo", async ({ page, context, baseURL }) => {
  const unexpected = [];
  await context.route("**/*", route => {
    const url = new URL(route.request().url());
    if (url.origin === baseURL && !url.pathname.startsWith("/api/")) return route.continue();
    unexpected.push("external or API request");
    return route.abort();
  });
  context.on("page", () => unexpected.push("new tab"));
  await page.setViewportSize({ width: 1920, height: 1000 });
  await page.goto("/");
  await page.locator(".scroll-cue").click();
  const desktop = page.frameLocator(".desktop-window iframe");
  const mobile = page.frameLocator(".phone-window iframe");
  for (const client of [desktop, mobile]) {
    const button = name => client.getByRole("button", { name, exact: true });
    if (client === mobile) {
      await button("系统").click();
      await button("关于").click();
    } else {
      await button("设置与安全").click();
    }
    await expect(client.getByText("BETA", { exact: true })).toBeVisible();
    await expect(client.getByText(versions.ui, { exact: true })).toBeVisible();
    const link = client.getByRole("link", { name: "IPGW-Meta 官网", exact: true });
    await expect(link).toHaveAttribute("href", "https://ipgw-meta.unbalancedcat.cn/");
    await link.click();
    await expect(client.getByText("已在官网", { exact: true })).toBeVisible();
    await expect(button("复制网址")).toHaveCount(0);
  }
  expect(unexpected).toEqual([]);
});
