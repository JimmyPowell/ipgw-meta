import { setTimeout as delay } from "node:timers/promises";
import { stripVTControlCharacters } from "node:util";
import { test as base, expect } from "@playwright/test";
import downloads from "../../site/src/download-versions.json" with { type: "json" };
import banners from "../../site/src/components/simulator/cliBanner.generated.json" with { type: "json" };

const test = base.extend({
  site: async ({ page, baseURL }, use) => {
    const problems = [];
    page.on("pageerror", e => problems.push(e.name));
    page.on("response", r => { if (r.status() >= 400) problems.push(r.status()); });
    await page.route("**/*", route => {
      const { origin, pathname } = new URL(route.request().url());
      if (origin === baseURL && !pathname.startsWith("/api/")) return route.continue();
      problems.push("unexpected network request");
      return route.abort();
    });
    await page.goto("/");
    await expect(button(page, "桌面")).toBeEnabled();
    await use(page.frameLocator('.desktop-window iframe[title="IPGW-Meta 客户端交互演示"]'));
    expect(problems).toEqual([]);
  },
});
const button = (scope, name) => scope.getByRole("button", { name, exact: true });
const currentAccount = site => site.getByText("当前账号", { exact: true }).locator("..");
const phone = page => page.frameLocator('.phone-window iframe[title="IPGW-Meta 手机 WebUI 演示"]');

async function checkPhoneFrame(page) {
  const frame = page.locator(".phone-window");
  // The case changes size immediately. Its ResizeObserver then rescales the
  // embedded WebUI back to the 440 CSS pixel layout.
  await expect.poll(() => frame.locator("iframe").evaluate(el => el.contentWindow.innerWidth)).toBe(440);
  const { width, height } = await frame.boundingBox();
  expect(width / height).toBeCloseTo(77.6 / 163, 3);
  const camera = await frame.locator(".phone-camera").boundingBox();
  const gesture = await frame.locator(".phone-gesture").boundingBox();
  const screen = await frame.locator("iframe").boundingBox();
  expect(screen.y).toBeLessThan(camera.y);
  expect(screen.y + screen.height).toBeCloseTo(gesture.y + gesture.height, 0);
  const title = await phone(page).locator(".safe-top-bar button").first().boundingBox();
  const glass = phone(page).locator(".apple-liquid-dock");
  await expect(glass).toHaveCSS("width", "312px");
  await expect(glass).toHaveCSS("height", "70px");
  const dock = await glass.boundingBox();
  expect(title.y).toBeGreaterThan(camera.y + camera.height);
  expect(dock.y + dock.height).toBeLessThan(gesture.y + gesture.height / 2);
  expect(dock.width).toBeGreaterThan(screen.width * .53);
  expect(camera.x + camera.width / 2).toBeCloseTo(screen.x + screen.width / 2, 0);
  await expect(frame.locator(".phone-status, .phone-gesture")).toHaveCount(2);
  expect(await frame.locator(".phone-gesture").evaluate(el => parseFloat(getComputedStyle(el, "::after").height))).toBeGreaterThan(2);
}

test.describe("handset fullscreen", () => {
  test.use({ viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true });

  test("uses the actual viewport, keeps the same WebUI through rotation and restores the case", async ({ page, site }) => {
    const frame = phone(page);
    const viewport = page.locator('meta[name="viewport"]');
    const original = await viewport.getAttribute("content");
    await checkPhoneFrame(page);
    await button(page, "全屏体验").tap();
    await expect(viewport).toHaveAttribute("content", /viewport-fit=cover/);
    await expect(page.locator(".phone-camera")).toBeHidden();
    await expect(page.locator(".phone-gesture")).toBeHidden();
    await expect(frame.locator("html")).not.toHaveClass(/phone-preview/);
    await expect(frame.locator(".safe-top-bar")).toHaveCSS("padding-top", "0px");
    await expect(frame.locator(".apple-liquid-dock")).toHaveCSS("width", "234px");
    await expect(frame.locator(".apple-liquid-dock")).toHaveCSS("height", "60px");
    await expect(frame.locator(".dock-track button").first()).toHaveCSS("height", "48px");
    await expect(page.locator(".phone-window iframe")).toHaveCSS("transform", "none");
    await button(frame, "系统").tap();
    await button(frame, "关于").tap();
    for (const [width, height] of [[844, 390], [320, 640], [390, 844]]) {
      await page.setViewportSize({ width, height });
      await expect.poll(() => frame.locator("html").evaluate(() => innerWidth)).toBe(width);
      await expect(button(frame, "关于")).toHaveAttribute("aria-current", "page");
      await expect(button(page, "退出全屏")).toBeInViewport({ ratio: 1 });
      await expect(button(page, "沉浸全屏")).toBeInViewport({ ratio: 1 });
    }
    await button(page, "退出全屏").tap();
    await expect(viewport).toHaveAttribute("content", original);
    await checkPhoneFrame(page);
    await expect(button(frame, "关于")).toHaveAttribute("aria-current", "page");
  });

  test("manual light mode survives auto dark rendering and navigation in a dark host", async ({ page, site }) => {
    await page.emulateMedia({ colorScheme: "dark" });
    await page.evaluate(() => document.documentElement.dataset.theme = "dark");
    const cdp = await page.context().newCDPSession(page);
    await cdp.send("Emulation.setAutoDarkModeOverride", { enabled: true });
    const frame = phone(page);
    const root = frame.locator("html");
    await button(page, "全屏体验").tap();
    await button(page, "沉浸全屏").tap();
    const exit = button(page, "退出沉浸全屏");
    await button(frame, "系统").tap();
    await expect(root).toHaveClass(/dark/);
    await button(frame, "浅色").tap();
    await expect(root).toHaveCSS("color-scheme", /only.*light|light.*only/);
    await expect(exit).toHaveCSS("color", "rgb(0, 0, 0)");
    // Automatic darkening operates after style resolution. Sample the actual
    // app background in the empty area above the titles.
    const image = await page.screenshot({ clip: { x: 80, y: 8, width: 4, height: 4 }, scale: "css" });
    const brightness = await page.evaluate(async data => {
      const img = new Image();
      img.src = "data:image/png;base64," + data;
      await img.decode();
      const ctx = new OffscreenCanvas(4, 4).getContext("2d");
      ctx.drawImage(img, 0, 0);
      return ctx.getImageData(2, 2, 1, 1).data[1];
    }, image.toString("base64"));
    expect(brightness).toBeGreaterThan(235);
    await button(frame, "状态").tap();
    await expect(frame.locator("main")).toContainText("校园网连接状态");
    await button(frame, "系统").tap();
    await expect(button(frame, "浅色")).toHaveClass(/bg-card/);
    await expect(page.locator("html")).toHaveAttribute("data-theme", "dark");
    await button(frame, "跟随系统").tap();
    await expect(root).toHaveClass(/dark/);
    await expect(exit).toHaveCSS("color", "rgb(255, 255, 255)");
    await exit.tap();
  });

  test("the host accounts for the notch and gesture area exactly once", async ({ page, site }) => {
    const cdp = await page.context().newCDPSession(page);
    await cdp.send("Emulation.setSafeAreaInsetsOverride", {
      insets: { top: 47, bottom: 34, left: 0, right: 0 },
    });
    const frame = phone(page);
    const header = frame.locator(".safe-top-bar");
    const dock = frame.locator(".apple-liquid-dock");
    // Chromium on Linux rejects native window resizes in fullscreen.
    // Change the emulated phone viewport while keeping fullscreen active.
    const resizePhone = width => cdp.send("Emulation.setDeviceMetricsOverride", {
      width, height: 650, deviceScaleFactor: 1, mobile: true,
    });
    const checkInsets = async (top = 0) => {
      await expect(header).toHaveCSS("padding-top", top + "px");
      await expect(frame.locator("main")).toHaveCSS("padding-top", (top + 68) + "px");
      await expect(frame.locator("main")).toHaveCSS("scroll-padding-bottom", "92px");
      const box = await dock.boundingBox();
      expect(await page.evaluate(() => innerHeight) - box.y - box.height).toBeCloseTo(34 + 16, 0);
    };
    await button(page, "全屏体验").tap();
    await expect(page.locator(".simulator[data-flat]")).toBeVisible();
    await checkInsets();
    await button(page, "沉浸全屏").tap();
    const exit = button(page, "退出沉浸全屏");
    await expect(exit).toBeVisible();
    await checkInsets(47);
    expect((await header.boundingBox()).y).toBe(0);
    expect((await exit.boundingBox()).y).toBe(57);
    await resizePhone(320);
    await button(frame, "套餐与账单").tap();
    const title = button(frame, "套餐与账单");
    await expect(title).toHaveCSS("font-size", "28px");
    const selected = await title.boundingBox();
    expect(selected.x + selected.width).toBeLessThan((await exit.boundingBox()).x);
    await expect(title).toBeInViewport({ ratio: 1 });
    await button(frame, "配置").tap();
    await button(frame, "自动重连").tap();
    const row = frame.locator(".mobile-titles");
    for (const width of [320, 344, 364, 390]) {
      await resizePhone(width);
      await expect(frame.locator("html")).toHaveCSS("width", width + "px");
      await expect(button(frame, "自动重连")).toHaveCSS("font-size", "28px");
      await expect(button(frame, "账号配置")).toHaveCSS("font-size", "22px");
      expect(await row.evaluate(el => el.scrollWidth - el.clientWidth)).toBeGreaterThan(0);
      await expect(button(frame, "自动重连")).toBeInViewport({ ratio: 1 });
      const last = await button(frame, "自动重连").boundingBox();
      expect(last.x + last.width).toBeLessThanOrEqual((await exit.boundingBox()).x - 14);
    }
    await button(frame, "账号配置").tap();
    await expect.poll(() => row.evaluate(el => el.scrollLeft)).toBe(0);
    await checkInsets(47);
    await exit.tap();
    await expect(button(page, "沉浸全屏")).toBeVisible();
    await checkInsets();
  });

  test("immersive backdrop covers the camera area when inset reports are small or delayed", async ({ page, site }) => {
    await page.setViewportSize({ width: 364, height: 818 });
    await button(page, "全屏体验").tap();
    await button(page, "沉浸全屏").tap();
    await expect.poll(() => page.evaluate(() => document.fullscreenElement?.className)).toBe("simulator");
    const exit = button(page, "退出沉浸全屏");
    await expect(exit).toBeVisible();
    await expect(button(page, "重置演示")).toBeHidden();
    const frame = phone(page);
    const header = frame.locator(".safe-top-bar");
    await expect(header).toHaveCSS("padding-top", "44px");
    const exitBox = await exit.boundingBox();
    expect(exitBox).toMatchObject({ x: 306, y: 54, width: 44, height: 44 });
    expect(await exit.evaluate(el => getComputedStyle(el, "::before").width)).toBe("40px");
    expect((await button(frame, "首页").boundingBox()).y).toBe(exitBox.y);
    const dock = await phone(page).locator(".apple-liquid-dock").boundingBox();
    const wlan = await phone(page).getByRole("switch").nth(1).boundingBox();
    expect(dock.width).toBe(208);
    expect(dock.x + dock.width).toBeLessThan(wlan.x + wlan.width / 2);
    const cdp = await page.context().newCDPSession(page);
    await cdp.send("Emulation.setSafeAreaInsetsOverride", { insets: { top: 27 } });
    await frame.locator("main").evaluate(el => el.scrollTop = 115);
    expect((await page.locator(".phone-window iframe").boundingBox()).y).toBe(0);
    expect((await frame.locator(".harmony-topbar-bg").boundingBox()).y).toBe(0);
    expect((await button(frame, "首页").boundingBox()).y).toBeGreaterThan(44);
    await phone(page).locator("main").evaluate(el => el.scrollTop = el.scrollHeight);
    const scrolled = await phone(page).getByRole("switch").nth(1).boundingBox();
    expect(scrolled.y + scrolled.height).toBeLessThan(dock.y);
    // Display-cutout information can arrive after entering fullscreen.
    await cdp.send("Emulation.setSafeAreaInsetsOverride", { insets: { top: 59 } });
    await expect(phone(page).locator("html")).toHaveClass(/phone-immersive/);
    await expect(header).toHaveCSS("padding-top", "59px");
    expect((await exit.boundingBox()).y).toBe(69);
    await button(phone(page), "套餐与账单").tap();
    await exit.tap();
    await expect.poll(() => page.evaluate(() => !!document.fullscreenElement)).toBe(false);
    await expect(button(page, "退出全屏")).toBeVisible();
    await expect(button(phone(page), "套餐与账单")).toHaveAttribute("aria-current", "page");
  });

  test("denied and unavailable native fullscreen keep the borderless view usable", async ({ page, site }) => {
    await page.evaluate(() => {
      Element.prototype.requestFullscreen = async () => { throw new TypeError("denied"); };
    });
    await button(page, "全屏体验").tap();
    await button(page, "沉浸全屏").tap();
    await expect(page.locator(".fullscreen-error")).toBeVisible();
    await button(page, "退出全屏").tap();
    await page.addInitScript(() => Object.defineProperty(document, "fullscreenEnabled", { value: false }));
    await page.reload();
    await expect(button(page, "移动 WebUI")).toBeEnabled();
    await button(page, "全屏体验").tap();
    await expect(button(page, "沉浸全屏")).toHaveCount(0);
    await expect(page.locator(".phone-camera")).toBeHidden();
    await button(phone(page), "配置").tap();
    await expect(button(phone(page), "账号配置")).toHaveAttribute("aria-current", "page");
  });
});

