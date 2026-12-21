import { test, expect } from "@playwright/test";
import downloads from "../../site/src/download-versions.json" with { type: "json" };

const body = ".sl-markdown-content";
const button = (scope, name) => scope.getByRole("button", { name, exact: true });
const question = (page, id) => page.locator('h3[id="' + id + '"] .ipgw-question');
const noOverflow = async page => expect(await page.evaluate(() =>
  document.documentElement.scrollWidth <= document.documentElement.clientWidth
)).toBe(true);

test.beforeEach(async ({ page, baseURL }) => {
  await page.route("**/*", route => {
    const url = new URL(route.request().url());
    if (url.origin === baseURL && !url.pathname.startsWith("/api/")) return route.continue();
    return route.abort();
  });
});

async function find(page) {
  const trigger = page.locator("[data-find]:visible").first();
  await trigger.click();
  const bar = page.getByRole("search", { name: "查找本文" });
  const input = bar.getByRole("textbox");
  await expect(input).toBeFocused();
  return { trigger, bar, input, count: bar.locator("output") };
}

test("article find counts only reading text, spans code tokens, and keeps copying intact", async ({ page }) => {
  await page.addInitScript(() => {
    Object.defineProperty(navigator, "clipboard", {
      value: { writeText: async value => { window.copiedExample = value; } },
    });
  });
  await page.goto("/getting-started/cli/");
  const original = await page.locator(body).textContent();
  const { trigger, bar, input, count } = await find(page);
  await input.fill("命令行客户端");
  await expect(page.locator("main h1 mark[data-current]")).toHaveText("命令行客户端");
  await input.fill("7 条常用命令");
  await expect(count).toHaveText("1 / 1");
  await input.fill("跳转到「");
  await expect(count).toHaveText("无结果");
  await expect(button(bar, "下一处")).toBeDisabled();
  await input.fill("-Version " + downloads.cli);
  // Case-insensitive substring search also matches the Bash flag --version.
  await expect(count).toHaveText("1 / 2");
  const code = page.locator(".expressive-code").first();
  expect((await code.locator("mark[data-current]").allTextContents()).join("")).toEqual("-Version " + downloads.cli);
  await button(code, "复制代码").click();
  expect(await page.evaluate(() => window.copiedExample)).toEqual(await code.locator(".copy button").getAttribute("data-code"));
  await input.fill("IPGW-meta login");
  await expect(count).toHaveText("1 / 3");
  await input.press("Shift+Enter");
  await expect(count).toHaveText("3 / 3");
  await expect(page.locator("td mark[data-current]")).toHaveText("ipgw-meta login");
  await input.press("Enter");
  await expect(count).toHaveText("1 / 3");
  await button(bar, "下一处").click();
  await expect(count).toHaveText("2 / 3");
  await button(bar, "上一处").click();
  await expect(count).toHaveText("1 / 3");
  await page.keyboard.press("Escape");
  await expect(trigger).toBeFocused();
  await expect(bar).toBeHidden();
  await expect(page.locator(".ipgw-hit")).toHaveCount(0);
  await expect(page.locator(body)).toHaveText(original);
});

test("FAQ retains deep links, independent answers, same-anchor navigation and mobile code wrapping", async ({ page }) => {
  await page.setViewportSize({ width: 360, height: 800 });
  const offline = "无法访问-github-时如何离线安装";
  const shared = "宿舍路由器或多设备环境下如何避免误踢或断网";
  await page.goto("/faq/#" + encodeURIComponent(offline));
  await expect(page.locator(body + " h2")).toHaveCount(5);
  await expect(page.locator(".ipgw-question")).toHaveCount(16);
  const install = question(page, offline);
  await expect(install).toHaveAttribute("aria-expanded", "true");
  await expect(install).toBeInViewport();
  await install.click();
  await expect(install).toHaveAttribute("aria-expanded", "false");
  await button(page, "本页章节").click();
  await page.locator('#chapters a[href="#' + offline + '"]').click();
  await expect(install).toHaveAttribute("aria-expanded", "true");
  await page.evaluate(id => { location.hash = id; }, shared);
  await expect(question(page, shared)).toHaveAttribute("aria-expanded", "true");
  await expect(install).toHaveAttribute("aria-expanded", "true");
  await install.click();
  const { input, count } = await find(page);
  await input.fill("-Version " + downloads.cli);
  await expect(count).toHaveText("1 / 2");
  await expect(install).toHaveAttribute("aria-expanded", "true");
  const active = page.locator("pre mark[data-current]").first();
  await expect(active).toBeInViewport();
  expect(await active.evaluate(el => el.closest("pre").scrollLeft)).toBe(0);
  expect(await active.evaluate(el => {
    const copy = el.closest("figure").querySelector(".copy button");
    return copy.getBoundingClientRect().bottom <= el.getBoundingClientRect().top;
  })).toBe(true);
  await noOverflow(page);
});

