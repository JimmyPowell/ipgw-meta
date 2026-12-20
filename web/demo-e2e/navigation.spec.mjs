import { expect, test } from "@playwright/test";

const palette = page => page.locator("dialog.ipgw-palette");
const search = page => palette(page).getByRole("combobox");
const first = page => palette(page).getByRole("option").first();
const trigger = page => page.locator("[data-open-modal]");

test.beforeEach(async ({ page, baseURL }) => {
  await page.route("**/*", route => {
    const url = new URL(route.request().url());
    if (url.origin === baseURL && !url.pathname.startsWith("/api/")) return route.continue();
    return route.abort();
  });
});

test("the home tab and share title lead with the brand while guides lead with their topic", async ({ page }) => {
  const homeTitle = "IPGW-Meta | 东北大学校园网非官方开源客户端";
  await page.goto("/");
  await expect(page.locator("head title")).toHaveCount(1);
  await expect(page).toHaveTitle(homeTitle);
  await expect(page.locator('meta[property="og:title"]')).toHaveAttribute("content", homeTitle);

  await page.goto("/getting-started/desktop-gui/");
  await expect(page).toHaveTitle("桌面 GUI | IPGW-Meta");
});

async function beforePaletteLoads(page, path, action) {
  let resume;
  const delayed = new Promise(resolve => { resume = resolve; });
  await page.route(/\/Palette\.[^/]+\.js$/, async route => { await delayed; await route.continue(); });
  try {
    await page.goto(path, { waitUntil: "domcontentloaded" });
    // Local preview doesn't run Rocket Loader. Check the shipped opt-out as well as the click.
    await expect(page.locator('.nav-tools script[data-cfasync="false"]')).toHaveCount(1);
    await action();
  } finally { resume(); }
}

for (const path of ["/", "/getting-started/cli/"]) {
  test("a search click before hydration opens the palette once the module loads on " + path, async ({ page }) => {
    await beforePaletteLoads(page, path, async () => {
      await trigger(page).locator("svg").click();
      await expect(trigger(page)).toHaveAttribute("aria-busy", "true");
      await expect(palette(page)).toBeHidden();
    });
    await expect(search(page)).toBeFocused();
    await expect(trigger(page)).not.toHaveAttribute("aria-busy");
    await page.keyboard.press("Escape");
    await expect(palette(page)).toBeHidden();
    await trigger(page).click();
    await expect(search(page)).toBeFocused();
    await expect(trigger(page)).not.toHaveAttribute("aria-busy");
  });
}

test("cancelling a pending search prevents a late dialog", async ({ page }) => {
  await beforePaletteLoads(page, "/", async () => {
    await trigger(page).evaluate(button => {
      button.addEventListener("ipgw:palette-ready", () => { window.searchReady = true; }, { once: true });
    });
    for (const key of ["Escape", "Tab", null]) {
      await trigger(page).click();
      await expect(trigger(page)).toHaveAttribute("aria-busy", "true");
      if (key) await page.keyboard.press(key);
      else await page.locator(".intro h1").click();
      await expect(trigger(page)).not.toHaveAttribute("aria-busy");
    }
  });
  await page.waitForFunction(() => window.searchReady);
  await expect(palette(page)).toBeHidden();
  await page.keyboard.press("Control+k");
  await expect(search(page)).toBeFocused();
});

