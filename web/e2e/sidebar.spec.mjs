import { test, expect } from "./fixture.mjs";

// Relative coordinates keep the assertion independent of the host window's position.
function icons(sidebar) {
  const { x, y } = sidebar.getBoundingClientRect();
  return [...sidebar.querySelectorAll("img, button svg")].map((node) => {
    const box = node.getBoundingClientRect();
    return [box.x - x + box.width / 2, box.y - y + box.height / 2, box.width, box.height];
  });
}

for (const desktop of [true, false]) {
  test.describe(desktop ? "desktop sidebar" : "web sidebar", () => {
    test.use({ colorScheme: desktop ? "dark" : "light", deviceScaleFactor: desktop ? 1.5 : 2 });

    test("icons stay aligned through both transitions, selection and scrolling", async ({ app, page }) => {
      await app.start({
        desktop,
        fixtures: { "update/check": { ui: { latest_version: "ui-v1.0.0", update_available: true } } },
        response: (op, _, data) => op === "preferences" ? { ...data, auto_check_update: true } : data,
      });
      const sidebar = page.locator("aside");
      const settings = sidebar.getByRole("button", { name: "设置与安全", exact: true });
      const update = sidebar.getByTitle("可更新至 ui-v1.0.0");
      await expect(update).toBeVisible();
      await settings.click();
      await expect(settings).toHaveAttribute("aria-current", "page");
      const baseline = await sidebar.evaluate(icons);
      expect(baseline).toHaveLength(10);
      for (const [i, [x, , w, h]] of baseline.entries()) {
        const size = i === 0 ? 36 : i === 9 ? 14 : 16;
        expect([x, w, h]).toEqual([32, size, size]);
      }
      expect(await sidebar.locator("nav button").evaluateAll((rows) =>
        rows.map((row) => row.getBoundingClientRect().height),
      )).toEqual(Array(8).fill(36));

      // Pause the real CSS transition at intermediate widths, even on a busy runner.
      for (const collapse of [true, false]) {
        await sidebar.evaluate((node) => {
          node.style.transitionDuration = "10s";
          node.querySelector("button[aria-expanded]").click();
        });
        for (const ms of [2500, 5000, 7500]) {
          const width = await sidebar.evaluate((node, time) => {
            const animation = node.getAnimations().find((a) => a.transitionProperty === "width");
            animation.pause();
            animation.currentTime = time;
            return node.getBoundingClientRect().width;
          }, ms);
          expect(width).toBeGreaterThan(64);
          expect(width).toBeLessThan(224);
          expect(await sidebar.evaluate(icons)).toEqual(baseline);
        }
        await sidebar.evaluate((node) => {
          node.getAnimations().forEach((a) => a.finish());
          node.style.transitionDuration = "";
        });
        await expect(sidebar).toHaveCSS("width", collapse ? "64px" : "224px");
        expect(await sidebar.evaluate(icons)).toEqual(baseline);
        await expect(settings).toHaveAttribute("aria-current", "page");
        await expect(update).toBeVisible();
      }

      await page.setViewportSize({ width: 920, height: 330 });
      await settings.scrollIntoViewIfNeeded();
      await expect(settings).toBeInViewport();
      const scrolled = await sidebar.evaluate(icons);
      expect(scrolled[0][1]).toBeLessThan(0);
      await sidebar.getByTitle("折叠侧边栏").press("Enter");
      await expect(sidebar).toHaveCSS("width", "64px");
      await expect(sidebar.getByTitle("展开侧边栏")).toBeFocused();
      expect(await sidebar.evaluate(icons)).toEqual(scrolled);
    });

    test("automatic narrow mode preserves the icon column and mobile cutover", async ({ app, page }) => {
      await page.setViewportSize({ width: 920, height: 680 });
      await app.start({ desktop });
      const sidebar = page.locator("aside");
      const baseline = (await sidebar.evaluate(icons)).slice(0, 9);
      for (const width of [919, 640, 639]) {
        await page.setViewportSize({ width, height: 680 });
        if (!desktop && width === 639) {
          await expect(sidebar).toHaveCount(0);
        } else {
          await expect(sidebar).toHaveCSS("width", "64px");
          expect(await sidebar.evaluate(icons)).toEqual(baseline);
        }
      }
    });
  });
}

for (const [version, channel] of [
  ["dev", "DEV"], ["dev-beta", "DEV"], ["ui-v0.2.0-beta", "BETA"], ["ui-v0.2.0", ""],
]) {
  test("sidebar brand follows actual runtime " + version, async ({ app, page }) => {
    const actions = [];
    await app.start({
      desktop: true,
      fixtures: { "desktop/window": {} },
      response(op, request, data) {
        if (op === "desktop/window") actions.push(request.postDataJSON().action);
        if (op === "auth/status") return { ...data, version };
      },
    });
    const sidebar = page.locator("aside");
    const logo = sidebar.locator("img");
    const brand = sidebar.getByText("IPGW-Meta", { exact: true });
    const tag = sidebar.getByText(/^(DEV|BETA)$/);
    await expect(brand).toHaveCSS("font-size", "15px");
    expect(await logo.evaluate((img) => img.parentElement.clientHeight)).toBe(56);
    if (channel) {
      await expect(tag).toHaveText(channel);
      await expect(tag).toHaveCSS("width", "54px");
      await expect(tag).toHaveCSS("height", "15px");
      expect((await tag.boundingBox()).x).toEqual((await brand.boundingBox()).x);
    } else {
      await expect(tag).toHaveCount(0);
    }
    await brand.dblclick();
    await expect.poll(() => actions).toEqual(["drag", "drag", "maximize"]);
    const bounds = await logo.boundingBox();
    await sidebar.getByTitle("折叠侧边栏").click();
    await expect(sidebar).toHaveCSS("width", "64px");
    expect(await logo.boundingBox()).toEqual(bounds);
    await expect(brand).toHaveCount(0);
    await expect(tag).toHaveCount(0);
  });
}