async function checkCover(page) {
  const brand = page.locator(".hero-brand");
  await expect(brand).toHaveText("IPGW-Meta");
  await expect(brand).toBeInViewport({ ratio: 1 });
  await expect(brand).toHaveCSS("opacity", "1");
  const heading = page.getByRole("heading", { level: 1, name: "全新校园网体验", exact: true });
  await expect(heading).toHaveText("全新校园网体验");
  await expect(page.locator(".intro p")).toHaveText("一键连接东北大学校园网，断线自动重连");
  await expect(page.locator(".intro .project-note")).toHaveText("东北大学校园网非官方开源客户端");
  await expect(page.locator(".intro .project-note")).toBeInViewport({ ratio: 1 });
  const { width, height } = page.viewportSize();
  const copySize = width <= 715 || (width < 1024 && height <= 560) ? "14px" : "16px";
  const sizes = await page.locator(".intro p, .intro .project-note, .intro .actions a, .intro .platform-link")
    .evaluateAll(items => items.map(el => getComputedStyle(el).fontSize));
  expect(sizes, `cover typography at ${width}×${height}`).toEqual([
    width >= 1024 ? "24px" : copySize, copySize, copySize, copySize, copySize,
  ]);
  await expect(brand).toHaveCSS("font-size", await heading.evaluate(el => getComputedStyle(el).fontSize));
  await expect(heading).toHaveCSS("opacity", "1");
  await expect(heading).toBeInViewport({ ratio: 1 });
  await expect(page.locator(".intro .actions")).toBeInViewport({ ratio: 1 });
  await expect(page.locator(".intro .platform-link")).toBeInViewport({ ratio: 1 });
  await expect(page.locator(".scroll-cue")).toBeInViewport({ ratio: 1 });
  const platforms = await page.locator(".intro .platform-link").boundingBox();
  expect(platforms.y + platforms.height).toBeLessThan((await page.locator(".scroll-cue").boundingBox()).y);
  const hero = await page.locator(".hero").boundingBox();
  expect(Math.abs(hero.y + hero.height - page.viewportSize().height)).toBeLessThan(2);
  expect((await page.locator("#demo").boundingBox()).y).toBeGreaterThanOrEqual(page.viewportSize().height - 1);
}

async function scrollToDemo(page) {
  await page.locator(".scroll-cue").click();
  await expect(page.locator(".demo-bar")).toBeInViewport({ ratio: 1 });
  await expect(page.locator(".simulator")).toHaveAttribute("data-expanded", "false");
}

test("the cover leads to the terminal, desktop and phone side by side below the fold", async ({ page, site }) => {
  await page.setViewportSize({ width: 1920, height: 1000 });
  await checkCover(page);
  const logo = page.locator(".signal-logo");
  await expect(logo).toHaveAttribute("src", "/logo.png");
  await expect.poll(() => logo.evaluate(img => img.naturalWidth)).toBeGreaterThan(0);
  const mark = await logo.boundingBox();
  const { width, height } = page.viewportSize();
  expect(mark.x + mark.width / 2).toBeLessThan(width / 2);
  expect(mark.y + mark.height / 2).toBeLessThan(height / 2);
  expect(mark.height).toBeGreaterThan(height / 2);

  await scrollToDemo(page);
  await expect(site.locator("main")).toBeVisible();
  await expect(phone(page).locator("main")).toBeVisible();
  const demo = await page.locator("#demo").boundingBox();
  expect(demo.width).toBeGreaterThan(width * 0.8);

  let previous;
  for (const name of ["terminal", "desktop", "phone"]) {
    const window = page.locator("#demo ." + name + "-window");
    await expect(window).toBeInViewport();
    const box = await window.boundingBox();
    expect(box.x).toBeGreaterThanOrEqual(demo.x - 1);
    expect(box.x + box.width).toBeLessThanOrEqual(demo.x + demo.width + 1);
    if (previous) {
      const overlap = previous.x + previous.width - box.x;
      expect(Math.abs(overlap), name + " horizontal overlap or gap").toBeLessThan(demo.width * 0.03);
      expect(Math.max(previous.y, box.y)).toBeLessThan(Math.min(previous.y + previous.height, box.y + box.height));
    }
    previous = box;
  }
});

test("the logo keeps a grainy white centre and stays still under reduced motion in both themes", async ({ page, site }) => {
  await expect(site.locator("main")).toBeVisible();
  const canvas = page.locator("canvas.signal[data-painted]");
  await expect(canvas).toBeVisible();
  const logo = await page.locator(".signal-logo").boundingBox();
  const centre = { x: logo.x + logo.width / 2, y: logo.y + logo.height / 2 };
  const facet = { x: logo.x + logo.width * .27, y: logo.y + logo.height * .45 };
  const sample = point => canvas.evaluate((el, point) => {
    const size = 40;
    const box = el.getBoundingClientRect();
    const left = (point.x - box.x) * el.width / box.width - size / 2;
    const top = (point.y - box.y) * el.height / box.height - size / 2;
    const data = el.getContext("2d").getImageData(left, top, size, size).data;
    let white = 0, min = 255, max = 0, sum = 0;
    for (let i = 0; i < data.length; i += 4) {
      const alpha = data[i + 3];
      if (alpha > 64 && Math.min(data[i], data[i + 1], data[i + 2]) > 232) white++;
      min = Math.min(min, alpha);
      max = Math.max(max, alpha);
      sum += data[i] + data[i + 1] + data[i + 2] + alpha;
    }
    return { white: white / (size * size), variation: max - min, sum };
  }, point);
  const light = await sample(facet);
  for (const theme of ["light", "dark"]) {
    if (theme === "dark") {
      await button(page, "切换明暗主题").click();
      await expect.poll(() => sample(facet)).not.toEqual(light);
    }
    await expect(page.locator("html")).toHaveAttribute("data-theme", theme);
    const core = await sample(centre);
    expect(core.white).toBeGreaterThan(.15);
    expect(core.variation).toBeGreaterThan(24);
    for (const point of [facet, centre]) {
      const still = await sample(point);
      await page.mouse.move(point.x, point.y);
      await page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve))));
      expect(await sample(point)).toEqual(still);
    }
  }
});

test("the particle canvas stays sharp from half-screen to full-screen at 1440p and 4K", async ({ page, site }, testInfo) => {
  await expect(site.locator("main")).toBeVisible();
  await button(page, "切换明暗主题").click();
  const canvas = page.locator("canvas.signal[data-painted]");
  await expect(canvas).toBeVisible();
  for (const [width, height] of [[1280, 1440], [2560, 1440], [2560, 1296], [3840, 2160]]) {
    await page.setViewportSize({ width, height });
    // Retain the last frame while the worker prepares the new field. Wait for
    // its actual upload, independent of the monitor refresh rate.
    const native = await canvas.evaluate(el => {
      const rect = el.getBoundingClientRect();
      return [Math.round(rect.width * devicePixelRatio), Math.round(rect.height * devicePixelRatio)];
    });
    await expect.poll(() => canvas.evaluate(el => [el.width, el.height]), {
      message: `canvas pixels at ${width}x${height}`,
    }).toEqual(native);
    if (height === 1440) {
      const box = await page.locator(".signal-logo").boundingBox();
      await page.screenshot({
        path: testInfo.outputPath(`particles-${width}.png`),
        clip: { x: Math.round(box.x + box.width / 2) - 240, y: Math.round(box.y + box.height / 2) - 160, width: 480, height: 320 },
      });
    }
  }
});

test.describe("high density display", () => {
  test.use({ viewport: { width: 1280, height: 720 }, deviceScaleFactor: 2 });
  test("the particle canvas uses physical pixels during animation at 2x", async ({ page, site }) => {
    await expect(site.locator("main")).toBeVisible();
    await page.emulateMedia({ reducedMotion: "no-preference" });
    const canvas = page.locator("canvas.signal[data-painted]");
    await expect(canvas).toHaveAttribute("width", "2560");
    await expect(canvas).toHaveAttribute("height", "1440");
  });
});

test("the desktop shell cannot control the page or switch to mini", async ({ page, site }) => {
  await scrollToDemo(page);
  const controls = site.locator("header button");
  await expect(controls).toHaveCount(4);
  for (const control of await controls.all()) await expect(control).toBeDisabled();
  await site.locator("header").dblclick({ position: { x: 30, y: 20 } });
  await site.locator('aside img').dblclick();
  await expect(page.locator(".simulator")).toHaveAttribute("data-expanded", "false");
  await expect(site.locator("main")).toContainText("校园网连接状态");
  await expect(page.locator(".scenes button")).toHaveCount(3);
  await button(page, "移动 WebUI").click();
  await button(page, "全屏体验").click();
  await expect(page.locator(".desktop-window")).toBeHidden();
  await checkPhoneFrame(page);
  await expect(page.locator(".demo-note")).toContainText("无需安装 App");
});

test("hover contains wheel scrolling inside either client even at boundaries", async ({ page, site }) => {
  await page.setViewportSize({ width: 1920, height: 1000 });
  await scrollToDemo(page);
  await expect(page.locator(".wheel-hint")).toBeVisible();
  const pageY = () => page.evaluate(() => scrollY);
  const before = await pageY();
  for (const client of [site, phone(page)]) {
    const main = client.locator("main");
    const localY = () => main.evaluate(el => el.scrollTop);
    await main.hover();
    await page.mouse.wheel(0, 120);
    await expect.poll(localY).toBeGreaterThan(0);
    expect(await pageY()).toBe(before);
    await button(client, "套餐与账单").click();
    await expect(main.locator(".calendar-cells")).toBeAttached();
    await main.evaluate(el => el.scrollTop = el.scrollHeight);
    await main.hover();
    await page.mouse.wheel(0, 150);
    await page.keyboard.press("Escape");
    await page.mouse.wheel(0, 150);
    await page.mouse.move(6, 180);
    expect(await pageY()).toBe(before);
  }
  await page.mouse.wheel(0, 80);
  await expect.poll(pageY).toBeGreaterThan(before);
});

