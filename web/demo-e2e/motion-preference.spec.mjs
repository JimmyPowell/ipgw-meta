import { expect, test } from "@playwright/test";

test.beforeEach(async ({ page, baseURL }) => {
  await page.emulateMedia({ reducedMotion: "no-preference" });
  await page.route("**/*", route => {
    const { origin, pathname } = new URL(route.request().url());
    return origin === baseURL && !pathname.startsWith("/api/") ? route.continue() : route.abort();
  });
});

const control = (page, name) => page.getByRole("button", { name, exact: true });
const writes = page => page.evaluate(() => window.signalWrites);

test("a static particle poster covers a delayed worker and the handoff stays in place", async ({ page }) => {
  let release;
  const waiting = new Promise(resolve => { release = resolve; });
  await page.route(/signal\.worker-.*\.js/, async route => { await waiting; await route.continue(); });
  await page.goto("/", { waitUntil: "domcontentloaded" });
  const poster = page.locator(".signal-poster");
  const live = page.locator("canvas.signal");
  try {
    await expect.poll(() => poster.evaluate(img => img.naturalWidth)).toBeGreaterThan(600);
    await expect(poster).toHaveCSS("opacity", "1");
    await expect(live).toHaveCSS("opacity", "0");
    await expect(page.locator(".intro .actions")).toBeInViewport();
    const base = await page.locator(".signal-logo").boundingBox();
    const rect = await poster.boundingBox();
    expect(rect.x + rect.width / 2).toBeCloseTo(base.x + base.width / 2, 1);
    expect(rect.y + rect.height / 2).toBeCloseTo(base.y + base.height / 2, 1);
    expect(rect.width / base.width).toBeCloseTo(1.25, 2);
  } finally { release(); }
  await expect(live).toHaveAttribute("data-painted", "");
  await expect(live).toHaveCSS("transition-duration", "0.6s");
  await expect(live).toHaveCSS("opacity", "1");
  await expect(poster).toHaveCSS("opacity", "0");
});

test("the motion switch stops canvas work, persists across pages, and resumes from the mobile menu", async ({ page }) => {
  await page.addInitScript(() => {
    window.signalWrites = 0;
    const write = CanvasRenderingContext2D.prototype.putImageData;
    CanvasRenderingContext2D.prototype.putImageData = function (...args) {
      if (this.canvas.classList.contains("signal")) window.signalWrites++;
      return write.apply(this, args);
    };
  });
  await page.goto("/");
  await expect.poll(() => writes(page)).toBeGreaterThan(1);
  await page.locator("#demo").evaluate(el => el.scrollIntoView({ block: "start", behavior: "instant" }));
  await page.waitForTimeout(240);
  const atDemo = await writes(page);
  await page.waitForTimeout(300);
  expect(await writes(page)).toBe(atDemo);
  await page.evaluate(() => scrollTo({ top: 0, behavior: "instant" }));
  await expect.poll(() => writes(page)).toBeGreaterThan(atDemo);
  await control(page, "关闭动画").click();
  await expect(page.locator(".signal-poster")).toHaveCSS("opacity", "1");
  await expect(page.locator(".feature-wave .disc").first()).toHaveCSS("animation-name", "none");
  const stopped = await writes(page);
  await page.waitForTimeout(280);
  expect(await writes(page)).toBe(stopped);
  await expect(page.locator(".signature")).toHaveCSS("animation-name", "none");
  await expect(page.locator(".signature .original")).toBeHidden();
  await page.goto("/guides/network-and-reconnect/");
  await expect(control(page, "开启动画")).toBeVisible();
  await expect(page.locator(".reading-body")).toHaveCSS("animation-name", "none");
  await control(page, "搜索").click();
  await expect(page.locator(".palette-scroll")).toHaveCSS("animation-name", "none");

  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/");
  await page.reload();
  await control(page, "菜单").click();
  await expect(control(page, "开启动画")).toBeVisible();
  expect(page.workers().some(worker => worker.url().includes("signal.worker"))).toBe(false);
  expect(await writes(page)).toBe(0);
  await control(page, "开启动画").click();
  await expect.poll(() => writes(page)).toBeGreaterThan(1);
  await page.reload();
  await expect(page.locator("canvas.signal[data-painted]")).toBeVisible();
  await page.emulateMedia({ reducedMotion: "reduce" });
  await control(page, "菜单").click();
  await expect(control(page, "系统已关闭动画")).toBeDisabled();
  await expect(page.locator(".signal-poster")).toHaveCSS("transition-duration", "0s");
});