test("intent, cross-page highlight, FAQ expansion and a direct demo share a palette", async ({ page }) => {
  const errors = [];
  page.on("pageerror", e => errors.push(e.message));
  await page.goto("/getting-started/cli/");
  await trigger(page).click();
  const input = search(page);
  await expect(input).toBeFocused();
  await expect(palette(page)).toContainText("与本文相关");
  await input.fill("Docker");
  await expect(first(page)).toContainText("用 Docker Compose 部署");
  await input.fill("下载桌面版");
  await expect(first(page)).toContainText("桌面客户端下载");
  await input.fill("热力图");
  await expect(first(page)).toContainText("看懂全年流量与结算趋势");
  await input.press("Enter");
  await expect(page).toHaveURL(/devices-and-billing\/#/);
  await expect(page.locator("mark.ipgw-hit").first()).toBeInViewport();
  await expect(page.locator(".ipgw-find")).toBeHidden();
  await page.keyboard.press("Control+k");
  await input.fill("离线安装");
  await expect(first(page)).toContainText("无法访问 GitHub");
  await input.press("Enter");
  await expect(page).toHaveURL(/faq\/#/);
  await expect(page.locator(".ipgw-question[aria-expanded=true]")).toContainText("离线安装");
  await expect(page.locator("mark.ipgw-hit").first()).toBeInViewport();
  await trigger(page).click();
  await input.fill("打开热力图");
  await expect(first(page)).toContainText("体验流量热力图");
  await input.press("Enter");
  const modal = page.locator(".ipgw-doc-demo");
  await expect(modal.frameLocator(".desktop-window iframe").locator(".calendar-cells")).toBeVisible();
  await modal.getByRole("button",{ name:"关闭全屏体验" }).click();
  await expect(trigger(page)).toBeFocused();
  expect(errors).toEqual([]);
});

for (const term of ["TUN", "Fake-IP", "Clash", "Mihomo"]) {
  test("searching for " + term + " opens and highlights the proxy troubleshooting answer", async ({ page }) => {
    await page.goto("/");
    await trigger(page).click();
    await search(page).fill(term);
    const question = "开启 Clash 或 Mihomo 代理后登录超时怎么办？";
    await expect(first(page).locator("b")).toHaveText(question);
    await expect(first(page)).toHaveAttribute("href", /^\/faq\/#.*clash-.*mihomo-/);
    await search(page).press("Enter");
    await expect(page).toHaveURL(/\/faq\/#.*clash-.*mihomo-/);
    await expect(page.locator(".ipgw-question[aria-expanded=true]")).toHaveText(question);
    const hit = page.locator("mark.ipgw-hit[data-current]");
    await expect(hit).toHaveText(term);
    await expect(hit).toBeInViewport();
  });
}

test("nested commands preserve selection, match installer assets and stay offline", async ({ page }) => {
  await page.addInitScript(() => Object.defineProperty(navigator, "clipboard", { value: {
    writeText: async text => { window.example = text; },
  }}));
  await page.goto("/#install");
  const install = page.locator("#install");
  await install.getByText("独立 WebUI", {exact:true}).click();
  await install.getByRole("button", { name:"Linux ARM64" }).click();
  const code = await install.locator("code").textContent();
  const href = await install.locator(".downloads a").getAttribute("href");
  await trigger(page).click();
  const input = search(page);
  await input.fill("> 安装");
  await input.press("Enter");
  await input.press("ArrowDown");
  await input.press("Enter");
  // Apple Silicon also matches "arm" via its package name.
  await input.fill("linux arm");
  await expect(first(page)).toContainText("Linux ARM64");
  await input.press("Enter");
  await expect(palette(page).locator("code")).toHaveText(code);
  await expect(palette(page).locator("a").first()).toHaveAttribute("href",href);
  await input.press("Enter");
  await expect(palette(page)).toContainText("已复制");
  expect(await page.evaluate(() => window.example)).toBe(code);
  await input.press("Escape");
  await expect(input).toHaveValue("linux arm");
  await input.press("Escape");
  await expect(palette(page).locator("[aria-selected=true]")).toContainText("独立 WebUI");
  await input.press("Escape");
  await expect(input).toHaveValue("安装");
  await input.press("Escape");
  await expect(input).toHaveValue("");
  await input.press("Escape");
  await expect(trigger(page)).toBeFocused();
});

for (const path of ["/#install", "/getting-started/cli/"]) {
  test("mobile navigation stacks the changelog and FAQ without horizontal scrolling on " + path, async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.goto(path);
    const links = page.locator("#home-links");
    const history = links.getByRole("link", { name: "更新日志" });
    const faq = links.getByRole("link", { name: "常见问题" });
    await page.locator("#menu").click();
    await expect(links).toBeVisible();
    for (const width of [390, 320, 400, 427, 960]) {
      await page.setViewportSize({ width, height: 844 });
      expect(await links.evaluate(el => el.scrollWidth - el.clientWidth), String(width)).toBe(0);
      const a = await history.boundingBox();
      const b = await faq.boundingBox();
      expect(b.x).toBeCloseTo(a.x);
      expect(b.y).toBeGreaterThanOrEqual(a.y + a.height - 1);
      await expect(faq).toBeInViewport({ ratio: 1 });
    }
    await page.setViewportSize({ width: 961, height: 844 });
    await expect(page.locator("#menu")).toBeHidden();
    await expect(links).toBeVisible();
    expect((await faq.boundingBox()).y).toBeCloseTo((await history.boundingBox()).y);

    await page.setViewportSize({ width: 390, height: 844 });
    for (const [link, destination] of [[history, "/changelog/"], [faq, "/faq/"]]) {
      await page.locator("#menu").click();
      await link.click();
      await expect(page).toHaveURL(destination);
    }
  });
}

test("responsive navigation keeps reading width, anchors and menus usable", async ({ page }) => {
  await page.goto("/guides/network-and-reconnect/");
  let previous = 0;
  for (const width of [320,390,768,960,961,1023,1024,1025,1152,1160,1280,1360,1440,2560]) {
    await page.setViewportSize({ width, height:820 });
    const layout = await page.evaluate(() => {
      const nav = document.querySelector(".home-nav");
      return [document.querySelector(".reading-body").clientWidth, nav.scrollWidth - nav.clientWidth,
        document.documentElement.scrollWidth - innerWidth, document.querySelectorAll("[data-find]").length];
    });
    expect(layout[0],String(width)).toBeGreaterThanOrEqual(previous);
    expect(layout.slice(1), "navigation at " + width).toEqual([0,0,2]);
    previous = layout[0];
    await expect(page.locator("[data-find]:visible")).toHaveCount(1);
  }
  await page.setViewportSize({ width:390, height:760 });
  const library = page.locator("[aria-controls=library]");
  await library.click();
  await expect(page.locator("#library")).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(library).toBeFocused();
  await page.locator("[aria-controls=chapters]").click();
  await page.locator("#chapters a").getByText("在终端里保活").click();
  await expect(page.locator("#chapters")).toBeHidden();
  const h = await page.getByRole("heading",{name:"在终端里保活"}).boundingBox();
  const bar = await page.locator(".reading-bar").boundingBox();
  expect(h.y).toBeGreaterThanOrEqual(bar.y + bar.height - 1);
  await trigger(page).click();
  await palette(page).getByRole("button",{name:"下载与安装"}).click();
  await palette(page).getByText("独立 WebUI").click();
  await palette(page).getByText("Linux ARM64").click();
  await expect(palette(page).locator("code")).toBeInViewport();
  await palette(page).getByRole("button",{name:"返回上一级"}).click();
  await palette(page).getByRole("button",{name:"关闭搜索"}).click();
  await expect(palette(page)).toBeHidden();
});

for (const motion of ["no-preference","reduce"]) test("transitions respect " + motion, async ({ page }) => {
  await page.emulateMedia({ reducedMotion:motion, colorScheme:"dark" });
  await page.goto("/guides/auth-methods/");
  await trigger(page).click();
  const animation = () => palette(page).locator(".palette-scroll").evaluate(e => getComputedStyle(e).animationName);
  expect(await animation()).toBe(motion === "reduce" ? "none" : "step-in");
  await search(page).fill("> 深色");
  await search(page).press("Enter");
  await expect(page.locator("html")).toHaveAttribute("data-theme","dark");
  await trigger(page).click();
  await search(page).fill("> 浅色");
  await search(page).press("Enter");
  await expect(page.locator("html")).toHaveAttribute("data-theme","light");
  await trigger(page).click();
  await search(page).fill("> 跟随系统");
  await search(page).press("Enter");
  await expect(page.locator("html")).toHaveAttribute("data-theme","dark");
});