test("terminal wheel handles empty history, scrollback and both edges without moving the page", async ({ page, site }) => {
  await page.setViewportSize({ width: 1920, height: 1000 });
  await scrollToDemo(page);
  const terminal = page.locator(".terminal-window");
  const history = terminal.locator(".xterm-accessibility-tree");
  await expect(history).toContainText("Username");
  const pageY = () => page.evaluate(() => scrollY);
  const position = await pageY();
  const row = () => history.locator("> div").first().evaluate(el => Number(el.getAttribute("aria-posinset")));
  await terminal.hover();
  await page.mouse.wheel(0, 120);
  await page.mouse.wheel(0, -120);
  for (let i = 0; i < 3; i++) await button(terminal, "help").click();
  // xterm batches writes. Wait for a final, distinct command to render before
  // comparing row positions so a pending banner can't advance the scrollback.
  await expect(history).not.toContainText("Username");
  await button(terminal, "status").click();
  await expect(history).toContainText("Username");
  const last = await row();
  expect(last).toBeGreaterThan(1);
  await page.mouse.move(6, 190);
  await terminal.hover();
  await page.mouse.wheel(0, -140);
  await expect.poll(row).toBeLessThan(last);
  // Chromium sends xterm one wheel notch per simulated event, even when
  // Playwright requests thousands of pixels. Scroll repeatedly to each end.
  const toEdge = async direction => {
    for (let i = 0; i < last; i++) {
      await page.mouse.wheel(0, direction * 120);
      if (i % 5 === 4 && await row() === (direction < 0 ? 1 : last)) break;
    }
  };
  await toEdge(-1);
  await expect.poll(row).toBe(1);
  await page.mouse.wheel(0, -120);
  await toEdge(1);
  await expect.poll(row).toBe(last);
  await page.mouse.wheel(0, 120);
  await terminal.locator("header").hover();
  await page.mouse.wheel(0, 150);
  await page.mouse.move(6, 190);
  expect(await pageY()).toBe(position);
});

const deleteRuleButton = row => row.locator('button:has(svg.lucide-trash2), button[aria-label*="删除"], button[title*="删除"]');

async function checkPresetRules(frame) {
  for (const id of ["rule-1", "rule-2"]) {
    const row = frame.locator("#keepalive-" + id);
    await expect(button(row, "编辑")).toBeVisible();
    await expect(deleteRuleButton(row)).toBeHidden();
  }
}

async function addBackupRule(network) {
  await button(network, "添加规则").click();
  const editor = network.getByRole("dialog", { name: "自动重连规则" });
  await editor.getByRole("combobox").first().click();
  await network.getByRole("option", { name: /WLAN 2/ }).click();
  await button(editor, "授权并添加").click();
  const backup = network.locator('[id^="keepalive-"]').filter({ hasText: "WLAN 2" });
  await expect(backup).toContainText("自动切换账号：关");
  await expect(deleteRuleButton(backup)).toBeEnabled();
  return backup;
}

test("live reconnect rules and tray mirror the desktop, reset restores separate bindings", async ({ page, site }) => {
  await page.locator(".network-art").scrollIntoViewIfNeeded();
  const network = page.frameLocator(".network-art iframe");
  await expect(network.getByRole("heading", { name: "自动重连规则（多网卡 / 多账号）" })).toBeVisible();
  const ethernet = network.locator("#keepalive-rule-1");
  const wifi = network.locator("#keepalive-rule-2");
  await expect(ethernet).toContainText("campus");
  await expect(wifi).toContainText("lab-nas");
  await checkPresetRules(network);
  // The in-frame mock must also reject stale delete actions from another view.
  const rejected = await network.locator("body").evaluate(async () => {
    const response = await fetch("/api/v1/keepalive/rules/rule-1", { method: "DELETE" });
    return [response.status, (await response.json()).error?.message];
  });
  expect(rejected).toEqual([400, "演示中的预置规则不能删除"]);
  await button(network, "刷新本地网卡").click();
  await ethernet.getByRole("switch").click();
  await expect(wifi.getByRole("switch")).toBeChecked();
  await expect(site.locator("main")).toContainText("在线 1/1");
  await ethernet.getByRole("switch").click();
  await button(ethernet, "检查并重连").click();
  await expect(network.getByRole("status")).toContainText("已受理 1 条，受阻 0 条");
  const backup = await addBackupRule(network);
  await checkPresetRules(network);
  await button(backup, "检查并重连").click();
  await expect(site.locator("main")).toContainText("在线 3/3");
  await deleteRuleButton(backup).click();
  await expect(network.getByRole("status")).toHaveText("已删除规则");
  await expect(backup).toHaveCount(0);
  await checkPresetRules(network);
  await expect(site.locator("main")).toContainText("在线 2/2");
  await page.locator(".tray-art").scrollIntoViewIfNeeded();
  const tray = page.frameLocator(".tray-art iframe");
  await tray.getByText("lab-nas", { exact: true }).click();
  await expect(currentAccount(site)).toContainText("20260002");
  await expect(button(page, "快控面板")).toHaveText("快控面板");
  await expect(button(page, "快控面板")).toHaveAttribute("title", "快控面板 · 在线");
  await button(page, "重置演示").click();
  await expect(currentAccount(site)).toContainText("20260001");
});

test("reload repairs a missing v3 reconnect preset without resetting disabled or custom rules", async ({ page, site }) => {
  const card = page.locator(".network-art");
  await card.scrollIntoViewIfNeeded();
  const network = card.locator("iframe").contentFrame();
  await button(network, "刷新本地网卡").click();
  const backup = await addBackupRule(network);
  const backupId = await backup.getAttribute("id");
  const ethernet = network.locator("#keepalive-rule-1").getByRole("switch");
  await ethernet.click();
  await expect(ethernet).not.toBeChecked();

  // Reproduce a tab saved by the older demo, which allowed deleting the WLAN preset.
  const key = "ipgw-demo.snapshot.v3";
  const retained = await page.evaluate(key => {
    const snapshot = JSON.parse(sessionStorage.getItem(key));
    snapshot.rules = snapshot.rules.filter(({ rule }) => rule.id !== "rule-2");
    sessionStorage.setItem(key, JSON.stringify(snapshot));
    return snapshot.rules.map(({ rule }) => rule);
  }, key);
  expect(retained).toHaveLength(2);
  await page.reload();
  await expect(button(page, "桌面")).toBeEnabled();
  await card.scrollIntoViewIfNeeded();
  await checkPresetRules(network);
  await expect(ethernet).not.toBeChecked();
  const wifi = network.locator("#keepalive-rule-2");
  await expect(wifi).toContainText("lab-nas");
  await expect(wifi.getByRole("switch")).toBeChecked();
  await expect(backup).toHaveAttribute("id", backupId);
  const restored = await page.evaluate(key =>
    JSON.parse(sessionStorage.getItem(key)).rules.map(({ rule }) => rule), key);
  expect(restored).toHaveLength(3);
  expect(restored).toEqual(expect.arrayContaining([...retained, expect.objectContaining({ id: "rule-2" })]));

  await button(site, "自动重连").click();
  await checkPresetRules(site);
  await expect(site.locator("#keepalive-rule-1").getByRole("switch")).not.toBeChecked();
  const desktopBackup = site.locator("#" + backupId);
  await expect(deleteRuleButton(desktopBackup)).toBeVisible();
  await deleteRuleButton(desktopBackup).click();
  await expect(desktopBackup).toHaveCount(0);
  await expect(backup).toHaveCount(0);
  await checkPresetRules(site);
});

test("reconnect editor floats over the card without moving the page or opening the full simulator", async ({ page, site }) => {
  const card = page.locator(".network-art");
  await card.scrollIntoViewIfNeeded();
  const network = card.locator("iframe").contentFrame();
  const add = button(network, "添加规则");
  const panel = network.locator(".demo-rule-dialog .safe-bottom-sheet");
  const layout = () => page.evaluate(() => {
    const box = selector => document.querySelector(selector).getBoundingClientRect().toJSON();
    return { y: scrollY, art: box(".network-art"), copy: box(".network-art + div"), next: box(".tray-art") };
  });
  await add.focus();
  await card.evaluate(node => node.scrollIntoView({ block: "center", behavior: "instant" }));
  const before = await layout();
  await page.keyboard.press("Enter");
  await expect(panel).toBeVisible();
  await expect(network.getByRole("dialog", { name: "自动重连规则" })).toBeFocused();
  const box = await panel.boundingBox();
  expect(box.height).toBeGreaterThan(before.art.height);
  expect(Math.abs(box.x + box.width / 2 - before.art.x - before.art.width / 2)).toBeLessThan(1);
  expect(Math.abs(box.y + box.height / 2 - before.art.y - before.art.height / 2)).toBeLessThan(1);
  expect(await layout()).toEqual(before);
  await expect(network.locator(".demo-reconnect > [inert]")).toHaveCount(1);
  expect(await network.locator(".demo-reconnect > [inert]").evaluate(node =>
    getComputedStyle(node, "::after").backdropFilter)).toContain("blur");
  await page.keyboard.press("Tab");
  await expect(panel.locator('[title="关闭"]')).toBeFocused();
  await page.keyboard.press("Shift+Tab");
  await expect(panel.locator('[type="submit"]')).toBeFocused();
  await panel.getByRole("combobox").first().click();
  await expect(network.getByRole("listbox")).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(network.getByRole("listbox")).toHaveCount(0);
  await expect(panel).toBeVisible();
  await page.mouse.click(before.art.x + 5, before.art.y + 5);
  await page.mouse.wheel(0, 300);
  await page.mouse.click(before.copy.x + 5, before.copy.y + 5);
  await expect(panel).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(add).toBeFocused();
  expect(await layout()).toEqual(before);
  await page.locator('.network-art + div [data-scene="reconnect"]').click();
  await expect(page.locator(".simulator")).toHaveAttribute("data-expanded", "true");
  await expect(button(site, "添加规则")).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(page.locator(".simulator")).toHaveAttribute("data-expanded", "false");
});

test("narrow reconnect editor keeps switching off until granted and confirms before changing the account", async ({ page, site }) => {
  await page.setViewportSize({ width: 320, height: 640 });
  const frame = page.locator(".network-art iframe");
  await frame.scrollIntoViewIfNeeded();
  const network = frame.contentFrame();
  const ethernet = network.locator("#keepalive-rule-1");
  const editor = network.getByRole("dialog", { name: "自动重连规则" });
  const switchAccount = editor.getByRole("switch", { name: /自动注销并切换/ });
  const account = currentAccount(site);
  await button(ethernet, "编辑").click();
  await expect(editor.locator("input[readonly]")).toBeVisible();
  await editor.getByRole("combobox", { name: "目标账号配置" }).click();
  await network.getByRole("option", { name: /lab-nas/ }).click();
  await expect(switchAccount).not.toBeChecked();
  await expect.poll(() => network.locator(".demo-reconnect").evaluate(node =>
    Math.ceil(node.getBoundingClientRect().height) === window.frameElement.parentElement.clientHeight
      && node.scrollWidth <= innerWidth,
  )).toBe(true);
  await button(editor, "授权并保存").click();
  await expect(ethernet).toContainText("自动切换账号：关");
  await button(ethernet, "检查并重连").click();
  await expect(ethernet).toContainText("当前出口已登录其他演示账号");
  await expect(account).toContainText("20260001");

  await button(ethernet, "编辑").click();
  await switchAccount.click();
  await expect(editor).toContainText("自动换号可能断开原账号和远程连接");
  await button(editor, "授权并保存").click();
  await expect(ethernet).toContainText("自动切换账号：开");
  const confirm = network.getByRole("dialog", { name: "确认检查并重连？" });
  await button(ethernet, "检查并重连").click();
  await button(confirm, "取消").click();
  await expect(account).toContainText("20260001");
  await button(ethernet, "检查并重连").click();
  await button(confirm, "检查并重连").click();
  await expect(account).toContainText("20260002");
  await expect(site.locator("main")).toContainText("在线 2/2");
});

