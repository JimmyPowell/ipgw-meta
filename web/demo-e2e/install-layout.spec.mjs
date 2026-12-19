import { test, expect } from "@playwright/test";

async function openInstaller(page, baseURL, width, height) {
  await page.setViewportSize({ width, height });
  await page.route("**/*", route => {
    const { origin, pathname } = new URL(route.request().url());
    return origin === baseURL && !pathname.startsWith("/api/") ? route.continue() : route.abort();
  });
  await page.goto("/");
  await page.locator(".home-nav .get-app").click();
  const install = page.locator("#install");
  await expect(install).toBeInViewport();
  await install.locator("astro-island[ssr]").waitFor({ state: "detached" });
  await page.evaluate(() => document.fonts.ready);
  return install;
}

for (const [width, height] of [[390, 844], [1366, 768], [1920, 1080]]) {
  test(`installer fills the available screen and keeps actions in place at ${width}×${height}`, async ({ page, baseURL }) => {
    const install = await openInstaller(page, baseURL, width, height);
    const select = async name => {
      const button = install.getByRole("button", { name, exact: true });
      await button.click();
      await expect(button).toHaveAttribute("aria-pressed", "true");
    };
    let first;
    for (const [product, platform] of [
      ["桌面客户端", "Windows x64"], ["桌面客户端", "Linux x64"], ["独立 WebUI", "Linux ARM64"],
      ["命令行 CLI", "Linux ARM64"], ["Docker"],
    ]) {
      await select(product);
      if (platform) await select(platform);
      const layout = await install.evaluate(section => {
        const box = section.getBoundingClientRect();
        const header = document.querySelector(".page > header").getBoundingClientRect();
        const positions = [".products", ".downloads .primary", ".command button"].map(selector =>
          section.querySelector(selector).getBoundingClientRect().top);
        return {
          topGap: box.top - header.bottom, bottomGap: innerHeight - box.bottom, positions,
          overflow: section.scrollWidth - section.clientWidth,
        };
      });
      expect(Math.abs(layout.topGap), product).toBeLessThanOrEqual(1);
      expect(Math.abs(layout.bottomGap), product).toBeLessThanOrEqual(1);
      expect(layout.overflow, product).toBeLessThanOrEqual(1);
      first ??= layout.positions;
      layout.positions.forEach((y, i) => expect(Math.abs(y - first[i]), product).toBeLessThanOrEqual(1));
    }
  });
}

test("a short viewport can scroll through the entire installation command and links", async ({ page, baseURL }) => {
  const install = await openInstaller(page, baseURL, 320, 568);
  await install.getByRole("button", { name: "命令行 CLI" }).click();
  await install.getByRole("button", { name: "Linux ARM64" }).click();
  expect((await install.boundingBox()).height).toBeGreaterThan(page.viewportSize().height);
  const links = install.locator(".manual");
  await links.scrollIntoViewIfNeeded();
  await expect(links).toBeInViewport({ ratio: 1 });
  expect(await install.evaluate(section => section.scrollWidth - section.clientWidth)).toBeLessThanOrEqual(1);
});
