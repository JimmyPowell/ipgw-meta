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
      const log = product === "命令行 CLI" ? "cli" : "ui";
      const version = (await install.locator(".install-version").innerText()).split("·").pop().trim();
      const tag = product === "Docker" ? "ui-v" + version : version;
      await expect(install.locator('.manual a[href^="/changelog/"]')).toHaveAttribute("href",
        "/changelog/" + log + "/#" + tag.replaceAll(".", ""));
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
      await expect(install.locator(".command code")).toBeHidden();
      first ??= layout.positions;
      layout.positions.forEach((y, i) => expect(Math.abs(y - first[i]), product).toBeLessThanOrEqual(1));
    }
  });
}

test("a short viewport can scroll through the entire installation command and links", async ({ page, baseURL }) => {
  const install = await openInstaller(page, baseURL, 320, 568);
  await install.getByRole("button", { name: "命令行 CLI" }).click();
  await install.getByRole("button", { name: "Linux ARM64" }).click();
  await install.getByRole("button", {name:"查看命令"}).click();
  await expect(install.locator(".command code")).toBeVisible();
  expect((await install.boundingBox()).height).toBeGreaterThan(page.viewportSize().height);
  const links = install.locator(".manual");
  await links.scrollIntoViewIfNeeded();
  await expect(links).toBeInViewport({ ratio: 1 });
  expect(await install.evaluate(section => section.scrollWidth - section.clientWidth)).toBeLessThanOrEqual(1);
});

test("installer waits for platform detection before accepting a command", async ({ page, baseURL }) => {
  let release;
  const waiting = new Promise(resolve => { release = resolve; });
  await page.route("**/*", async route => {
    const request = route.request();
    if (new URL(request.url()).origin !== baseURL) return route.abort();
    if (request.resourceType() === "script") await waiting;
    return route.continue();
  });
  await page.addInitScript(() => {
    Object.defineProperty(navigator, "userAgent", { value: "X11 Linux x86_64" });
    Object.defineProperty(navigator, "clipboard", { value: {
      writeText: async () => { throw new Error("denied"); },
    } });
  });
  const install = page.locator("#install");
  const copy = install.locator(".command-copy");
  try {
    await page.goto("/#install", { waitUntil: "commit" });
    await expect(copy).toBeDisabled();
    await expect(install.locator(".products button:enabled, .platforms button:enabled")).toHaveCount(0);
  } finally { release(); }
  await copy.click();
  await expect(install.locator('.platforms [aria-pressed="true"]')).toHaveText("Linux x64");
  await expect(copy).toHaveText("请手动复制");
  await expect(install.locator(".command code")).toBeVisible();
  await expect(install.locator(".command code")).toContainText("install-ui.sh");
});

test("installation actions copy the full command, reveal it on request and reset on a platform change", async ({page,baseURL}) => {
  await page.addInitScript(()=>Object.defineProperty(navigator,"clipboard",{value:{
    writeText:async value=>{ window.copied=value; }
  }}));
  const install = await openInstaller(page,baseURL,390,844);
  await install.getByRole("button",{name:"Windows x64"}).click();
  const code = install.locator(".command code");
  await expect(code).toBeHidden();
  await install.getByRole("button",{name:"复制 PowerShell 安装命令"}).click();
  await expect(install.locator(".command-copy")).toHaveText("已复制");
  await expect(code).toBeHidden();
  await install.getByRole("button",{name:"查看命令"}).click();
  await expect(code).toBeVisible();
  expect(await page.evaluate(()=>window.copied)).toBe(await code.textContent());
  const [left,top] = await code.evaluate(el=>{
    const box = el.getBoundingClientRect(), text = el.firstElementChild.getBoundingClientRect();
    return [text.left-box.left,text.top-box.top];
  });
  expect(left).toBeGreaterThanOrEqual(10);
  expect(left).toBeLessThanOrEqual(18);
  expect(top).toBeGreaterThanOrEqual(8);
  expect(top).toBeLessThanOrEqual(17);
  await expect(code).toHaveCSS("text-align","left");
  await install.getByRole("button",{name:"Linux x64"}).click();
  await expect(code).toBeHidden();
  await expect(install.locator(".command-copy")).toHaveText("复制 Bash 安装命令");
  await install.getByRole("button",{name:"Docker",exact:true}).click();
  await expect(install.locator(".docker-hint")).toBeVisible();
  await expect(install.locator(".command-copy")).toHaveText("复制拉取命令");
  await install.getByRole("button",{name:"查看命令"}).click();
  await expect(code).toContainText("docker pull");
  await install.getByRole("button",{name:"收起命令"}).click();
  await expect(code).toBeHidden();
});

test("product and platform changes animate and command height transitions both ways", async ({page,baseURL}) => {
  const install = await openInstaller(page,baseURL,390,844);
  await page.emulateMedia({ reducedMotion:"no-preference" });
  const reveal = install.locator(".command-reveal");
  const toggle = install.locator(".command-actions [aria-expanded]");
  await expect(reveal).toHaveCSS("height","0px");
  await install.getByRole("button",{name:"命令行 CLI"}).click();
  await expect(install.locator(".product-indicator")).toHaveCSS("transition-property","transform");
  await expect(install.locator(".downloads")).toHaveCSS("animation-name","install-switch");
  await install.getByRole("button",{name:"Linux ARM64"}).click();
  await expect(install.locator(".install-info")).toHaveCSS("animation-name","install-switch");
  const heights = await reveal.evaluate(async el => {
    const button = el.parentElement.querySelector("[aria-expanded]");
    const state = [];
    for (const opening of [true,false]) {
      el.getBoundingClientRect();
      button.click();
      await new Promise(requestAnimationFrame); // React commits the expanded state after the click.
      // Sample actual layout midway through the transition without depending on frame rate.
      const anim = el.getAnimations().find(a=>a.transitionProperty === "grid-template-rows");
      if (!anim) throw Error("missing height transition, opening="+opening);
      anim.pause();
      anim.currentTime = anim.effect.getTiming().duration / 2;
      state.push(el.getBoundingClientRect().height);
      anim.finish();
      await anim.finished;
      await new Promise(requestAnimationFrame);
      state.push(el.getBoundingClientRect().height);
    }
    return state;
  });
  const [opening,full,closing,closed] = heights;
  expect(opening).toBeGreaterThan(0);
  expect(opening).toBeLessThan(full);
  expect(closing).toBeGreaterThan(0);
  expect(closing).toBeLessThan(full);
  expect(closed).toBe(0);
  await page.locator("#menu").click();
  await page.getByRole("button",{name:"关闭动画",exact:true}).click();
  await page.keyboard.press("Escape");
  await expect(page.locator("html")).toHaveAttribute("data-motion-off","");
  await expect(reveal).toHaveCSS("transition-duration","0s");
  await expect(install.locator(".downloads")).toHaveCSS("animation-name","none");
  await toggle.click();
  await expect(install.locator("code")).toBeVisible();
});