async function positionSignature(signature, position) {
  // Measure entry against the stationary container, never against the animated SVG.
  const error = await signature.evaluate(async (el, { visible, room }) => {
    const box = el.getBoundingClientRect();
    const gap = room ?? (visible - 1) * box.height;
    const top = scrollY + box.bottom - innerHeight + gap;
    // The first whole pixel at or beyond 65% avoids rounding below the trigger on phones.
    window.scrollTo({ top: visible === .65 ? Math.ceil(top) : top, behavior: "instant" });
    await new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)));
    return Math.abs(innerHeight - el.getBoundingClientRect().bottom - gap);
  }, position);
  expect(error).toBeLessThan(1);
}

const markScale = signature => signature.evaluate(el =>
  el.querySelector(".current").getBoundingClientRect().width / el.getBoundingClientRect().width);
const markMask = signature => signature.locator(".original").evaluate(el => parseFloat(getComputedStyle(el).maskPosition));

async function checkSignatureThresholds(signature, collapsed) {
  const original = signature.locator(".original");
  await positionSignature(signature, { visible: .51 });
  await expect(signature).toHaveAttribute("data-expanded");
  await expect(original).toBeHidden();
  expect(await markScale(signature)).toBeCloseTo(1, 2);

  await positionSignature(signature, { visible: .49 });
  await expect(signature).not.toHaveAttribute("data-expanded");
  await expect(original).toBeVisible();
  await expect.poll(() => markMask(signature)).toBe(100);
  await expect.poll(() => markScale(signature)).toBeCloseTo(collapsed, 2);

  await positionSignature(signature, { visible: .64 });
  await expect(signature).not.toHaveAttribute("data-expanded");
  expect(await markMask(signature)).toBe(100);
  await positionSignature(signature, { visible: .65 });
  await expect(signature).toHaveAttribute("data-expanded");
  await expect(original).toBeHidden();
  await expect.poll(async () => Math.abs(await markScale(signature) - .88)).toBeLessThan(.02);
}

test("Meta grows with the final scroll and retracts only after half the desktop mark leaves view", async ({ page }) => {
  await page.goto("/");
  const signature = page.locator(".signature");
  const original = signature.locator(".original");
  await expect(original).toBeVisible();
  await expect(signature.locator("text")).toHaveText(["IPGW", "-Meta"]);
  const baselines = await signature.locator("text").evaluateAll(nodes => nodes.map(node => node.getAttribute("y")));
  expect(baselines[0]).toBe(baselines[1]);
  await positionSignature(signature, { visible: .63 });
  await expect(signature).not.toHaveAttribute("data-expanded");
  expect(await markMask(signature)).toBe(100);
  const collapsed = await markScale(signature);

  await positionSignature(signature, { visible: .67 });
  await expect(signature).toHaveAttribute("data-expanded");
  const stopped = await page.evaluate(() => scrollY);
  await expect(original).toBeHidden();
  await expect.poll(() => markMask(signature)).toBeLessThan(1);
  await expect.poll(async () => Math.abs(await markScale(signature) - .88)).toBeLessThan(.02);
  expect(await page.evaluate(() => scrollY)).toBe(stopped);

  await positionSignature(signature, { room: 20 });
  await expect.poll(() => markScale(signature)).toBeGreaterThan(.9);
  const partial = await markScale(signature);
  expect(partial).toBeLessThan(.995);
  // A small upward correction must not rewind the part already revealed.
  await positionSignature(signature, { room: 0 });
  await expect(signature).toHaveAttribute("data-expanded");
  expect(await markScale(signature)).toBeGreaterThanOrEqual(partial - .002);
  await positionSignature(signature, { room: 85 });
  await expect.poll(() => markScale(signature)).toBeCloseTo(1, 2);

  await page.evaluate(() => scrollTo({ top: document.documentElement.scrollHeight, behavior: "instant" }));
  await expect.poll(() => signature.evaluate(el => innerHeight - el.getBoundingClientRect().bottom)).toBeGreaterThan(220);
  await positionSignature(signature, { room: 180 });
  await expect(signature).toHaveAttribute("data-expanded");
  await expect(original).toBeHidden();
  expect(await markScale(signature)).toBeCloseTo(1, 2);
  await positionSignature(signature, { room: 120 });
  await expect(signature).toHaveAttribute("data-expanded");
  await expect(signature).toBeInViewport({ ratio: .99 });
  await checkSignatureThresholds(signature, collapsed);
});

test("the mobile mark holds its state between 50% and 65% visibility", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/");
  const signature = page.locator(".signature");
  const collapsed = await markScale(signature);
  await positionSignature(signature, { room: 85 });
  await expect(signature.locator(".original")).toBeHidden();
  await expect.poll(() => markScale(signature)).toBeCloseTo(1, 2);
  await checkSignatureThresholds(signature, collapsed);
});

