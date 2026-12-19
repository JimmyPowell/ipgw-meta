import { test, expect } from "@playwright/test";

test.use({ viewport: { width: 1920, height: 1000 } });

test.beforeEach(async ({ page, baseURL }) => {
  await page.route("**/*", route => {
    const { origin, pathname } = new URL(route.request().url());
    return origin === baseURL && !pathname.startsWith("/api/") ? route.continue() : route.abort();
  });
  await page.goto("/");
  await expect(page.locator(".scenes button").first()).toBeEnabled();
  await expect(page.frameLocator(".phone-window iframe").locator("main")).toBeAttached();
});

const pageY = page => page.evaluate(() => scrollY);
const targetY = page => page.locator("#demo").evaluate(el => Math.round(
  scrollY + el.getBoundingClientRect().top - document.querySelector(".page > header").getBoundingClientRect().bottom,
));
const clientY = page => page.locator(".demo-window iframe").evaluateAll(frames =>
  frames.map(frame => frame.contentDocument.querySelector("main").scrollTop));

async function burst(page, direction) {
  // Keep the pointer fixed while the preview moves underneath it, then
  // continue with small deltas like the tail of a trackpad gesture.
  for (const delta of [120, 120, 120, 120, 120, 120, 100, 80, 50, 26, 14, 8, 5, 3, 1]) {
    await page.mouse.wheel(0, direction * delta);
  }
  await page.waitForTimeout(250); // The next wheel starts a separate gesture.
}

for (const [name, x, y] of [["desktop", 960, 650], ["terminal", 250, 700], ["phone", 1580, 660]]) {
  test("the page reaches the full demo before wheel handoff to " + name, async ({ page }) => {
    const target = await targetY(page);
    await page.mouse.move(x, y);
    await burst(page, 1);
    expect(await pageY(page)).toBe(target);
    expect(await clientY(page)).toEqual([0, 0]);
    await page.mouse.wheel(0, 120);
    if (name !== "terminal") {
      await expect.poll(async () => (await clientY(page))[name === "desktop" ? 0 : 1]).toBeGreaterThan(0);
    }
    await page.mouse.move(6, 180);
    expect(await pageY(page)).toBe(target);
    await page.mouse.wheel(0, 100);
    await expect.poll(() => pageY(page)).toBeGreaterThan(target);
    // Passing over a window again on the way out must not pull the page back.
    await page.mouse.move(x, y);
    await page.mouse.wheel(0, 120);
    await expect.poll(() => pageY(page)).toBeGreaterThan(target + 150);
  });
}

test("a wheel from below aligns the demo and keeps inertia out of the client", async ({ page }) => {
  const target = await targetY(page);
  await page.evaluate(y => window.scrollTo({ top: y + 900, behavior: "instant" }), target);
  const main = page.frameLocator(".desktop-window iframe").locator("main");
  const before = await main.evaluate(el => { el.scrollTop = 150; return el.scrollTop; });
  await page.mouse.move(960, 280);
  await burst(page, -1);
  await expect.poll(() => pageY(page)).toBe(target);
  expect(await main.evaluate(el => el.scrollTop)).toBe(before);
  await page.mouse.wheel(0, -100);
  await expect.poll(() => main.evaluate(el => el.scrollTop)).toBeLessThan(before);
  expect(await pageY(page)).toBe(target);
});

test("a low pointer passes through the preview before animation begins", async ({ page }) => {
  const target = await targetY(page);
  await page.evaluate(() => window.scrollTo({ top: 300, behavior: "instant" }));
  await page.mouse.move(1140, 930);
  await page.mouse.wheel(0, 120);
  await expect.poll(() => pageY(page)).toBe(420);
  await page.emulateMedia({ reducedMotion: "no-preference" });
  await page.mouse.wheel(0, 200);
  await expect.poll(() => pageY(page)).toBe(target);
  expect(await clientY(page)).toEqual([0, 0]);
});

test("reversing a wheel interrupts alignment, and keyboard and anchors remain independent", async ({ page }) => {
  await page.emulateMedia({ reducedMotion: "no-preference" });
  const target = await targetY(page);
  await page.evaluate(y => window.scrollTo({ top: y - 300, behavior: "instant" }), target);
  await page.mouse.move(960, 650);
  await page.mouse.wheel(0, 60);
  await page.mouse.wheel(0, -120);
  await page.waitForTimeout(320);
  expect(await pageY(page)).toBeLessThan(target - 100);
  await page.emulateMedia({ reducedMotion: "reduce" });
  await page.keyboard.press("Home");
  await expect.poll(() => pageY(page)).toBe(0);
  await page.locator(".scroll-cue").click();
  expect(await pageY(page)).toBe(target);
  await page.keyboard.press("PageDown");
  await expect.poll(() => pageY(page)).toBeGreaterThan(target);
});

test("a short viewport can scroll right through the desktop preview", async ({ page }) => {
  await page.setViewportSize({ width: 1360, height: 550 });
  const target = await targetY(page);
  expect((await page.locator("#demo").boundingBox()).height).toBeGreaterThan(550);
  await page.mouse.move(680, 465);
  await burst(page, 1);
  expect(await pageY(page)).toBeGreaterThan(target + 350);
  expect(await clientY(page)).toEqual([0, 0]);
  await burst(page, -1);
  expect(await pageY(page)).toBeLessThan(target - 100);
});
