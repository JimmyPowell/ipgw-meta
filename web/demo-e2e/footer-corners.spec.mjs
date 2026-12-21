import { expect, test } from "@playwright/test";

test.beforeEach(async ({ page, baseURL }) => {
  await page.route("**/*", route => {
    const { origin, pathname } = new URL(route.request().url());
    if (origin === baseURL && !pathname.startsWith("/api/")) return route.continue();
    return route.abort();
  });
});

const footer = ".page .site-footer";

test("the shared footer follows the complete reading layout on every guide and reference page", async ({ page }) => {
  await page.goto("/getting-started/cli/");
  const links = await page.locator("#library a").evaluateAll(items => items.map(item => item.pathname));
  expect(links).toEqual(expect.arrayContaining(["/getting-started/cli/", "/faq/", "/changelog/"]));
  for (const path of links) {
    await page.goto(path);
    const layout = await page.locator(".reading-layout").boundingBox();
    const box = await page.locator(footer).boundingBox();
    expect(box.y, path).toBeGreaterThanOrEqual(layout.y + layout.height - 1);
    expect(box.width, path).toBeGreaterThan((await page.locator(".reading-body").boundingBox()).width);
    await expect(page.locator(".reading-body .pagination-links a").first()).toBeVisible();
  }
});

for (const [width, height, colorScheme] of [[1440, 900, "light"], [320, 640, "dark"]]) {
  test("footer links and in-place demo at " + width, async ({ page }) => {
    await page.setViewportSize({ width, height });
    await page.emulateMedia({ colorScheme });
    const site = page.locator(footer);
    const link = name => site.getByRole("link", { name, exact: true });
    for (const path of ["/", "/getting-started/cli/"]) {
      await page.goto(path);
      await expect(page.locator("html")).toHaveAttribute("data-theme", colorScheme);
      await expect(site.locator("nav strong")).toHaveText(["产品", "文档", "项目", "相关站点"]);
      await expect(site.locator(".wordmark")).toHaveText("IPGW-Meta");
      await expect(site.locator(".signature")).toHaveCount(0);
      const signature = page.locator(".signature");
      await expect(signature).toHaveCount(path === "/" ? 1 : 0);
      if (path === "/") {
        await expect(signature.locator(".current")).toBeVisible();
        await expect(signature.locator(".original")).toBeHidden();
        await expect(signature.locator("image")).toHaveAttribute("href", "/logo.png");
        // The previews above can resize as they load. Compare both edges in the same frame.
        const { bottom, top } = await signature.evaluate((node, selector) => ({
          bottom: node.getBoundingClientRect().bottom,
          top: document.querySelector(selector).getBoundingClientRect().top,
        }), footer);
        expect(bottom).toBeLessThan(top);
        expect(await signature.evaluate(node => node.scrollWidth <= node.clientWidth)).toBe(true);
        await expect(signature).toHaveCSS("animation-name", "none");
      }
      await expect(link("MIT License")).toHaveAttribute("href", /\/blob\/main\/LICENSE$/);
      const meta = site.locator(".site-meta a");
      await expect(meta).toHaveText([/^官网 \d{2}w\d{2}[a-z]$/, "MIT License"]);
      const [version, license] = await meta.evaluateAll(links =>
        links.map(el => el.getBoundingClientRect().toJSON()));
      expect(version.left).toBeCloseTo(license.left);
      expect(version.bottom).toBeLessThan(license.top);
      await expect(link("BHKBlog")).toHaveAttribute("href", "https://blog.unbalancedcat.cn/");
      await expect(link("PureEditor")).toHaveAttribute("href", "https://pureeditor.unbalancedcat.cn/welcome");
      const related = site.getByRole("navigation", { name: "相关站点" });
      await expect(related.getByRole("link")).toHaveText(["BHKBlog", "PureEditor"]);
      await expect(related.locator('a[target="_blank"][rel~="noopener"][rel~="noreferrer"] svg')).toHaveCount(2);
      // Read one layout snapshot so lazy demo frames cannot shift an edge between measurements.
      const [brand, products, docs, project, sites, blog, editor] = await site.evaluate(node =>
        [...node.children, ...node.querySelectorAll('nav[aria-label="相关站点"] a')].map(el => el.getBoundingClientRect().toJSON()));
      expect(blog.left).toBeCloseTo(editor.left);
      expect(blog.bottom).toBeLessThan(editor.top);
      expect(products.top).toBeCloseTo(docs.top);
      expect(products.right).toBeLessThan(docs.left);
      expect(project.top).toBeCloseTo(sites.top);
      expect(project.right).toBeLessThan(sites.left);
      if (width <= 940) {
        expect(brand.bottom).toBeLessThan(products.top);
        expect(brand.right).toBeCloseTo(docs.right);
        expect(docs.bottom).toBeLessThan(sites.top);
        expect(products.left).toBeCloseTo(project.left);
        expect(docs.left).toBeCloseTo(sites.left);
      } else {
        expect(brand.right).toBeLessThan(products.left);
        expect(docs.right).toBeLessThan(project.left);
        expect(docs.top).toBeCloseTo(project.top);
      }
      expect(await site.evaluate(node => node.scrollWidth <= node.clientWidth)).toBe(true);
      const demo = link("交互演示");
      await demo.click();
      if (path === "/") {
        await expect(page.locator("#demo")).toBeInViewport();
        await expect(page.locator(".simulator")).toHaveAttribute("data-expanded", "false");
      } else {
        const overlay = page.locator(".ipgw-doc-demo");
        await expect(overlay.locator(".simulator")).toHaveAttribute("data-active", "desktop");
        await overlay.getByRole("button", { name: "关闭全屏体验" }).click();
        await expect(demo).toBeFocused();
        expect(new URL(page.url()).pathname).toBe(path);
      }
    }
  });

  test("reconnect rules shrink independently inside a stable preview at " + width, async ({ page }) => {
    await page.setViewportSize({ width, height });
    await page.goto("/");
    const card = page.locator(".network-art");
    await card.scrollIntoViewIfNeeded();
    const network = card.locator("iframe").contentFrame();
    const switches = network.getByRole("switch");
    await expect(switches).toHaveCount(2);
    await expect(card).toHaveAttribute("style", /height:/);
    const frameHeight = () => card.evaluate(el => el.offsetHeight);
    const contentHeight = () => network.locator(".demo-reconnect").evaluate(el => el.offsetHeight);
    const ruleHeights = () => network.locator('[id^="keepalive-rule-"]').evaluateAll(items =>
      items.map(el => el.getBoundingClientRect().height));
    const initial = await frameHeight();
    const full = await ruleHeights();
    const previous = [...full];
    for (const [index, enabled] of [[0, false], [1, false], [0, true], [1, true]]) {
      const toggle = switches.nth(index);
      const time = network.locator("#keepalive-rule-" + (index + 1)).getByText(/^上次检查/);
      await toggle.click();
      await expect(toggle).toBeChecked({ checked: enabled });
      await expect(time).toBeVisible({ visible: enabled });
      const heights = await ruleHeights();
      if (enabled) expect(heights[index]).toBe(full[index]);
      else expect(heights[index]).toBeLessThan(full[index]);
      expect(heights[1 - index]).toBe(previous[1 - index]);
      previous[index] = heights[index];
      expect(await contentHeight()).toBe(initial);
      expect(await frameHeight()).toBe(initial);
    }
  });

  test("the network preview has a single rounded frame and an unclipped editor at " + width, async ({ page }) => {
    await page.setViewportSize({ width, height });
    await page.emulateMedia({ colorScheme });
    await page.goto("/");
    const card = page.locator(".network-art");
    await card.scrollIntoViewIfNeeded();
    const frame = card.locator("iframe");
    const network = frame.contentFrame();
    const inner = network.locator(".demo-reconnect > div:first-child > .bg-card");
    const radius = await card.evaluate(el => getComputedStyle(el).borderRadius);
    expect(parseFloat(radius)).toBeGreaterThan(0);
    await expect(frame).toHaveCSS("border-radius", radius);
    await expect(inner).toHaveCSS("border-radius", radius);
    await expect(inner).toHaveCSS("border-width", "0px");
    await expect(inner).toHaveCSS("box-shadow", "none");
    await expect(network.locator("#keepalive-rule-1")).toHaveCSS("border-width", "1px");
    await network.getByRole("button", { name: "添加规则", exact: true }).click();
    await expect(network.locator(".demo-reconnect > [inert]")).toHaveCSS("border-radius", radius);
    await expect(network.locator(".demo-rule-dialog .safe-bottom-sheet")).toBeInViewport({ ratio: .99 });
    await page.keyboard.press("Escape");
    await expect(frame).toHaveCSS("border-radius", radius);
  });
}