test("the mark follows the last threshold crossed after a quick reversal in a short window", async ({ page }) => {
  await page.setViewportSize({ width: 2193, height: 665 });
  await page.goto("/");
  const signature = page.locator(".signature");
  await positionSignature(signature, { visible: .72 });
  await expect(signature).toHaveAttribute("data-expanded");
  await positionSignature(signature, { visible: .51 });
  await expect(signature).toHaveAttribute("data-expanded");
  await positionSignature(signature, { visible: .49 });
  await expect(signature).not.toHaveAttribute("data-expanded");
  await positionSignature(signature, { visible: .65 });
  await expect(signature).toHaveAttribute("data-expanded");
  await expect(signature.locator(".original")).toBeHidden();
  await expect.poll(async () => Math.abs(await markScale(signature) - .88)).toBeLessThan(.02);
});

test("the whole Meta suffix stays visible through the last wheel steps", async ({ page }) => {
  await page.emulateMedia({ colorScheme: "dark" });
  await page.goto("/");
  const signature = page.locator(".signature");
  const original = signature.locator(".original");
  for (const [width, height, remaining] of [[2560, 1300, 220], [2193, 665, 180], [1366, 768, 150], [390, 844, 150]]) {
    await page.setViewportSize({ width, height });
    // Reset the reveal between viewport sizes so each pass begins from above.
    await positionSignature(signature, { visible: .1 });
    await expect(signature).not.toHaveAttribute("data-expanded");
    await page.evaluate(px => window.scrollTo({
      top: document.documentElement.scrollHeight - innerHeight - px, behavior: "instant",
    }), remaining);
    await expect(original).toBeHidden();
    await expect(signature).toBeInViewport({ ratio: .99 });
    const box = await signature.boundingBox();
    expect(box.x + box.width / 2).toBeCloseTo(width / 2, 0);
    await page.mouse.move(width / 2, box.y + box.height / 2);
    await page.mouse.wheel(0, 120);
    await expect.poll(() => page.evaluate(() => document.documentElement.scrollHeight - innerHeight - scrollY))
      .toBeLessThanOrEqual(remaining - 119);
    await expect(original).toBeHidden();
    await page.keyboard.press("End");
    await expect.poll(() => page.evaluate(() => document.documentElement.scrollHeight - innerHeight - scrollY))
      .toBeLessThan(1);
    await expect(original).toBeHidden();
    await expect.poll(() => markScale(signature)).toBeCloseTo(1, 2);
    const finalBox = await signature.boundingBox();
    const header = await page.locator(".page > header").boundingBox();
    expect(finalBox.x).toBeCloseTo(box.x, 1);
    expect(finalBox.y).toBeGreaterThanOrEqual(header.y + header.height);
  }
});