test("the mobile upgrade FAQ links to the CLI path checks", async ({ page }) => {
  await page.setViewportSize({ width: 360, height: 800 });
  await page.goto("/faq/");
  const upgrade = question(page, "升级后为什么-ipgw--v-仍显示旧版本");
  await upgrade.click();
  await expect(upgrade).toHaveAttribute("aria-expanded", "true");
  await noOverflow(page);
  await page.locator(body).getByRole("link", { name: "升级后仍显示旧版本", exact: true }).click();
  await expect(page).toHaveURL("/getting-started/cli/#" + encodeURIComponent("升级后仍显示旧版本"));
  await expect(page.locator("h3#升级后仍显示旧版本")).toBeInViewport();
  await expect(page.locator(body).getByText("Get-Command ipgw -All", { exact: true })).toBeVisible();
  await expect(page.locator(body).getByText("command -v ipgw", { exact: true })).toBeVisible();
  await noOverflow(page);
});

test("section handoff opens the right answer and flashes only its first match", async ({ page }) => {
  await page.clock.install();
  await page.goto("/faq/");
  const id = "cli-与桌面端webui-怎么分别更新";
  const toggle = question(page, id);
  await expect(toggle).toHaveAttribute("aria-expanded", "false");
  await page.evaluate(hash => window.dispatchEvent(new CustomEvent("ipgw:locate", {
    detail: { hash, query: "ipgw-meta update" },
  })), "#" + encodeURIComponent(id));
  await expect(toggle).toHaveAttribute("aria-expanded", "true");
  await expect(page.locator(".ipgw-find")).toBeHidden();
  await expect(page.locator("mark.ipgw-hit")).toHaveCount(1);
  await expect(page.locator("td mark.ipgw-hit")).toBeInViewport();
  await page.clock.fastForward(2100);
  await expect(page.locator("mark.ipgw-hit")).toHaveCount(0);
  await expect(toggle).toHaveAttribute("aria-expanded", "true");
});

test("guide cautions are searchable and screenshots return to their source", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/guides/network-and-reconnect/");
  const { input, count } = await find(page);
  await input.fill("自动注销并切换");
  await expect(count).toHaveText("1 / 1");
  await expect(page.locator("aside mark[data-current]")).toBeInViewport();
  await input.press("Escape");
  const shot = page.getByRole("button", { name: /放大截图，自动重连页/ });
  await shot.evaluate(element => element.scrollIntoView({ block: "center", behavior: "instant" }));
  const position = await page.evaluate(() => [location.href, window.scrollY]);
  await shot.click();
  const viewer = page.getByRole("dialog", { name: /自动重连页/ });
  await expect(viewer.locator("img")).toHaveAttribute("src", /\/screenshots\/reconnect.png$/);
  await button(viewer, "查看原图").click();
  await expect(button(viewer, "适应窗口")).toBeVisible();
  expect(await viewer.locator("img").evaluate(el => el.clientWidth === el.naturalWidth)).toBe(true);
  await page.keyboard.press("Escape");
  await expect(viewer).toBeHidden();
  await expect(shot).toBeFocused();
  expect(await page.evaluate(() => [location.href, window.scrollY])).toEqual(position);
  await noOverflow(page);
});

