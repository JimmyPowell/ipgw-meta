import { test, expect } from "./fixture.mjs";

test.use({ viewport: { width: 390, height: 800 }, hasTouch: true });

test("touch drag previews a group, cancel restores it, release commits once", async ({ app, page }) => {
  await app.start();
  const nav = page.getByRole("navigation", { name: "主导航" });
  const buttons = nav.getByRole("button");
  const current = nav.locator('[aria-current="page"]');
  const pill = nav.locator(".apple-liquid-pill");
  const box = await nav.boundingBox();
  const touch = await page.context().newCDPSession(page);
  const send = (type, offset) => touch.send("Input.dispatchTouchEvent", {
    type,
    touchPoints: offset == null ? [] : [{ x: box.x + offset, y: box.y + box.height / 2 }],
  });
  const pressure = () => pill.evaluate(el => Number(getComputedStyle(el, "::before").opacity));
  const geometry = () => buttons.evaluateAll(nodes => nodes.map(node => {
    const { x, y, width, height } = node.getBoundingClientRect();
    return [x, y, width, height];
  }));
  const initial = await geometry();
  expect(initial.every(([, , w, h]) => w >= 44 && h >= 44)).toBe(true);
  await send("touchStart", box.width / 6);
  await expect.poll(pressure).toBeGreaterThan(0.9);
  const raised = await pill.boundingBox();
  expect(raised.x).toBeLessThan(box.x - 4);
  expect(raised.y).toBeLessThan(box.y - 4);
  expect(raised.y + raised.height).toBeGreaterThan(box.y + box.height + 4);
  await send("touchMove", box.width * 5 / 6);
  await expect(nav.locator(".dock-active")).toHaveText("系统");
  await expect(current).toHaveText("状态");
  expect(await geometry()).toEqual(initial);
  await send("touchCancel");
  await expect.poll(pressure).toBe(0);
  await expect(nav.locator(".dock-active")).toHaveText("状态");

  await send("touchStart", box.width / 6);
  await send("touchMove", box.width / 2);
  await send("touchEnd");
  await expect(current).toHaveText("配置");
  await app.navigate("网络网卡", "多网卡枚举");
  await buttons.nth(2).tap();
  await expect(current).toHaveText("系统");
  await buttons.nth(1).press("Enter");
  await expect(page.locator("main")).toContainText("多网卡枚举");
  await buttons.nth(1).tap();
  await expect(page.locator("main")).toContainText("已保存的账号配置");
});

test("light frost stays on the dock and text tabs animate in one row on narrow screens", async ({ app, page }) => {
  await page.setViewportSize({ width: 320, height: 700 });
  await app.start();
  const dock = page.locator(".apple-liquid-dock");
  await expect(dock.locator("filter")).toHaveCount(2);
  const frost = () => dock.evaluate(el => getComputedStyle(el, "::after").backdropFilter);
  await expect.poll(frost).toContain("blur(2px)");
  const tabs = page.locator(".safe-top-bar button");
  await expect(page.locator(".safe-top-bar .title-lens, .safe-top-bar filter")).toHaveCount(0);
  await expect(tabs.first()).toHaveCSS("font-size", "28px");
  await expect(tabs.last()).toHaveCSS("font-size", "22px");
  await expect(tabs.last()).toHaveCSS("height", "44px");
  await tabs.last().evaluate(el => el.addEventListener("transitionrun", e => {
    if (e.propertyName === "font-size") el.dataset.resizing = "yes";
  }));
  await tabs.last().tap();
  await expect(tabs.last()).toHaveAttribute("aria-current", "page");
  await expect(tabs.last()).toHaveAttribute("data-resizing", "yes");
  await expect(tabs.last()).toHaveCSS("font-size", "28px");
  await expect(tabs.first()).toHaveCSS("font-size", "22px");
  await expect(tabs.last()).toBeInViewport({ ratio: 1 });
  expect((await tabs.first().boundingBox()).y).toBe((await tabs.last().boundingBox()).y);
  await page.emulateMedia({ reducedMotion: "reduce" });
  await expect(tabs.first()).toHaveCSS("transition-duration", "0s");
  await tabs.first().tap();
  await expect(tabs.first()).toHaveCSS("font-size", "28px");
  await dock.getByRole("button", { name: "配置" }).tap();
  await expect(tabs.first()).toHaveText("账号配置");
  const row = page.locator(".mobile-titles");
  expect(await row.evaluate(el => el.scrollWidth - el.clientWidth)).toBeGreaterThan(0);
  const touch = await page.context().newCDPSession(page);
  const { y, height } = await row.boundingBox();
  const drag = (type, x) => touch.send("Input.dispatchTouchEvent", {
    type, touchPoints: x ? [{ x, y: y + height / 2 }] : [],
  });
  await drag("touchStart", 240);
  for (const x of [210, 160, 100]) await drag("touchMove", x);
  await drag("touchEnd");
  await expect.poll(() => row.evaluate(el => el.scrollLeft)).toBeGreaterThan(0);
  await expect(tabs.first()).toHaveAttribute("aria-current", "page");
  await tabs.last().tap();
  await expect(tabs.last()).toHaveAttribute("aria-current", "page");
  await expect(tabs.last()).toBeInViewport({ ratio: 1 });
  await tabs.first().tap();
  await expect.poll(() => row.evaluate(el => el.scrollLeft)).toBe(0);
});