test("download streams keep their rhythm on narrow screens and their position across resizes", async ({ page }) => {
  // Install on the empty page before the showcase can create its demo frames.
  await page.clock.install();
  await page.emulateMedia({ reducedMotion: "reduce" });
  await page.goto("/#install");
  const install = page.locator("#install");
  await install.locator("astro-island[ssr]").waitFor({ state: "detached" });
  await page.evaluate(() => document.fonts.ready);
  const streams = install.locator(".install-stream canvas");
  await expect(streams).toHaveCount(2);
  // Track the first grain on each side, before canvas rasterization rounds subpixel movement.
  await streams.evaluateAll(elements => elements.forEach(canvas => {
    const ctx = canvas.getContext("2d");
    const { clearRect, fillRect } = ctx;
    let first;
    ctx.clearRect = function (...args) {
      first = true;
      clearRect.apply(this, args);
    };
    ctx.fillRect = function (x, y, w, h) {
      if (first) {
        first = false;
        canvas.sample = { width: canvas.clientWidth, u: x / canvas.clientWidth, v: y / canvas.clientHeight };
      }
      fillRect.call(this, x, y, w, h);
    };
  }));
  const samples = () => streams.evaluateAll(elements => elements.map(el => el.sample));
  const toggle = page.locator(".motion-toggle").first();
  await page.clock.pauseAt(Date.now() + 2000);
  let previous;
  for (const [width, height] of [[320, 720], [390, 844], [844, 390], [1920, 960], [390, 844]]) {
    await page.setViewportSize({ width, height });
    await install.evaluate(el => el.scrollIntoView({ block: "center", behavior: "instant" }));
    await expect.poll(() => streams.evaluateAll(elements =>
      elements.every(el => el.sample?.width === el.clientWidth))).toBe(true);
    const [left, right] = await streams.evaluateAll(elements => elements.map(el => el.getBoundingClientRect().toJSON()));
    expect(left.width).toBeGreaterThanOrEqual(400);
    expect(right.width).toBe(left.width);
    if (width <= 844) {
      expect(left.right).toBeGreaterThan(right.left);
      expect(await install.evaluate(el => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(1);
      await expect(install.locator(".install-stream")).toHaveCSS("pointer-events", "none");
      await expect(install.locator(".install-stream")).toHaveCSS("z-index", "-1");
      await expect(install.locator(".command button")).toBeEnabled();
    }
    const before = await samples();
    if (previous) {
      before.forEach(({ u, v }, i) => {
        expect(u).toBeCloseTo(previous[i].u, 6);
        expect(v).toBeCloseTo(previous[i].v, 6);
      });
    }
    await page.clock.runFor(256);
    expect(await samples(), "system reduced motion").toEqual(before);
    await page.emulateMedia({ reducedMotion: "no-preference" });
    await expect(toggle).toBeEnabled();
    await page.clock.runFor(512);
    await page.emulateMedia({ reducedMotion: "reduce" });
    await expect(toggle).toBeDisabled();
    previous = await samples();
    previous.forEach(({ u, v, width: margin }, i) => {
      // At every screen size the same seeded grain travels ~3 CSS px in half a second.
      const distance = (u - before[i].u) * margin;
      expect(distance).toBeGreaterThan(2.5);
      expect(distance).toBeLessThan(3.5);
      expect(Math.abs(v - before[i].v)).toBeLessThan(.02);
    });
  }
});

test("particles part around a stationary mouse on either margin and flow back on release", async ({ page }) => {
  await page.setViewportSize({ width: 1920, height: 960 });
  await page.goto("/");
  await page.locator("#install").evaluate(el => el.scrollIntoView({ block: "center", behavior: "instant" }));
  const streams = page.locator(".install-stream canvas");
  for (const [side, u, v] of [[0, .28, .62], [1, .72, .38]]) {
    const canvas = streams.nth(side);
    await expect(canvas).toBeInViewport({ ratio: .99 });
    // Measure just the region under the cursor. The rest of the stream never stops moving.
    const density = () => canvas.evaluate((el, [u, v]) => {
      const pixels = el.getContext("2d").getImageData(el.width * u - 13, el.height * v - 13, 26, 26).data;
      return pixels.reduce((a, value, i) => i % 4 === 3 ? a + value : a, 0);
    }, [u, v]);
    await expect.poll(density).toBeGreaterThan(4000);
    const box = await canvas.boundingBox();
    await page.mouse.move(box.x + box.width * u, box.y + box.height * v);
    // Simulate late content above the viewport and the corresponding scroll
    // adjustment. The stream stays at the same position under the pointer.
    await canvas.evaluate(el => {
      const top = el.getBoundingClientRect().top;
      const spacer = document.createElement("div");
      spacer.style.height = "2px";
      document.body.prepend(spacer);
      window.scrollBy({ top: el.getBoundingClientRect().top - top, behavior: "instant" });
    });
    await expect.poll(density).toBeLessThan(3000);
    await page.mouse.move(960, 480);
    await expect.poll(density).toBeGreaterThan(4000);
  }
});

test("desktop download streams stay in the margins and stop when paused or off screen", async ({ page }) => {
  await page.setViewportSize({ width: 1920, height: 960 });
  await page.goto("/#install");
  const canvas = page.locator(".install-stream canvas");
  const pixels = () => canvas.first().evaluate(el => el.toDataURL());
  // Hydration can replace the server's default command with the detected OS's command.
  const install = page.locator("#install");
  await expect(install).toBeInViewport();
  await install.locator("astro-island[ssr]").waitFor({ state: "detached" });
  await page.evaluate(() => document.fonts.ready);
  const command = install.locator(".command");
  await expect(command).toBeInViewport();
  const box = await command.boundingBox();
  const left = await canvas.first().boundingBox();
  const right = await canvas.last().boundingBox();
  expect(left.x + left.width).toBeLessThan(box.x);
  expect(right.x).toBeGreaterThan(box.x + box.width);
  const first = await pixels();
  await expect.poll(async () => (await pixels()) !== first).toBe(true);
  await control(page, "关闭动画").click();
  const paused = await pixels();
  const rect = await canvas.first().boundingBox();
  await page.mouse.move(rect.x + rect.width * .28, rect.y + rect.height * .62);
  await page.waitForTimeout(300);
  expect((await pixels()) === paused).toBe(true);
  await control(page, "开启动画").click();
  await expect.poll(async () => (await pixels()) !== paused).toBe(true);
  await page.evaluate(() => window.scrollTo({ top: 0, behavior: "instant" }));
  await expect(canvas.first()).not.toBeInViewport();
  await page.waitForTimeout(150);
  const hidden = await pixels();
  await page.waitForTimeout(250);
  expect((await pixels()) === hidden).toBe(true);
});