for (const [path, names] of [
  ["/getting-started/desktop-gui/", ["overview", "tray", "settings"]],
  ["/guides/network-and-reconnect/", ["network", "reconnect", "logs"]],
  ["/guides/devices-and-billing/", ["heatmap", "bills", "history-settings"]],
]) {
  test("screenshots and zoom follow the site theme on " + path, async ({ page }) => {
    if (names.includes("tray")) await page.setViewportSize({ width: 360, height: 800 });
    await page.emulateMedia({ colorScheme: "dark" });
    await page.goto(path);
    const shots = page.locator(".ipgw-screenshot");
    const viewer = page.locator(".ipgw-viewer");
    await expect(shots).toHaveCount(names.length);

    async function check(image, name, dark) {
      const src = "/screenshots/" + name + (dark ? "-dark.png" : ".png");
      await expect(image).toHaveAttribute("src", src);
      const dimensions = name === "tray" ? [664, 720] : [2656, 1456];
      expect(await image.evaluate(async img => {
        await img.decode();
        return [new URL(img.currentSrc).pathname, img.naturalWidth, img.naturalHeight];
      })).toEqual([src, ...dimensions]);
    }
    const layout = () => shots.evaluateAll(nodes => nodes.map(el => [el.offsetTop, el.offsetWidth, el.offsetHeight]));
    for (const [index, name] of names.entries()) {
      const shot = shots.nth(index);
      await check(shot.locator("img"), name, true);
      await shot.click();
      await check(viewer.locator("img"), name, true);
      if (name === "tray") {
        await button(viewer, "查看原图").click();
        await page.emulateMedia({ colorScheme: "light" });
        await check(viewer.locator("img"), name, false);
        await check(shot.locator("img"), name, false);
        await expect(button(viewer, "适应窗口")).toBeFocused();
        await expect(viewer.locator("img")).toHaveCSS("width", "664px");
        await page.emulateMedia({ colorScheme: "dark" });
        await check(viewer.locator("img"), name, true);
      }
      await page.keyboard.press("Escape");
      await expect(shot).toBeFocused();
    }
    const before = await layout();
    // Explicit site selection takes precedence over the still-dark OS.
    await button(page, "切换明暗主题").click();
    for (const [index, name] of names.entries()) {
      const shot = shots.nth(index);
      await check(shot.locator("img"), name, false);
      await shot.click();
      await check(viewer.locator("img"), name, false);
      await button(viewer, "关闭截图").click();
    }
    expect(await layout()).toEqual(before);
    await noOverflow(page);
  });
}

