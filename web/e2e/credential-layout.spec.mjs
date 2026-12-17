import { test, expect } from "./fixture.mjs";

for (const desktop of [false, true]) {
  test.describe(desktop ? "desktop GUI" : "WebUI", () => {
    test.use({ colorScheme: desktop ? "dark" : "light", deviceScaleFactor: desktop ? 1.5 : 2 });

    test("expanded sidebar keeps readable labels after folding and keyboard navigation", async ({ app, page }) => {
      await app.start({ desktop });
      const sidebar = page.locator("aside");
      const nav = sidebar.locator("nav");
      const current = nav.getByRole("button", { name: "首页" });
      const settings = nav.getByRole("button", { name: "设置与安全" });
      await expect(current).toHaveCSS("font-size", "14px");
      await settings.hover();
      await expect(settings).toHaveCSS("font-size", "14px");
      await nav.getByRole("button", { name: "日志" }).focus();
      await page.keyboard.press("Tab");
      await expect(settings).toBeFocused();
      await sidebar.getByTitle("折叠侧边栏").click();
      await expect(nav.getByText("设置与安全")).toHaveCount(0);
      await expect(nav.getByTitle("设置与安全").locator("svg")).toHaveCSS("width", "16px");
      await sidebar.getByTitle("展开侧边栏").click();
      await expect(sidebar).toHaveCSS("width", "224px");
      await expect(settings).toHaveCSS("font-size", "14px");
      expect(await nav.locator("button").evaluateAll((items) => items.every((item) =>
        item.scrollWidth <= item.clientWidth && item.querySelector("svg").getBoundingClientRect().width === 16
      ))).toBe(true);
    });

    test("temporary credential prompt wraps long account names and retains keyboard controls", async ({ app, page }) => {
      const account = "demo".repeat(12);
      await app.start({ desktop, accounts: [account] });
      await app.navigate("在线设备", "在线设备管理");
      await app.button("查询在线设备").click();
      const title = page.getByRole("heading", { name: "查询在线设备", exact: true });
      const input = page.getByLabel("统一身份认证密码（CAS）", { exact: true });
      const form = page.locator("form").filter({ has: input });
      const details = form.locator("p").first();
      const cancel = form.getByRole("button", { name: "取消" });
      const confirm = form.getByRole("button", { name: "确认继续" });
      await expect(title).toHaveCSS("font-size", "16px");
      await expect(input).toHaveAttribute("type", "password");
      await expect(input).toHaveAttribute("autocomplete", "off");
      await expect(input).toBeFocused();
      for (const item of [details, input, cancel, confirm]) await expect(item).toHaveCSS("font-size", "14px");
      expect(await details.innerText()).toContain(account + "\n本次需要输入");
      await page.setViewportSize({ width: 320, height: 660 });
      for (const item of [title, details, input, cancel, confirm]) await expect(item).toBeInViewport({ ratio: 1 });
      expect(await form.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true);
      await page.keyboard.press("Tab");
      await expect(cancel).toBeFocused();
      await page.keyboard.press("Tab");
      await expect(confirm).toBeFocused();
      await page.keyboard.press("Shift+Tab");
      await page.keyboard.press("Enter");
      await expect(title).toHaveCount(0);
      expect(app.operations).not.toContain("sessions");
      expect(app.operations).not.toContain("login");
    });
  });
}