test.describe("touch interaction", () => {
  test.use({ hasTouch: true, viewport: { width: 390, height: 844 } });
  async function swipe(cdp, shell, { direction = 1, holdBeforeRelease = false } = {}) {
    const { x, y, width, height } = await shell.boundingBox();
    const start = y + height * (direction > 0 ? .65 : .35);
    const touch = (type, dy) => cdp.send("Input.dispatchTouchEvent", {
      type, touchPoints: type === "touchEnd" ? [] : [{ x: x + width / 2, y: start - direction * dy }],
    });
    await touch("touchStart", 0);
    for (const dy of [35, 70, 105]) await touch("touchMove", dy);
    if (holdBeforeRelease) {
      // End the drag at low velocity so the next tap doesn't just stop a fling.
      await delay(150);
      await touch("touchMove", 106);
    }
    await touch("touchEnd");
  }

  test("a short reconnect editor scrolls internally and releases touch scrolling on close", async ({ page, site }) => {
    await button(page, "切换明暗主题").click();
    await page.setViewportSize({ width: 360, height: 460 });
    const card = page.locator(".network-art");
    await card.scrollIntoViewIfNeeded();
    const network = card.locator("iframe").contentFrame();
    const add = button(network, "添加规则");
    await add.evaluate(node => node.scrollIntoView({ block: "center", behavior: "instant" }));
    const initial = await page.evaluate(() => scrollY);
    await add.tap();
    const panel = network.locator(".demo-rule-dialog .safe-bottom-sheet");
    await expect(panel).toBeInViewport({ ratio: .99 });
    // Mismatched iframe colour schemes produce an opaque white canvas in dark mode.
    await expect(card.locator("iframe")).toHaveCSS("color-scheme", "dark");
    await expect(network.locator("html")).toHaveCSS("color-scheme", "dark");
    await expect(network.locator("body")).toHaveCSS("background-color", "rgba(0, 0, 0, 0)");
    const cdp = await page.context().newCDPSession(page);
    await swipe(cdp, panel, { holdBeforeRelease: true });
    await expect.poll(() => panel.evaluate(node => node.scrollTop)).toBeGreaterThan(30);
    expect(await page.evaluate(() => scrollY)).toBe(initial);
    await button(panel, "取消").tap();
    await expect(panel).toBeHidden();
    await expect(add).toBeFocused();
    expect(await page.evaluate(() => scrollY)).toBe(initial);
    await swipe(cdp, add);
    await expect.poll(() => page.evaluate(() => scrollY)).toBeGreaterThan(initial + 50);
    await cdp.detach();
  });

  test("a swipe scrolls the page until a tap hands it to the phone", async ({ page, site }) => {
    await scrollToDemo(page);
    const main = phone(page).locator("main");
    const shell = page.locator(".phone-window");
    const cdp = await page.context().newCDPSession(page);
    await expect(main).toBeVisible();
    const pageY = () => page.evaluate(() => window.scrollY);
    const phoneY = () => main.evaluate(el => el.scrollTop);
    const initial = await pageY();
    await swipe(cdp, shell);
    await expect.poll(pageY).toBeGreaterThan(initial + 50);
    await expect(shell).toHaveAttribute("data-engaged", "false");
    expect(await phoneY()).toBe(0);
    await main.tap({ position: { x: 8, y: 300 } });
    await expect(shell).toHaveAttribute("data-engaged", "true");
    const settled = await pageY();
    await swipe(cdp, shell);
    await expect.poll(phoneY).toBeGreaterThan(30);
    expect(await pageY()).toBe(settled);
    await cdp.detach();
  });

  test("an engaged terminal scrolls its history on touch and releases to the page", async ({ page, site }) => {
    await scrollToDemo(page);
    await button(page, "命令行").tap();
    const terminal = page.locator(".terminal-window");
    const content = terminal.locator(".terminal-body");
    const tree = terminal.locator(".xterm-accessibility-tree");
    const row = () => tree.locator("> div").first().evaluate(el => Number(el.getAttribute("aria-posinset")));
    await expect(tree).toContainText("Username");
    for (let i = 0; i < 3; i++) await button(terminal, "help").tap();
    await expect(tree).not.toContainText("Username");
    await button(terminal, "status").tap();
    await expect(tree).toContainText("Username");
    await expect(terminal).toHaveAttribute("data-engaged", "true");
    const last = await row();
    const cdp = await page.context().newCDPSession(page);
    const before = await page.evaluate(() => scrollY);
    await swipe(cdp, content, { direction: -1 });
    await expect.poll(row).toBeLessThan(last);
    expect(await page.evaluate(() => scrollY)).toBe(before);
    await button(page, "退出交互").tap();
    await swipe(cdp, content);
    await expect.poll(() => page.evaluate(() => scrollY)).toBeGreaterThan(before + 50);
    await cdp.detach();
  });

  test("the first tap operates the mobile preview and exposes an exit", async ({ page, site }) => {
    await scrollToDemo(page);
    await button(phone(page), "配置").tap();
    await expect(phone(page).locator("main")).toContainText("已保存的账号配置");
    await button(page, "退出交互").tap();
    await expect(page.locator(".phone-window")).toHaveAttribute("data-engaged", "false");
    await button(page, "桌面").tap();
    await expect(site.locator("aside")).toBeVisible();
    await expect.poll(() => page.locator(".desktop-window").evaluate(el => el.scrollWidth - el.clientWidth)).toBeGreaterThan(0);
  });
});

async function setMotion(page, reducedMotion) {
  // A media-query change is delivered separately from the paused animation frames.
  const update = await page.evaluateHandle(() => ({
    done: new Promise(resolve => matchMedia("(prefers-reduced-motion: reduce)")
      .addEventListener("change", () => resolve(), { once: true })),
  }));
  await page.emulateMedia({ reducedMotion });
  await update.evaluate(({ done }) => done);
  await update.dispose();
}

test("hover follow carries the white particles downwind at fixed speed, sway and radius", async ({ page, site }) => {
  await expect(site.locator("main")).toBeVisible();
  await page.evaluate(() => {
    window.ipgwMotion.set({ speed: 25, sway: 55, radius: 350, follow: 25 });
    window.ipgwMotion.debug(true);
  });
  await page.locator('.motion-preview button[name="pin"]').click();
  const follow = page.getByRole("slider", { name: "平流跟随" });
  await expect(follow).toHaveValue("25");
  const canvas = page.locator("canvas.signal[data-painted]");
  await expect(canvas).toBeVisible();
  await page.clock.install();
  await page.clock.pauseAt(Date.now() + 2000);
  // Compare the same instant with identical wind, pointer and initial grains.
  async function whiteCentre() {
    await setMotion(page, "no-preference");
    await page.clock.runFor(960);
    const x = await canvas.evaluate(el => {
      const pixels = el.getContext("2d").getImageData(0, 0, el.width, el.height).data;
      let mass = 0, moment = 0;
      for (let i = 0; i < pixels.length; i += 4) {
        if (Math.min(pixels[i], pixels[i+1], pixels[i+2]) < 230) continue;
        mass += pixels[i+3];
        moment += (i / 4 % el.width) * pixels[i+3];
      }
      return moment / mass * el.getBoundingClientRect().width / el.width;
    });
    await setMotion(page, "reduce");
    return x;
  }
  await follow.press("Home");
  await expect(follow).toHaveValue("0");
  const off = await whiteCentre();
  await follow.press("End");
  await expect(follow).toHaveValue("100");
  const shift = await whiteCentre() - off;
  expect(shift).toBeGreaterThan(2);
  expect(shift).toBeLessThan(30);
});

test("the logo and ribbons flow at rest and react continuously under a stationary pointer", async ({ page, site }) => {
  await expect(site.locator("main")).toBeVisible();
  const canvas = page.locator("canvas.signal[data-painted]");
  await expect(canvas).toBeVisible();
  const disc = page.locator(".feature-wave .disc").first();
  const logo = await page.locator(".signal-logo").boundingBox();
  const box = await canvas.boundingBox();
  const centre = [logo.x + logo.width / 2, logo.y + logo.height / 2];
  const green = [logo.x + logo.width * .27, logo.y + logo.height * .45];
  // Sample the lower ribbon outside the full 350px hover radius.
  const ribbon = [box.x + box.width * .65, box.y + box.height * .86];
  const snapshot = () => canvas.evaluate((el, points) => {
    const bounds = el.getBoundingClientRect();
    return points.map(([x, y]) => {
      const left = (x - bounds.x) * el.width / bounds.width - 20;
      const top = (y - bounds.y) * el.height / bounds.height - 20;
      const data = el.getContext("2d").getImageData(left, top, 40, 40).data;
      return Array.from(data.filter((_, i) => i % 4 === 3));
    });
  }, [centre, green, ribbon]);
  const changed = (a, b) => a.filter((alpha, i) => Math.abs(alpha - b[i]) > 8).length / a.length;

  // Restart from reduced motion so both runs sample the same animation times.
  await page.clock.install();
  await page.clock.pauseAt(Date.now() + 2000);
  async function run(hover) {
    await setMotion(page, "no-preference");
    await expect(disc).not.toHaveCSS("animation-name", "none");
    if (hover) await page.mouse.move(...green);
    await page.clock.runFor(640);
    const first = await snapshot();
    await page.clock.runFor(480);
    const second = await snapshot();
    await setMotion(page, "reduce");
    await expect(disc).toHaveCSS("animation-name", "none");
    return [first, second];
  }
  await expect(disc).toHaveCSS("animation-name", "none");
  const [a, b] = await run(false);
  expect(changed(a[0], b[0]), "white centre").toBeGreaterThan(.1);
  expect(changed(a[1], b[1]), "green facet").toBeGreaterThan(.1);
  expect(changed(a[2], b[2]), "outer ribbon").toBeGreaterThan(.01);
  const [c, d] = await run(true);
  expect(changed(c[1], d[1]), "motion while hovering").toBeGreaterThan(.1);
  expect(changed(b[1], d[1]), "local pointer response").toBeGreaterThan(.15);
  const still = await snapshot();
  await page.clock.runFor(320);
  expect(await snapshot()).toEqual(still);

  // Remove wind so it can't mask an inactive pointer effect. Wait for the
  // initial push to settle, then compare the hovered facet and distant ribbon.
  await page.evaluate(() => window.ipgwMotion.set({ speed: 0 }));
  await setMotion(page, "no-preference");
  await page.clock.runFor(96);
  const rest = await snapshot();
  await page.mouse.move(...green);
  await page.clock.runFor(1600);
  const held = await snapshot();
  await page.clock.runFor(480);
  const later = await snapshot();
  expect(changed(rest[1], held[1]), "pointer push").toBeGreaterThan(.15);
  expect(changed(held[1], later[1]), "sway without wind").toBeGreaterThan(.05);
  expect(later[2]).toEqual(rest[2]);
  await page.mouse.move(1, 1);
  await page.clock.runFor(1600);
  expect(await snapshot()).toEqual(rest);
  await page.evaluate(() => window.ipgwMotion.set({ radius: 0 }));
  await page.mouse.move(...green);
  await page.clock.runFor(480);
  expect(await snapshot(), "zero radius disables hover").toEqual(rest);
  await page.evaluate(() => window.ipgwMotion.set({ radius: 350 }));
  await page.clock.runFor(480);
  expect(changed(rest[0], (await snapshot())[0]), "wider radius reaches the white centre").toBeGreaterThan(.1);
});