test("three changelog timelines preserve their section links and release history", async ({ page }) => {
  await page.goto("/changelog/");
  const content = page.locator(body);
  await expect(page.locator("#library [aria-current]")).toHaveText("更新概览");
  await expect(content.locator(".updates a")).toHaveCount(3);
  await content.locator(".updates a").first().click();
  await expect(page).toHaveURL("/changelog/ui/#" + downloads.ui.replaceAll(".", ""));
  await expect(content.locator("h3").first()).toHaveText(downloads.ui);
  await expect(content.locator('a[href$="/releases/tag/' + downloads.ui + '"]')).toHaveCount(1);
  await expect(content.locator("#ui-v022-beta")).toHaveText("ui-v0.2.2-beta");
  await expect(content.locator('a[href$="/releases/tag/ui-v0.2.2-beta"]')).toHaveCount(1);
  await expect(content.locator('a[href$="/releases/tag/ui-v0.2.1-beta"]')).toHaveCount(1);
  await expect(content.locator("#ui-v021-beta")).toHaveText("ui-v0.2.1-beta");
  await expect(content.locator("#ui-v020-beta")).toHaveText("ui-v0.2.0-beta");
  await page.goto("/changelog/");
  await content.locator(".updates a").nth(1).click();
  await expect(page).toHaveURL("/changelog/cli/#" + downloads.cli.replaceAll(".", ""));
  await expect(content.locator("h3").first()).toHaveText(downloads.cli);
  await expect(content.locator('a[href$="/releases/tag/' + downloads.cli + '"]')).toHaveCount(1);
  await page.goto("/changelog/#v195");
  await expect(page).toHaveURL(/changelog\/cli\/#v195/);
  await expect(content.locator("#v195")).toHaveText("v1.9.5");
  await expect(content.locator("#v195")).toBeInViewport();
  await expect(content.locator("#v100")).toBeVisible();
  await page.locator("#library").getByText("官方网站").click();
  await expect(content.locator("h3").first()).toHaveText(/^\d{2}w\d{2}[a-z]+$/);
  await expect(content.locator("#早期更新")).toBeVisible();
  await page.goto("/changelog/#ui-v022-beta");
  await expect(page).toHaveURL(/changelog\/ui\/#ui-v022-beta/);
  await noOverflow(page);
});

test("wrapped commands keep one heading row and expose copy failures", async ({page}) => {
  await page.setViewportSize({width:320,height:700});
  await page.addInitScript(() => Object.defineProperty(navigator, "clipboard", {value:{
    writeText: async () => {throw new Error("denied");}
  }}));
  for (const [url, panel, heading] of [
    ["/#install", ".command", ".command-copy"], ["/getting-started/cli/", ".expressive-code", "figcaption"]
  ]) {
    await page.goto(url);
    const block = page.locator(panel).first();
    await expect(block.locator(heading)).toHaveCSS("height","44px");
    await block.locator("button").first().click();
    await expect(block).toContainText("请手动复制");
    if (panel === ".command") await expect(block.locator("code")).toBeVisible();
    await noOverflow(page);
  }
});

test("desktop scrollbars follow the theme and the library keeps its width on hover and focus", async ({page}) => {
  await page.setViewportSize({width:1440,height:800});
  await page.mouse.move(700,350);
  await page.goto("/getting-started/cli/");
  const nav = page.locator("#library");
  const thumb = target => target.evaluate(el => getComputedStyle(el, "::-webkit-scrollbar-thumb").backgroundColor);
  const root = page.locator("html");
  const clear = "rgba(0, 0, 0, 0)";
  await page.emulateMedia({colorScheme:"dark"});
  const dark = await thumb(root);
  expect(dark).not.toBe(clear);
  expect(await thumb(nav)).toBe(clear);
  const width = await nav.evaluate(el => el.clientWidth);
  await nav.hover();
  await expect.poll(() => thumb(nav)).not.toBe(clear);
  expect(await nav.evaluate(el => el.clientWidth)).toBe(width);
  await page.mouse.move(700,350);
  await expect.poll(() => thumb(nav)).toBe(clear);
  await nav.locator("a").first().focus();
  await expect.poll(() => thumb(nav)).not.toBe(clear);
  await page.emulateMedia({colorScheme:"light"});
  await expect.poll(() => thumb(root)).not.toBe(dark);
  expect(await thumb(nav)).not.toBe(clear);
});

test("FAQ categories follow the current set of questions", async ({page}) => {
  await page.setViewportSize({width:1440,height:850});
  await page.goto("/faq/");
  const categories = page.locator("#library [data-category]");
  await expect(categories).toHaveCount(5);
  await categories.nth(1).click();
  await expect(categories.nth(1)).toHaveAttribute("aria-current","location");
  const links=page.locator("#chapters a:visible");
  await expect(links.first()).toHaveAttribute("data-group","网络与登录");
  await expect(page.locator("#library")).toContainText("返回文档");
});

test("manual pages reveal the active sidebar link and wrap example code", async ({ page }) => {
  await page.setViewportSize({width:1366,height:700});
  await page.goto("/developer/http/");
  const current = page.locator("#library [aria-current=page]");
  await expect(current).toHaveText("WebUI HTTP API");
  await expect(current).toBeInViewport();
  await expect(page.locator("h1")).toBeInViewport();
  await page.setViewportSize({width:320,height:740});
  for (const [path,language,label] of [
    ["/developer/json/","json","JSON"], ["/developer/sdk/","go","Go"], ["/cli/start/","text","文本"]
  ]) {
    await page.goto(path);
    const block = page.locator('figure:has(pre[data-language="'+language+'"])').first();
    await expect(block.locator(".title")).toHaveText(label);
    await expect(block.locator("figcaption")).toHaveCSS("height","44px");
    await expect(block.getByRole("button",{name:"复制代码"})).toBeVisible();
    expect(await block.locator("pre").evaluate(el => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(1);
    await noOverflow(page);
  }
});