test("the backdrop shows progressively more color through the title row", async ({ app, page }) => {
  await app.start();
  // Probe the rendered tint, independent of the theme or content behind it.
  await page.addStyleTag({ content: `
    main::after { content: ""; position: fixed; inset: 0; background: red; }
    .mobile-titles { visibility: hidden; }
  ` });
  const row = await page.locator(".mobile-titles").boundingBox();
  const image = await page.screenshot({ clip: { x: 80, y: row.y, width: 8, height: 80 }, scale: "css" });
  const [above, middle, below, clear] = await page.evaluate(async data => {
    const img = new Image();
    img.src = "data:image/png;base64," + data;
    await img.decode();
    const ctx = new OffscreenCanvas(img.width, img.height).getContext("2d");
    ctx.drawImage(img, 0, 0);
    return [10, 32, 46, 72].map(y => {
      const [r, g] = ctx.getImageData(4, y, 1, 1).data;
      return r - g;
    });
  }, image.toString("base64"));
  expect(middle).toBeGreaterThan(above + 15);
  expect(below).toBeGreaterThan(middle + 15);
  expect(clear).toBeGreaterThan(250);
});

test("a quick tap lifts the lens past the rim without delaying selection", async ({ app, page }) => {
  await app.start();
  const dock = page.locator(".apple-liquid-dock");
  await expect(dock.locator("filter")).toHaveCount(2);
  const base = () => dock.evaluate(el => getComputedStyle(el, "::before").content);
  await expect.poll(base).toBe("none");
  const pill = dock.locator(".apple-liquid-pill");
  const { height } = await dock.boundingBox();
  // Sample the short animation in the page, independent of Playwright's polling interval.
  await pill.evaluate(el => {
    window.peakHeight = 0;
    el.addEventListener("transitionrun", function sample(e) {
      if (e.propertyName !== "scale") return;
      el.removeEventListener("transitionrun", sample);
      function measure() {
        window.peakHeight = Math.max(window.peakHeight, el.getBoundingClientRect().height);
        if (el.hasAttribute("data-pressed")) requestAnimationFrame(measure);
      }
      measure();
    });
  });
  await dock.getByRole("button", { name: "配置" }).tap();
  await expect(dock.locator('[aria-current="page"]')).toHaveText("配置");
  await expect.poll(() => page.evaluate(() => window.peakHeight)).toBeGreaterThan(height + 6);
  await expect(pill).toHaveCSS("scale", "none");
  await page.emulateMedia({ contrast: "more" });
  await expect.poll(base).not.toBe("none");
  await expect(dock.locator(".dock-refraction").first()).toBeHidden();
});