test("motion preview and console share settings only for the current page", async ({ page, site }, testInfo) => {
  await expect(site.locator("main")).toBeVisible();
  const panel = page.locator(".motion-preview");
  const settings = panel.locator("#motion-settings");
  const pin = panel.locator('button[name="pin"]');
  const speed = panel.locator('input[type="range"][name="speed"]');
  const sway = panel.locator('input[type="range"][name="sway"]');
  const follow = panel.locator('input[type="range"][name="follow"]');
  const radius = panel.locator('input[type="range"][name="radius"]');
  const hero = page.locator(".hero");
  const canvas = hero.locator("canvas.signal[data-painted]");
  const defaults = { speed: 25, sway: 55, follow: 60, radius: 350 };
  const read = () => page.evaluate(() => window.ipgwMotion.get());
  const url = page.url();
  await expect(panel).toHaveCount(0);
  await page.goto("/?motion=wind&pin=1");
  await expect(canvas).toBeVisible();
  await expect(panel).toHaveCount(0);
  await expect(hero).not.toHaveAttribute("data-pinned", "");
  await page.emulateMedia({ reducedMotion: "no-preference" });
  await page.goto(url);
  await expect(canvas).toBeVisible();
  await expect(hero.locator("canvas")).toHaveCount(1);
  expect(await read()).toEqual(defaults);
  for (const invalid of [{ radius: 351 }, { sway: .5 }, { unknown: 1 }]) {
    await expect(page.evaluate(patch => window.ipgwMotion.set({ speed: 80, ...patch }), invalid)).rejects.toThrow();
    expect(await read()).toEqual(defaults);
  }
  await page.evaluate(() => window.ipgwMotion.debug(true));
  await expect(settings).toBeVisible();
  await expect(follow).toHaveAccessibleName("平流跟随");
  await expect(settings).toContainText("350px");
  const track = await radius.boundingBox();
  await page.mouse.move(track.x + track.width - 8, track.y + track.height / 2);
  await page.mouse.down();
  await page.mouse.move(track.x + track.width * .36, track.y + track.height / 2, { steps: 5 });
  await expect(hero).toHaveAttribute("data-preview-radius", "");
  const dragged = Number(await radius.inputValue());
  expect(dragged).toBeGreaterThan(0);
  expect(dragged).toBeLessThan(200);
  expect(await hero.evaluate(el => getComputedStyle(el, "::before").width)).toBe(dragged * 2 + "px");
  await page.mouse.up();
  expect(await read()).toEqual({ ...defaults, radius: dragged });
  await expect(hero).not.toHaveAttribute("data-preview-radius", "");
  const followTrack = await follow.boundingBox();
  await page.mouse.move(followTrack.x + followTrack.width * .59, followTrack.y + followTrack.height / 2);
  await page.mouse.down();
  await expect(hero).toHaveAttribute("data-preview-hover", "");
  await page.mouse.up();
  await expect(hero).not.toHaveAttribute("data-preview-hover", "");
  await expect(pin).toHaveAttribute("aria-pressed", "false");
  await page.evaluate(() => window.ipgwMotion.reset());
  expect(await read()).toEqual(defaults);
  await expect(radius).toHaveValue("350");
  await page.evaluate(() => window.ipgwMotion.set({ sway: 0, follow: 25 }));
  await expect(sway).toHaveValue("0");
  await expect(follow).toHaveValue("25");
  await speed.press("ArrowRight");
  const adjusted = { ...defaults, speed: defaults.speed + 1, sway: 0, follow: 25 };
  expect(await page.evaluate(() => window.ipgwMotion.get("speed"))).toBe(adjusted.speed);
  await pin.click();
  await expect(hero).toHaveAttribute("data-pinned", "");
  await button(page, "切换明暗主题").click();
  await expect(page.locator("html")).toHaveAttribute("data-theme", "dark");
  expect(await read()).toEqual(adjusted);
  await page.screenshot({ path: testInfo.outputPath("motion-preview.png") });

  await page.setViewportSize({ width: 390, height: 844 });
  await expect(settings).toBeVisible();
  expect(await read()).toEqual(adjusted);
  await page.evaluate(() => window.ipgwMotion.debug(false));
  await expect(panel).toHaveCount(0);
  await expect(hero).not.toHaveAttribute("data-pinned", "");
  await page.evaluate(() => window.ipgwMotion.debug(true));
  await expect(settings).toBeVisible();
  await expect(panel).toBeInViewport({ ratio: 1 });
  const mark = await page.locator(".signal-logo").boundingBox();
  expect((await panel.boundingBox()).y).toBeGreaterThan(mark.y + mark.height);
  expect(await page.evaluate(() => window.ipgwMotion.debug())).toBe(false);
  expect(await page.evaluate(() => window.ipgwMotion.debug())).toBe(true);
  await expect(follow).toHaveValue("25");
  expect(page.url()).toBe(url);
  await page.reload();
  await expect(canvas).toBeVisible();
  await expect(panel).toHaveCount(0);
  expect(await read()).toEqual(defaults);
});

test("the cover keeps the mark clear of the navigation and title across orientations", async ({ page, site }, testInfo) => {
  await expect(site.locator("main")).toBeVisible();
  await expect(page.locator("canvas.signal[data-painted]")).toBeVisible();
  for (const theme of ["light", "dark"]) {
    if (theme === "dark") await button(page, "切换明暗主题").click();
    await expect(page.locator("html")).toHaveAttribute("data-theme", theme);
    for (const [width, height, stacked] of [
      [320, 568, true], [667, 375, false], [390, 844, true], [820, 640, true], [920, 561, true],
      [900, 585, true], [768, 741, true], [768, 840, true], [768, 841, true],
      [1326, 1248, true], [1440, 900, false], [1920, 960, false],
    ]) {
      await page.setViewportSize({ width, height });
      await checkCover(page);
      const mark = await page.locator(".signal-logo").boundingBox();
      const brand = await page.locator(".hero-brand").boundingBox();
      const title = await page.locator("#landing-title").boundingBox();
      const nav = await page.locator(".home-nav").boundingBox();
      // The 600 px PNG includes a transparent border, 50 px vertically and 76 px horizontally.
      expect(mark.y + mark.height * .083).toBeGreaterThan(nav.y + nav.height);
      expect(brand.y + brand.height).toBeLessThan(title.y);
      expect(title.y - brand.y - brand.height).toBeLessThan(title.height * .1);
      if (stacked) {
        expect(mark.y + mark.height * .92).toBeLessThan(brand.y);
        for (const selector of [".signal-logo", ".hero-brand", "#landing-title", ".intro p", ".project-note", ".intro .actions", ".platform-link", ".scroll-cue"]) {
          const box = await page.locator(selector).boundingBox();
          expect(Math.abs(box.x + box.width / 2 - width / 2), `${selector} at ${width}`).toBeLessThan(1);
        }
      } else expect(mark.x + mark.width * .875).toBeLessThan(title.x);
      if ([390, 1326, 1440, 1920].includes(width)) {
        await page.mouse.move(1, 1);
        await page.screenshot({ path: testInfo.outputPath(`cover-${width}-${theme}.png`) });
      }
      if (width === 1920) {
        const tail = await page.locator("canvas.signal").evaluate(el => {
          const ctx = el.getContext("2d");
          const visible = y => ctx.getImageData(0, Math.floor(el.height * y), el.width, 8).data
            .some((v, i) => i % 4 === 3 && v > 0);
          return [visible(.83), visible(.99)];
        });
        expect(tail).toEqual([true, false]);
        await page.screenshot({ path: testInfo.outputPath(`transition-${theme}.png`),
          fullPage: true, clip: { x: 0, y: height - 265, width, height: 420 } });
      }
    }
  }
});

test("the products menu opens the terminal and regains focus after fullscreen", async ({ page, site }, testInfo) => {
  await expect(site.locator("main")).toBeVisible();
  const products = page.locator('#home-links button[aria-controls="nav-products"]');
  const panel = page.locator("#nav-products");
  await expect(products).toHaveAccessibleName("产品");
  await products.click();
  await expect(products).toHaveAttribute("aria-expanded", "true");
  await expect(panel).toBeInViewport({ ratio: 1 });
  const cli = panel.locator('a[data-scene="cli"]');
  await expect(cli).toContainText("命令行演示");
  await page.screenshot({ path: testInfo.outputPath("nav-products.png") });
  await cli.click();
  await expect(products).toHaveAttribute("aria-expanded", "false");
  await expect(page.locator(".simulator")).toHaveAttribute("data-expanded", "true");
  await expect(page.locator(".terminal-window textarea")).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(products).toBeFocused();
  await expect(panel).toBeHidden();
  await expect(page.locator(".simulator")).toHaveAttribute("data-expanded", "false");
});

test("mobile Escape closes the guide panel before closing the menu", async ({ page, site }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await expect(site.locator("main")).toBeVisible();
  const menu = page.locator("#menu");
  const guides = page.locator('#home-links button[aria-controls="nav-guides"]');
  await menu.click();
  await expect(guides).toHaveAccessibleName("使用指南");
  await guides.click();
  await expect(guides).toHaveAttribute("aria-expanded", "true");
  const auth = page.locator('#nav-guides a[href="/guides/auth-methods/"]');
  await expect(auth).toContainText("选择登录方式");
  await expect(auth).toBeInViewport();
  await auth.focus();
  await page.keyboard.press("Escape");
  await expect(page.locator("#nav-guides")).toBeHidden();
  await expect(guides).toHaveAttribute("aria-expanded", "false");
  await expect(guides).toBeFocused();
  await expect(menu).toHaveAttribute("aria-expanded", "true");
  await page.keyboard.press("Escape");
  await expect(page.locator("#home-links")).toBeHidden();
  await expect(menu).toBeFocused();
});

test("the compact icon wave is purely decorative", async ({ page, site }, testInfo) => {
  await page.setViewportSize({ width: 2509, height: 1220 });
  await expect(site.locator("main")).toContainText("已在线");
  const wave = page.locator(".feature-wave");
  await expect(wave).toHaveAttribute("aria-hidden", "true");
  await expect(wave.locator("a,button,[tabindex]")).toHaveCount(0);
  const disc = wave.locator(".disc").first();
  expect((await disc.boundingBox()).width).toBeLessThanOrEqual(120);
  await expect(disc).toHaveCSS("animation-name", "none");
  await wave.screenshot({ path: testInfo.outputPath("divider.png") });
});

test("feature previews follow the selected theme in both directions", async ({ page, site }) => {
  await expect(site.locator("main")).toBeVisible();
  for (const [index, theme] of ["light", "dark", "light"].entries()) {
    if (index) await button(page, "切换明暗主题").click();
    await expect(page.locator("html")).toHaveAttribute("data-theme", theme);
    for (const feature of ["heatmap", "network", "tray"]) {
      const frame = page.locator('[data-feature="' + feature + '"] iframe');
      await frame.scrollIntoViewIfNeeded();
      const html = frame.contentFrame().locator("html");
      await expect(html).toHaveClass(theme === "dark" ? /dark/ : /^(?!.*dark)/);
      await expect(frame.contentFrame().getByRole("button").first()).toBeVisible();
    }
  }
});

test("both demo links lead to a full stage, with two explicit exits and Escape in fullscreen", async ({ page, site }) => {
  for (const link of [".intro .secondary", ".home-nav .nav-demo"]) {
    await page.evaluate(() => scrollTo(0, 0));
    await page.locator(link).click();
    await expect(page.locator(".simulator")).toHaveAttribute("data-expanded", "false");
    const box = await page.locator("#demo").boundingBox();
    const header = await page.locator(".home-nav").evaluate(e => e.closest("header").getBoundingClientRect().bottom);
    expect(Math.abs(box.y - header)).toBeLessThan(2);
    expect(Math.abs(box.y + box.height - page.viewportSize().height)).toBeLessThan(2);
  }
  for (const name of ["桌面", "命令行", "移动 WebUI"]) {
    await button(page, name).click();
    await button(page, "全屏体验").click();
    await expect(page.locator(".home-nav")).toBeHidden();
    const close = button(page, "关闭全屏体验");
    const box = await close.boundingBox();
    expect(box.y).toBeLessThan(30);
    expect(box.x).toBeGreaterThan(page.viewportSize().width - 80);
    await expect(button(page, "退出全屏")).toBeInViewport();
    if (name === "桌面") await close.click();
    if (name === "命令行") await page.keyboard.press("Escape");
    if (name === "移动 WebUI") await button(page, "退出全屏").click();
    await expect(button(page, "全屏体验")).toBeFocused();
    await expect(page.locator(".home-nav")).toBeVisible();
  }
});

