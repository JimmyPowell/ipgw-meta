import { test, expect } from "./fixture.mjs";

const settings = "前往设置 →";

for (const mode of ["upgrade", "dev"]) {
  test(mode + " opens history settings directly from the first screen", async ({ app, page }) => {
    const dev = mode === "dev";
    const acknowledgements = [];
    if (!dev) await page.setViewportSize({ width: 320, height: 710 });
    await page.emulateMedia({
      colorScheme: dev ? "dark" : "light",
      reducedMotion: dev ? "reduce" : "no-preference",
    });
    await app.start({
      mode,
      desktop: dev,
      // The startup preview shows the optional history card even when storage is configured.
      accounts: dev ? ["demo"] : [],
      response: (op, request) => {
        if (op === "update/changelog/seen") acknowledgements.push(request.postDataJSON());
      },
    });

    const dialog = page.getByRole("dialog");
    const card = dialog.getByRole("region", { name: "账单与历史" });
    await expect(card).toBeInViewport({ ratio: 0.99 });
    const link = card.getByRole("button", { name: settings });
    await expect(link).toBeEnabled();
    const firstNote = dialog.getByRole("listitem").first();
    await expect(firstNote).toBeVisible();
    expect((await card.boundingBox()).y).toBeLessThan((await firstNote.boundingBox()).y);
    await expect(card).not.toContainText("新功能");
    await expect(dialog).toContainText("IPGW-Meta 官网");
    await expect(dialog.getByRole("link", { name: /详情/ })).toHaveCount(dev ? 0 : 1);
    expect(await dialog.evaluate((el) => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(1);
    expect(acknowledgements).toEqual([]);

    await link.click();
    const target = page.locator("#history-settings");
    await expect(target).toHaveAttribute("data-highlight", "");
    await expect(target).toBeInViewport();
    await expect(target).toBeFocused();
    await expect(dialog).toHaveCount(0);
    if (dev) await expect(target).toHaveCSS("transition-duration", "0s");
    const height = (await target.boundingBox()).height;
    await expect(target).not.toHaveAttribute("data-highlight", "");
    expect((await target.boundingBox()).height).toBe(height);
    expect(acknowledgements).toEqual(dev ? [] : [{ action: "seen", claim: "local" }]);
  });
}

test("an upgrade does not promote history when already enabled", async ({ app, page }) => {
  await app.start({ mode: "upgrade", accounts: ["demo"] });
  const dialog = page.getByRole("dialog");
  await expect(dialog).toContainText("ipgw-meta.unbalancedcat.cn");
  await expect(dialog.getByRole("button", { name: settings })).toHaveCount(0);
});

test("only requested history is fetched, folded and deduplicated without replacing local notes", async ({ app, page }) => {
  let requests = 0;
  const older = { tag_name: "ui-v0.2.1-beta", body: "### 更新内容\n\n- **旧版说明** 修复小窗口下的日期选择器显示问题" };
  await app.start({
    mode: "upgrade",
    response(op, request, data) {
      if (op !== "update/changelog" || new URL(request.url()).searchParams.has("only_check")) return;
      requests++;
      if (requests === 1) return { ...data, error: "网络不可用" };
      return {
        ...data,
        releases: [
          { tag_name: data.current_version, body: "当前在线正文" },
          { tag_name: data.current_version.replace(/^ui-v/, ""), body: "重复版本" },
          older,
          older,
        ],
      };
    },
  });
  const dialog = page.getByRole("dialog");
  await expect(dialog).toContainText("ipgw-meta.unbalancedcat.cn");
  await expect(dialog).toContainText("ui-v0.2.2-beta");
  await expect(dialog).not.toContainText("日期选择器");
  expect(requests).toBe(0);
  await dialog.getByRole("button", { name: "查看历史版本" }).click();
  await expect(dialog).toContainText("网络不可用");
  await expect(dialog).toContainText("ipgw-meta.unbalancedcat.cn");
  await dialog.getByRole("button", { name: "重试" }).click();
  const row = dialog.getByRole("button", { name: older.tag_name });
  await expect(row).toHaveAttribute("aria-expanded", "false");
  await expect(dialog.getByRole("button", { name: /0\.2\.2-beta/ })).toHaveCount(0);
  await expect(dialog).not.toContainText("旧版说明");
  await row.press("Enter");
  await expect(dialog.locator("strong")).toHaveText("旧版说明");
  await expect(dialog).toContainText("日期选择器");
  await expect(dialog).not.toContainText("当前在线正文");
  await row.press("Space");
  await expect(row).toHaveAttribute("aria-expanded", "false");
  await expect(dialog).toContainText("ipgw-meta.unbalancedcat.cn");
  await expect(dialog).not.toContainText("日期选择器");
  expect(requests).toBe(2);
});

test("manual upgrade and billing previews remain display-only", async ({ app, page }) => {
  await app.start({ mode: "dev", desktop: true });
  const dialog = page.getByRole("dialog");
  await expect(dialog).toBeVisible();
  await page.keyboard.press("Escape");
  await app.navigate("设置与安全", "开发调试");
  for (const name of ["老用户升级", "账单引导"]) {
    await app.button(name).click();
    await expect(dialog.getByRole("button", { name: settings })).toBeDisabled();
    await dialog.getByRole("button", { name: "知道了" }).click();
    await expect(dialog).toHaveCount(0);
    await expect(page.locator("#history-settings")).not.toHaveAttribute("data-highlight", "");
  }
  expect(app.operations.some((op) => op.startsWith("update/changelog"))).toBe(false);
});

for (const width of [320, 360, 390]) {
  test("narrow dev introduction and settings navigation at " + width, async ({ app, page }) => {
    await page.setViewportSize({ width, height: 720 });
    await page.emulateMedia({ colorScheme: width === 360 ? "dark" : "light" });
    await app.start({
      mode: "dev",
      response(op, _, data) {
        if (op === "auth/status") return { ...data, build_revision: "abcdef123456" };
      },
    });
    const dialog = page.getByRole("dialog", { name: "本次更新" });
    await expect(dialog.getByText(/abcdef12/)).toBeInViewport({ ratio: 1 });
    const button = dialog.getByRole("button", { name: settings });
    await expect(button).toBeInViewport({ ratio: 1 });
    await expect(dialog.getByRole("button", { name: "关闭更新说明" })).toBeInViewport({ ratio: 1 });
    await button.click();
    const target = page.locator("#history-settings");
    await expect(target).toBeFocused();
    await expect(target).toHaveAttribute("data-highlight", "");
    await expect(target.getByRole("heading", { name: "账单与历史" })).toBeInViewport({ ratio: 1 });
    expect(await page.locator("main").evaluate((el) => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(1);
    expect(app.operations).not.toContain("update/changelog/seen");
  });
}