test("refraction follows the actual frame and reduced motion keeps the lens still", async ({ app, page }) => {
  await page.emulateMedia({ reducedMotion: "reduce", colorScheme: "dark" });
  await app.start();
  const dock = page.locator(".apple-liquid-dock");
  const filter = dock.locator(":scope > svg filter");
  const lens = dock.locator(".apple-liquid-pill filter");
  await expect(filter).toHaveAttribute("width", "264");
  await expect(filter).toHaveAttribute("height", "64");
  await expect(lens).toHaveAttribute("width", "84");
  await expect(lens).toHaveAttribute("height", "52");
  for (const layer of [filter, lens]) {
    await expect(layer.locator("feImage")).toHaveAttribute("href", /^data:image\/png/);
  }
  const { x, y } = await dock.boundingBox();
  await page.mouse.move(x + 48, y + 32);
  await page.mouse.down();
  await page.mouse.move(x + 210, y + 32);
  const pill = dock.locator(".apple-liquid-pill");
  // While held the lens follows the pointer, even just short of the last slot's center.
  await expect.poll(async () => {
    const bounds = await pill.boundingBox();
    return bounds.x + bounds.width / 2;
  }).toBeCloseTo(x + 210, 1);
  await expect(pill).toHaveCSS("scale", "none");
  expect(await pill.evaluate(el => new DOMMatrix(getComputedStyle(el).transform).a)).toBe(1);
  await page.mouse.up();
  await expect(pill).toHaveCSS("translate", "200%");
  await dock.evaluate(el => { el.parentElement.style.width = "288px"; });
  await expect(filter).toHaveAttribute("width", "288");
  await expect(lens).toHaveAttribute("width", "92");
  await page.setViewportSize({ width: 640, height: 800 });
  await expect(dock).toHaveCount(0);
});

test("no canvas readback still leaves the blur and navigation usable", async ({ app, page }) => {
  await page.addInitScript(() => {
    HTMLCanvasElement.prototype.toDataURL = () => { throw new Error("readback blocked"); };
  });
  await app.start();
  await app.navigate("配置", "已保存的账号配置");
  const dock = page.locator(".apple-liquid-dock");
  await expect(dock.locator("filter")).toHaveCount(0);
  expect(await dock.evaluate(el => getComputedStyle(el, "::before").backdropFilter)).toContain("blur(");
});

test("the dock rim and pressed lens each displace live pixels independently", async ({ app, page }) => {
  await app.start();
  const dock = page.locator(".apple-liquid-dock");
  await expect(dock.locator("feImage")).toHaveCount(2);
  // A stationary striped backdrop makes this independent of the account fixture.
  await page.addStyleTag({ content: `
    main::after { content:""; position:fixed; inset:0; pointer-events:none;
      background:repeating-linear-gradient(40deg, #04a 0 12px, #fff 12px 26px); }
    .apple-liquid-dock * { transition:none !important; }
    .apple-liquid-pill::before, .apple-liquid-pill::after { transition:none !important; }
  ` });
  const compare = async selector => {
    // Checking CSS.supports alone misses engines that parse url() but ignore it.
    const image = await dock.screenshot();
    const sheet = await page.addStyleTag({ content: selector + " { backdrop-filter: none !important; }" });
    const without = await dock.screenshot();
    await sheet.evaluate(node => node.remove());
    const restored = await dock.screenshot();
    // The compositor can round an 8-bit channel by one level between
    // identical frames. Count actual displaced pixels, not PNG byte changes.
    const frames = [image, without, restored].map(png => png.toString("base64"));
    const { displaced, drift } = await page.evaluate(async frames => {
      const [on, off, again] = await Promise.all(frames.map(async data => {
        const img = new Image();
        img.src = "data:image/png;base64," + data;
        await img.decode();
        const ctx = new OffscreenCanvas(img.width, img.height).getContext("2d");
        ctx.drawImage(img, 0, 0);
        return ctx.getImageData(0, 0, img.width, img.height).data;
      }));
      if (on.length !== off.length || on.length !== again.length) throw new Error("Dock size changed");
      let displaced = 0, drift = 0;
      for (let i = 0; i < on.length; i += 4) {
        let delta = 0;
        for (let c = i; c < i + 3; c++) {
          delta = Math.max(delta, Math.abs(on[c] - off[c]));
          drift = Math.max(drift, Math.abs(on[c] - again[c]));
        }
        if (delta > 8) displaced++;
      }
      return { displaced, drift };
    }, frames);
    expect(displaced).toBeGreaterThan(100);
    expect(drift).toBeLessThanOrEqual(1);
  };
  await compare(".apple-liquid-dock > .dock-refraction");
  const { x, y } = await dock.boundingBox();
  await page.mouse.move(x + 48, y + 32);
  await page.mouse.down();
  await page.mouse.move(x + 92, y + 32);
  const pill = dock.locator(".apple-liquid-pill");
  await expect.poll(async () => {
    const rect = await pill.boundingBox();
    return rect.x + rect.width / 2;
  }).toBeCloseTo(x + 92, 1);
  await expect(pill).toHaveCSS("transform", "matrix(1, 0, 0, 1, 0, 0)");
  await compare(".apple-liquid-pill > .dock-refraction");
  await page.mouse.up();
});