test("narrow heatmap keeps square cells and consumes Shift-wheel and horizontal gestures", async ({ page, site }) => {
  await page.setViewportSize({ width: 1326, height: 850 });
  const frame = page.locator(".calendar-art iframe");
  await frame.evaluate(el => el.scrollIntoView({ block: "center" }));
  const chart = frame.contentFrame();
  const strip = chart.locator(".calendar-scroll");
  await expect(strip).toBeVisible();
  for (const width of [390, 1920, 1326]) {
    await page.setViewportSize({ width, height: 850 });
    await expect.poll(() => strip.evaluate(el => {
      const selected = el.querySelector('[aria-current="date"]')?.getBoundingClientRect();
      const bounds = el.getBoundingClientRect();
      return !!selected && selected.left >= bounds.left - 1 && selected.right <= bounds.right + 1;
    })).toBe(true);
  }
  await frame.evaluate(el => el.scrollIntoView({ block: "center" }));
  const cell = await chart.locator("button[data-date]").first().boundingBox();
  expect(cell.width).toBe(14);
  expect(cell.height).toBe(14);
  await strip.hover();
  const pageY = () => page.evaluate(() => scrollY);
  const before = await pageY();
  const left = () => strip.evaluate(el => el.scrollLeft);
  await strip.evaluate(el => el.scrollLeft = el.scrollWidth);
  const end = await left();
  expect(end).toBeGreaterThan(100);
  await page.keyboard.down("Shift");
  await page.mouse.wheel(0, -100);
  await expect.poll(left).toBeLessThan(end);
  await page.mouse.wheel(0, -2000);
  await expect.poll(left).toBe(0);
  await page.mouse.wheel(0, -120);
  await page.keyboard.up("Shift");
  await page.mouse.wheel(100, 0);
  await expect.poll(left).toBeGreaterThan(0);
  expect(await pageY()).toBe(before);
  await page.mouse.wheel(0, 100);
  await expect.poll(pageY).toBeGreaterThan(before);
});

test("a full sample year has quiet vacations and busier Fridays through Sundays", async ({ page, site }) => {
  await page.locator(".calendar-art").scrollIntoViewIfNeeded();
  const chart = page.frameLocator(".calendar-art iframe");
  const picker = chart.getByRole("combobox", { name: "年份" });
  const year = parseInt(await picker.innerText(), 10) - 1;
  await picker.click();
  await chart.getByRole("option", { name: year + " 年" }).click();
  const cells = chart.getByRole("group", { name: year + " 年上网流量" }).locator("button[data-date]");
  await expect(cells.first()).toBeAttached();
  const days = await cells.evaluateAll(nodes => nodes.map(({ dataset }) => ({
    month: Number(dataset.date.slice(5, 7)),
    weekday: new Date(dataset.date).getUTCDay(),
    level: Number(dataset.level),
  })));
  expect(days.length).toBeGreaterThanOrEqual(365);
  for (const month of [2, 8]) {
    expect(days.filter(d => d.month === month && d.level === 0).length).toBeGreaterThan(12);
  }
  const term = days.filter(d => [3, 4, 5, 6, 9, 10, 11, 12].includes(d.month));
  const mean = weekdays => {
    const sample = term.filter(d => weekdays.includes(d.weekday));
    return sample.reduce((sum, d) => sum + d.level, 0) / sample.length;
  };
  expect(mean([5, 6, 0])).toBeGreaterThan(mean([1, 2, 3, 4]));
});

test("feature links open the live heatmap and tray, including after a bill selection", async ({ page, site }) => {
  await page.locator("#demo .release").click();
  await expect(site.locator(".calendar-cells")).toBeVisible();
  await button(site, "结算账单").click();
  await expect(site.locator("main")).toContainText("BILL-");
  await button(page, "退出全屏").click();
  await page.locator(".calendar-art").scrollIntoViewIfNeeded();
  const chart = page.frameLocator(".calendar-art iframe");
  await button(chart, "周").click();
  const selected = chart.locator("[data-date]").nth(120);
  await selected.click();
  await page.locator("[data-detail]").click();
  await expect(button(site, "周")).toHaveAttribute("aria-pressed", "true");
  await expect(site.locator(".calendar-cells")).toBeVisible();
  await button(page, "退出全屏").click();
  await page.locator('.features a[data-scene="tray"]').click();
  const tray = page.frameLocator('.tray-popover iframe');
  await expect(tray.locator("body")).toContainText("已在线");
  await page.keyboard.press("Escape");
  await expect(page.locator(".tray-popover")).toHaveCount(0);
  await expect(button(page, "退出全屏")).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(page.locator(".home-nav")).toBeVisible();
});

test("wide demo preserves size, overlap and layer order through clicks and typing", async ({ page, site }, testInfo) => {
  await page.setViewportSize({ width: 2509, height: 1220 });
  await button(page, "切换明暗主题").click();
  await scrollToDemo(page);
  await expect(page.locator(".simulator")).toHaveAttribute("data-active", "desktop");
  await expect(site.locator("main")).toContainText("已在线");
  await expect(phone(page).locator("main")).toContainText("已在线");
  await expect(page.locator(".xterm-accessibility-tree")).toContainText("Username");
  const geometry = () => page.locator(".demo-window > div").evaluateAll(windows => windows.map(el => {
    const { x, y, width, height } = el.getBoundingClientRect();
    return { x, y, width, height, layer: getComputedStyle(el).zIndex };
  }));
  const initial = await geometry();
  for (const view of ["terminal", "phone", "desktop"]) {
    const frame = page.locator(".demo-window > ." + view + "-window");
    await frame.hover();
    await expect(frame).toHaveCSS("outline-style", "none");
  }
  const [terminal, desktop, mobile] = initial;
  expect(terminal.y + terminal.height).toBeLessThan(mobile.y + mobile.height);
  expect(mobile.y + mobile.height).toBeLessThan(desktop.y + desktop.height);
  expect(terminal.width).toBeGreaterThan(630);
  expect(desktop.width).toBeGreaterThan(1050);
  expect(mobile.width).toBeGreaterThan(310);
  expect(terminal.x + terminal.width).toBeGreaterThan(desktop.x);
  expect(desktop.x + desktop.width).toBeGreaterThan(mobile.x);
  expect([terminal.layer, desktop.layer, mobile.layer]).toEqual(["1", "2", "1"]);
  expect(desktop.width / desktop.height).toBeCloseTo(1040 / 700, 2);
  await checkPhoneFrame(page);
  const clear = await button(page.locator(".terminal-window"), "清屏").boundingBox();
  expect(clear.x + clear.width).toBeLessThan(desktop.x);
  await page.screenshot({ path: testInfo.outputPath("wide-dark.png") });
  const header = page.locator(".terminal-window header");
  await header.click({ position: { x: 24, y: 16 } });
  await expect(page.locator(".simulator")).toHaveAttribute("data-active", "cli");
  await expect(button(page, "命令行")).toHaveAttribute("aria-pressed", "true");
  await expect(page.locator(".terminal-window")).toHaveCSS("outline-style", "none");
  await expect(page.locator(".terminal-window textarea")).toBeFocused();
  await page.keyboard.type("account");
  await page.keyboard.press("Enter");
  await expect(page.locator(".xterm-accessibility-tree")).toContainText("Online Sessions");
  expect(await geometry()).toEqual(initial);
  await button(site, "在线设备").click();
  await expect(page.locator(".simulator")).toHaveAttribute("data-active", "desktop");
  await expect(site.locator("main")).toContainText("手机");
  await button(phone(page), "在线设备").click();
  await expect(phone(page).locator("main")).toContainText("手机");
  expect(await geometry()).toEqual(initial);
});

test("medium layouts switch views in place and retain both rows when height permits", async ({ page, site }) => {
  await page.setViewportSize({ width: 1326, height: 1248 });
  await scrollToDemo(page);
  const desktop = page.locator(".desktop-window");
  const terminal = page.locator(".terminal-window");
  await expect(terminal).toBeHidden();
  await expect(page.locator(".phone-window")).toBeHidden();
  const initial = await desktop.boundingBox();
  expect(initial.width).toBeGreaterThan(1100);
  expect(initial.width / initial.height).toBeCloseTo(1040 / 700, 2);
  await button(site, "套餐与账单").click();
  await button(page, "命令行").click();
  await expect(desktop).toBeHidden();
  expect(await terminal.boundingBox()).toEqual(initial);
  await button(terminal, "help").click();
  await expect(terminal.locator(".xterm-accessibility-tree")).toContainText("doctor");
  await button(page, "移动 WebUI").click();
  await checkPhoneFrame(page);
  await expect(terminal).toBeHidden();
  await button(page, "桌面").click();
  await expect(site.locator(".calendar-cells")).toBeVisible();
  await page.setViewportSize({ width: 1326, height: 760 });
  await scrollToDemo(page);
  const small = await desktop.boundingBox();
  expect(small.width / small.height).toBeCloseTo(1040 / 700, 2);
  await expect(desktop).toBeInViewport({ ratio: 1 });
  await page.setViewportSize({ width: 1100, height: 1800 });
  await scrollToDemo(page);
  await expect(terminal).toBeVisible();
  await checkPhoneFrame(page);
  const cli = await terminal.boundingBox();
  const mobile = await page.locator(".phone-window").boundingBox();
  expect(cli.height).toBeLessThan(mobile.height);
  expect(cli.y + cli.height / 2).toBeCloseTo(mobile.y + mobile.height / 2, 0);
  expect(cli.x + cli.width).toBeLessThan(mobile.x);
});

test("scrolling unfolds the windows and reduced motion leaves them in place", async ({ page, site }, testInfo) => {
  await page.setViewportSize({ width: 1920, height: 1000 });
  await expect(site.locator("main")).toBeVisible();
  const terminal = page.locator(".terminal-window");
  await expect(terminal).toHaveCSS("animation-name", "none");
  await page.emulateMedia({ reducedMotion: "no-preference" });
  const placeStage = y => page.locator(".demo-window").evaluate((el, top) => {
    window.scrollBy({ top: el.getBoundingClientRect().top - top, behavior: "instant" });
  }, y);
  await placeStage(740);
  const offset = el => parseFloat(getComputedStyle(el).translate);
  await expect.poll(() => terminal.evaluate(offset)).toBeGreaterThan(0);
  await expect.poll(() => page.locator(".phone-window").evaluate(offset)).toBeLessThan(0);
  await placeStage(155);
  for (const window of await page.locator(".demo-window > div").all()) {
    await expect(window).toHaveCSS("translate", "none");
    await expect(window).toHaveCSS("opacity", "1");
  }
  await page.screenshot({ path: testInfo.outputPath("desktop-light.png") });
});

test("xterm renders the startup logo and accepts typed styles and JSON", async ({ page, site }) => {
  // xterm updates its accessibility tree when the terminal enters the viewport.
  await scrollToDemo(page);
  await expect(site.locator("main")).toContainText("已在线");
  await button(page, "命令行").click();
  const terminal = page.locator(".terminal-window");
  const output = terminal.locator(".xterm-accessibility-tree");
  const input = terminal.locator("textarea.xterm-helper-textarea");
  await expect(output).toContainText(/ipgw-meta logo --style (?:pixel|shade|ascii)[\s\S]*ipgw-meta status[\s\S]*Username/);

  async function run(line) {
    await button(terminal, "清屏").click();
    await input.pressSequentially(line);
    await input.press("Enter");
  }
  await run("ipgw-meta logo --style shade");
  await expect(output).toContainText("▓▓");
  await run("ipgw-meta logo --style ascii");
  await expect(output).toContainText("________");
  await run("ipgw-meta --json logo --style shade");
  await expect(output).toContainText(/"available_styles":\s*\[\s*"pixel",\s*"shade",\s*"ascii"\s*\]/);
  await expect(output).toContainText(/"style":\s*"shade"/);
  await expect(output).not.toContainText("▓▓");
});

const bannerRows = (style, layout) => banners[downloads.cli][style].layouts[layout].rows
  .map(row => stripVTControlCharacters(row).trimEnd());
const terminalRows = async output => (await output.locator("[aria-posinset]").allTextContents())
  .map(row => row.trimEnd()).filter(Boolean);

test("terminal refits its startup banner after a hidden resize without replaying commands", async ({ page, site }) => {
  await page.setViewportSize({ width: 1920, height: 1000 });
  await scrollToDemo(page);
  await button(page, "命令行").click();
  const terminal = page.locator(".terminal-window");
  const output = terminal.locator(".xterm-accessibility-tree");
  const input = terminal.locator("textarea");
  await expect(output).toContainText("Username");
  const style = (await output.textContent()).match(/ipgw-meta logo --style (pixel|shade|ascii)/)[1];
  const requests = await site.locator("main").evaluateHandle(main => {
    const commands = [];
    main.ownerDocument.defaultView.addEventListener("message", ({ data }) => {
      if (data?.type === "ipgw-demo:cli") commands.push(data.command);
    });
    return commands;
  });
  const check = async layout => {
    await expect.poll(async () => {
      const rows = await terminalRows(output);
      return rows.slice(0, rows.findIndex(row => row.includes("ipgw-meta status")));
    }).toEqual(["❯ ipgw-meta logo --style " + style, ...bannerRows(style, layout)]);
  };
  await check(2);
  await button(terminal, "status").click();
  await expect(output).toContainText(/Username[\s\S]*Username/);
  await button(terminal, "--json").click();
  await input.pressSequentially("sttus");
  await input.press("Home");
  await input.press("ArrowRight");
  await input.press("ArrowRight");
  await button(page, "桌面").click();
  await page.setViewportSize({ width: 390, height: 910 });
  await button(page, "命令行").click();
  await check(0);
  await expect(output).toContainText(/Username[\s\S]*Username[\s\S]*sttus\s*$/);
  await input.press("a");
  await expect(output).toContainText(/❯ status\s*$/);
  await page.setViewportSize({ width: 1360, height: 900 });
  await button(page, "命令行").click();
  await check(2);
  await expect(button(terminal, "--json")).toHaveAttribute("aria-pressed", "true");
  await input.press("ArrowUp");
  await expect(output).toContainText(/ipgw-meta status\s*$/);
  await input.press("ArrowDown");
  await expect(output).toContainText(/❯ status\s*$/);
  expect(await requests.jsonValue()).toEqual(["status"]);
  await input.press("Control+l");
  await expect(output).not.toContainText("Username");
  await page.setViewportSize({ width: 390, height: 910 });
  await button(page, "命令行").click();
  await expect.poll(() => terminalRows(output)).toEqual(["❯ status"]);
});

test("terminal reselects all three generated logo layouts in fullscreen and respects clear", async ({ page, site }) => {
  await button(page, "命令行").click();
  await button(page, "全屏体验").click();
  const terminal = page.locator(".terminal-window");
  const output = terminal.locator(".xterm-accessibility-tree");
  const input = terminal.locator("textarea");
  await expect(output).toContainText("Username");
  await button(terminal, "清屏").click();
  await input.pressSequentially("logo --style all");
  await input.press("Enter");
  await expect(output).toContainText("Style C");
  // Use the actual terminal font and fullscreen margins, not an assumed desktop font.
  const middle = await terminal.locator(".xterm-rows").evaluate(el => {
    const ctx = document.createElement("canvas").getContext("2d");
    const css = getComputedStyle(el);
    ctx.font = css.fontSize + " " + css.fontFamily;
    return Math.round(innerWidth - el.offsetWidth + 76 * ctx.measureText("W").width);
  });
  for (const [width, layout] of [[390, 0], [middle, 1], [1360, 2]]) {
    await page.setViewportSize({ width, height: 1300 });
    await button(page, "命令行").click();
    const rows = ["pixel", "shade", "ascii"].flatMap(style =>
      [stripVTControlCharacters(banners[downloads.cli][style].heading), ...bannerRows(style, layout)]);
    // Only the headings may wrap at phone widths. Include all output to detect leftover artwork.
    const expected = ["❯ logo --style all", ...rows, "❯"];
    if (layout === 0) {
      const compact = lines => lines.join("").replace(/\s+/g, "");
      await expect.poll(async () => compact(await terminalRows(output))).toBe(compact(expected));
    } else {
      await expect.poll(() => terminalRows(output)).toEqual(expected);
    }
    await expect(output).not.toContainText("ipgw-meta status");
  }
  await button(terminal, "清屏").click();
  await expect.poll(() => terminalRows(output)).toEqual(["❯"]);
  await page.setViewportSize({ width: 390, height: 910 });
  await button(page, "命令行").click();
  await expect.poll(() => terminalRows(output)).toEqual(["❯"]);
});

test("terminal changes palette in place and keeps an editable command", async ({ page, site }) => {
  await page.setViewportSize({ width: 1920, height: 1000 });
  await scrollToDemo(page);
  await expect(site.locator("main")).toBeVisible();
  const terminal = page.locator(".terminal-window");
  const input = terminal.locator("textarea.xterm-helper-textarea");
  const output = terminal.locator(".xterm-accessibility-tree");
  const viewport = terminal.locator(".xterm-scrollable-element");
  await expect(output).toContainText("Username");
  await expect(viewport).toHaveCSS("background-color", "rgb(255, 255, 255)");
  await button(page, "命令行").click();
  await input.pressSequentially("xsttus");
  await input.press("Home");
  await input.press("Delete");
  await input.press("ArrowRight");
  await input.press("ArrowRight");
  await input.press("a");
  await expect(output).toContainText(/status\s*$/);
  await button(page, "切换明暗主题").click();
  await expect(viewport).toHaveCSS("background-color", "rgb(17, 17, 19)");
  await expect(output).toContainText(/Username[\s\S]*status\s*$/);
  await input.press("End");
  await input.pressSequentially(" --json");
  await input.press("Enter");
  await expect(output).toContainText('"network": "reachable"');
  await button(page, "切换明暗主题").click();
  await expect(viewport).toHaveCSS("background-color", "rgb(255, 255, 255)");
  await input.press("ArrowUp");
  await expect(output).toContainText(/status --json\s*$/);
});

for (const width of [1360, 320]) {
  test.describe("terminal at " + width, () => {
    test.use({ viewport: { width, height: 820 } });
    test("scene changes keep the output, JSON mode and command history until reset", async ({ page, site }) => {
      const simulator = page.locator(".simulator");
      const terminal = page.locator(".terminal-window");
      const output = terminal.locator(".xterm-accessibility-tree");
      const json = button(terminal, "--json");
      const input = terminal.locator("textarea.xterm-helper-textarea");
      const openTerminal = async () => {
        await button(page, "命令行").click();
        await expect(simulator).toHaveAttribute("data-active", "cli");
        // The toolbar can be visible while xterm pauses rendering below the fold.
        const screen = terminal.locator(".xterm-screen");
        await screen.scrollIntoViewIfNeeded();
        await expect(screen).toBeInViewport();
      };
      if (width === 320) {
        await expect(page.locator(".phone-window")).toBeVisible();
        await expect(terminal).toBeHidden();
      }
      await openTerminal();
      if (width === 320) await expect(page.locator(".desktop-window")).toBeHidden();
      await button(terminal, "account").click();
      await expect(output).toContainText("Online Sessions");
      await json.click();
      await expect(json).toHaveAttribute("aria-pressed", "true");

      await button(page, "桌面").click();
      await button(site, "在线设备").click();
      await expect(simulator).toHaveAttribute("data-active", "desktop");
      await expect(site.locator("main")).toContainText("手机");
      if (width === 320) await expect(terminal).toBeHidden();
      await expect(output).toBeAttached();
      await openTerminal();
      await expect(json).toHaveAttribute("aria-pressed", "true");
      await expect(output).toContainText("Online Sessions");
      // Recall the prior command and execute it again, this time in JSON mode.
      await input.press("ArrowUp");
      await expect(output).toContainText(/ipgw-meta account\s*$/);
      await input.press("Enter");
      await expect(output).toContainText('"online_session_count"');

      await button(page, "重置演示").click();
      await expect(simulator).toHaveAttribute("data-active", width === 320 ? "mobile" : "desktop");
      await openTerminal();
      await expect(json).toHaveAttribute("aria-pressed", "false");
      await expect(output).toContainText("Username");
      await expect(output).not.toContainText("online_session_count");
      await input.press("ArrowUp");
      await expect(output).toContainText(/ipgw-meta status\s*$/);
    });
  });
}

test("desktop, phone, tray and terminal share a synthetic session", async ({ page, site }) => {
  await page.setViewportSize({ width: 1920, height: 1000 });
  const mobile = phone(page).locator("main");
  await expect(site.locator("main")).toContainText("已在线");
  await expect(mobile).toContainText("已在线");
  await button(page, "logout").click();
  const indicator = page.locator(".tray-button span");
  await expect(indicator).toHaveAttribute("data-online", "false");
  await expect(button(page, "快控面板")).toHaveText("快控面板");
  await expect(button(page, "快控面板")).toHaveAttribute("title", "快控面板 · 离线");
  await expect(mobile).toContainText("离线");
  await expect(mobile).not.toContainText("已在线");
  await button(page, "快控面板").click();
  const tray = page.frameLocator('.tray-popover iframe');
  await expect(tray.locator("body")).toContainText("离线");
  await button(tray, "登录").click();
  await expect(indicator).toHaveAttribute("data-online", "true");
  await expect(mobile).toContainText("已在线");
  await tray.getByTitle("打开完整仪表盘").click();
  await expect(site.locator("main")).toContainText("已在线");
  await button(site, "密码登录").click();
  await expect(site.locator("body")).toContainText("演示不接收个人资料");
  await expect(site.locator('input[type="password"]:not([readonly])')).toHaveCount(0);
});

test("both demo calendars consume Escape before leaving the fullscreen showcase", async ({ page, site }) => {
  for (const [name, client] of [["桌面", site], ["移动 WebUI", phone(page)]]) {
    await button(page, name).click();
    await button(page, "全屏体验").click();
    await button(client, "套餐与账单").click();
    await button(client, "结算账单").click();
    const date = client.locator(".history-tools .date-choice");
    await date.press("Enter");
    const calendar = client.locator(".ip-calendar");
    await expect(calendar.getByRole("group", { name: "快捷日期范围" }).getByRole("button"))
      .toHaveText(["今天", "近 7 天", "近 30 天", "全部"]);
    await expect(button(calendar, "确定")).toBeInViewport();
    await button(calendar, "近 7 天").click();
    await expect(button(calendar, "近 7 天")).toHaveAttribute("aria-pressed", "true");
    await page.keyboard.press("Escape");
    await expect(calendar).toHaveCount(0);
    await expect(date).toBeFocused();
    await expect(date).toHaveText("全部日期");
    await expect(button(page, "退出全屏")).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(button(page, "全屏体验")).toBeFocused();
  }
});

test("opening logs in either client keeps the surrounding page in place", async ({ page, site }) => {
  await page.setViewportSize({ width: 1920, height: 1000 });
  const mobile = phone(page);
  await expect(mobile.locator("main")).toContainText("已在线");
  await scrollToDemo(page);
  const start = await page.evaluate(() => window.scrollY);
  expect(start).toBeGreaterThan(0);
  for (const client of [site, mobile]) {
    if (client === mobile) await button(client, "系统").click();
    await button(client, "日志").click();
    await expect(client.getByText("演示窗口已就绪")).toBeVisible();
    await button(client, "自动滚底：开").click();
    await button(client, "自动滚底：关").click();
    // Allow the effect and the first frames of any accidental smooth scroll to run.
    const position = await client.locator("main").evaluate(async main => {
      for (let i = 0; i < 4; i++) await new Promise(requestAnimationFrame);
      return [window.parent.scrollY, window.scrollY, main.scrollTop];
    });
    expect(position).toEqual([start, 0, 0]);
  }
});

test("remaining desktop views, QR simulation and safe profile form", async ({ page, site }) => {
  for (const [tab, title] of [
    ["网络网卡", "多网卡枚举"],
    ["日志", "运行日志"],
    ["设置与安全", "通用偏好"],
    ["账号配置", "已保存的账号配置"],
  ]) {
    await button(site, tab).click();
    await expect(site.locator("main")).toContainText(title);
  }
  await button(site, "新增配置").first().click();
  await expect(site.locator("input[readonly]").first()).toBeVisible();
  await button(page, "重置演示").click();
  await button(site, "扫码登录").click();
  await expect(site.locator("body")).toContainText("仅作演示，无需扫码");
  await expect(site.locator("body")).not.toContainText("仅作演示，无需扫码");
  await expect(site.locator("main")).toContainText("模拟扫码登录完成");
});

test("charts, navigation, theme and fullscreen", async ({ page, site }) => {
  await button(site, "套餐与账单").click();
  await expect(site.locator(".calendar-cells")).toBeVisible();
  await expect(site.locator(".calendar-cells button[data-date]").first()).toBeAttached();
  await button(site, "结算账单").click();
  await expect(site.locator("main")).toContainText("BILL-");
  await button(site, "缴费记录").click();
  await expect(site.locator("main")).toContainText("PAY-");
  await button(site, "在线设备").click();
  await expect(site.locator("main")).toContainText("手机");
  await button(site, "自动重连").click();
  await expect(site.locator("main")).toContainText("添加规则");
  await button(page, "切换明暗主题").click();
  await expect(site.locator("html")).toHaveClass(/dark/);
  await button(page, "全屏体验").click();
  await expect(page.locator(".home-nav")).toBeHidden();
  await button(page, "桌面").click({ timeout: 4000 });
  await page.keyboard.press("Escape");
  await expect(page.locator(".home-nav")).toBeVisible();
});

const guiRelease = "https://github.com/UnbalancedCat/ipgw-meta/releases/download/" + downloads.ui + "/ipgw-gui-";
for (const [platform, label, archive] of [
  ["Windows NT 10.0; Win64; x64", "Windows x64", "windows-amd64.zip"],
  ["Macintosh; Intel Mac OS X 10_15_7", "macOS Apple Silicon", "darwin-arm64.zip"],
]) {
  test.describe(label + " download", () => {
    test.use({ userAgent: `Mozilla/5.0 (${platform}) AppleWebKit/537.36 Chrome/140.0.0.0 Safari/537.36` });
    test("the primary action names the architecture and links to the archive", async ({ page, site }) => {
      await expect(site.locator("main")).toBeVisible();
      const action = page.locator(".intro .primary");
      await expect(action).toContainText(label);
      await expect(action).toHaveAttribute("href", guiRelease + archive);
      await page.setViewportSize({ width: 1142, height: 790 });
      const secondary = page.locator(".intro .secondary");
      expect((await action.boundingBox()).y).toBeCloseTo((await secondary.boundingBox()).y);
      await expect(page.locator(".intro .platform-link")).toHaveAttribute("href", "#install");
      await page.locator(".intro .platform-link").click();
      await expect(button(page, label)).toHaveAttribute("aria-pressed", "true");
    });
  });
}

test.describe("mobile download", () => {
  test.use({ userAgent: "Mozilla/5.0 (Linux; Android 14) AppleWebKit/537.36 Chrome/140.0.0.0 Mobile Safari/537.36",
    viewport: { width: 320, height: 820 } });
  test("the primary action leads to the platform selector", async ({ page, site }) => {
    await expect(phone(page).locator("main")).toBeVisible();
    const action = page.locator(".intro .primary");
    await expect(action).toHaveAttribute("href", "#install");
    await action.click();
    await expect(page.locator(".installer")).toBeInViewport();
  });
});

test("release asset selection and Chinese documentation search", async ({ page, site }) => {
  await expect(site.locator("main")).toBeVisible();
  await page.locator(".home-nav .get-app").click();
  await expect(page.locator(".installer")).toBeInViewport();
  await button(page, "Windows x64").click();
  const links = page.locator(".downloads .primary");
  await expect(links).toHaveAttribute("href", guiRelease + "windows-amd64.zip");
  await expect(page.locator(".command code")).toContainText("releases/download/" + downloads.ui + "/install-ui.ps1");
  await expect(page.locator(".command code")).toContainText("-Version " + downloads.ui);
  await button(page, "Linux x64").click();
  await expect(links).toHaveCount(2);
  await button(page, "独立 WebUI").click();
  await button(page, "Linux ARM64").click();
  await expect(links).toHaveAttribute("href", /ipgw-web-linux-arm64\.tar\.gz$/);
  await expect(page.locator(".command code")).toContainText("--component web");
  await button(page, "命令行 CLI").click();
  await expect(page.locator(".command code")).toContainText("releases/download/" + downloads.cli + "/install.sh");
  await expect(links).toHaveAttribute("href", "https://github.com/UnbalancedCat/ipgw-meta/releases/download/" + downloads.cli + "/ipgw-meta-linux-arm64.tar.gz");
  await button(page, "Docker").click();
  await expect(page.locator(".command")).toContainText("ipgw-meta:" + downloads.docker);
  await page.locator("[data-open-modal]").click();
  await page.locator("dialog input").first().fill("热力图");
  await expect(page.locator("dialog[open]")).toContainText("找到");
  await page.locator('dialog a[href*="/guides/devices-and-billing/"]').first().click({ timeout: 5000 });
  await expect(page.locator("h1")).toHaveText("在线设备与账单");
});

for (const width of [320, 390, 768, 1024]) {
  test("responsive demo and downloads at " + width, async ({ page, site }) => {
    await page.setViewportSize({ width, height: 820 });
    await expect((width < 1024 ? phone(page) : site).locator("main")).toBeVisible();
    await checkCover(page);
    await scrollToDemo(page);
    const fits = element => {
      const rect = element.getBoundingClientRect();
      return rect.left >= -1 && rect.right <= innerWidth + 1 && element.scrollWidth <= element.clientWidth + 1;
    };
    for (const selector of ["html", ".demo-bar", ".scenes", ".home-nav", ".intro h1", ".actions", ".features", ".installer"]) {
      expect(await page.locator(selector).evaluate(fits), selector).toBe(true);
    }
    for (const selector of [".demo-bar", ".scenes button[aria-pressed=true]"]) {
      const pill = await page.locator(selector).evaluate(el =>
        parseFloat(getComputedStyle(el).borderTopLeftRadius) >= el.offsetHeight / 2);
      expect(pill, selector).toBe(true);
    }
    await button(page, "桌面").click();
    await button(site, "套餐与账单").click();
    await expect(site.locator(".calendar-cells")).toBeVisible();
    await expect(button(page, "快控面板")).toHaveText("快控面板");
    expect(await page.locator(".tray-button").evaluate(fits)).toBe(true);
    await button(page, "快控面板").click();
    await expect(page.locator(".tray-popover")).toBeInViewport({ ratio: 0.98 });
    await button(page, "重置演示").click();
    await expect((width < 1024 ? phone(page) : site).locator("main")).toContainText("校园网连接状态");
    await page.goto("/getting-started/desktop-gui/");
    await expect(page.locator('img[src="/screenshots/tray.png"]')).toBeVisible();
    expect(await page.locator("html").evaluate(fits)).toBe(true);
  });
}

test.describe("offline terminal", () => {
  test.use({ viewport: { width: 1920, height: 1000 } });

  async function openCli(page, site) {
    await expect(site.locator("main")).toContainText("已在线");
    await button(page, "命令行").click();
    await button(page, "全屏体验").click();
    const terminal = page.locator(".terminal-window");
    const input = terminal.locator("textarea.xterm-helper-textarea");
    const output = terminal.locator(".xterm-accessibility-tree");
    await expect(output).toContainText("Username");
    return async (line, expected) => {
      await button(terminal, "清屏").click();
      await input.pressSequentially(line);
      await input.press("Enter");
      await expect(output, line).toContainText(expected);
    };
  }

  test("version, account help, profiles and network interfaces are available offline", async ({ page, site }) => {
    const run = await openCli(page, site);
    await run("ipgw-meta", "Username");
    await run("ipgw-meta --version", "IPGW-Meta " + downloads.cli);
    await run("ipgw-meta account --help", /usage[\s\S]*bills[\s\S]*recharges/);
    await run("ipgw-meta profile list", "campus");
    await run("ipgw-meta network list", "10.10.24.108");
  });

  test("launcher help aliases are read-only and distinct from ipgw-meta commands", async ({ page, site }) => {
    const run = await openCli(page, site);
    await run("ipgw help", /ipgw help mode[\s\S]*ipgw mode set <meta\|legacy>/);
    await run("ipgw help mode", /ipgw mode \[show\][\s\S]*IPGW_MODE/);
    await run("ipgw mode -h", "launcher.yaml");
    for (const command of ["ipgw help mode --json", "ipgw mode --help --output=json"]) {
      await run(command, /"command":\s*"mode\.help"[\s\S]*"ok":\s*true[\s\S]*"command":\s*"mode"/);
    }
    await run("ipgw mode set legacy", "演示仅支持 ipgw help mode");
    await run("ipgw-meta help mode --json", /"code":\s*"invalid_argument"/);
    await run("ipgw status", "Username");
  });

  test("terminal billing and diagnostics use the offline samples", async ({ page, site }) => {
    const run = await openCli(page, site);
    await run("account usage --page 2", /Usage · Page 2[\s\S]* B\)/);
    await run("account bills", /BILL-[\s\S]*CNY/);
    await run("account recharges", /CNY/);
    await run("doctor --probe", /gateway\s+pass/);
    await run("network scan --scope bound --bind-ip 10.10.24.108", /10\.10\.24\.108\s+reachable/);
  });

  test("device changes in the terminal reach the account summary and tray", async ({ page, site }) => {
    const run = await openCli(page, site);
    const tray = page.locator(".tray-button span");
    await run("ipgw-meta session list", /9001[\s\S]*9004/);
    await run("ipgw-meta session kick 9001", /9001\s+kicked/);
    await expect(tray).toHaveAttribute("data-online", "false");
    await run("ipgw-meta account summary --json", /"online_session_count":\s*1/);
    await run("ipgw-meta login", "logged_in");
    await expect(tray).toHaveAttribute("data-online", "true");
    await run("ipgw-meta account summary", /Online Sessions:\s*2/);
  });

  test("invalid session arguments leave the demo account and tray unchanged", async ({ page, site }) => {
    const run = await openCli(page, site);
    await run("ipgw-meta --json session kick 9001 --all --yes", /"ok":\s*false[\s\S]*"code":\s*"invalid_argument"/);
    await run("ipgw-meta --json account", /"online_session_count":\s*2/);
    await expect(page.locator(".tray-button span")).toHaveAttribute("data-online", "true");
  });
});
