import { expect, test } from "./fixture.mjs";

// CSS font-family reports the requested stack, not the fallback face used by Chromium.
test("Windows renders CJK rule details, logs and paths with sans-serif glyphs", async ({ app, page }) => {
  test.skip(process.platform !== "win32", "Windows font inventory");
  const cdp = await page.context().newCDPSession(page);
  await app.start({
    fixtures: {
      keepalive: { rules: [{ rule: { id: "default", interval_seconds: 15 }, state: "disabled" }] },
      logs: { entries: [{ id: "line", level: "info", source: "ui", timestamp: 1000, message: "检查完成" }] },
      "system/info": { data_directory_state: "ready", config_dir: "C:/测试目录" },
    },
  });
  await cdp.send("DOM.enable");
  await cdp.send("CSS.enable");
  async function checkText(selector, sample, size) {
    const element = page.locator(selector).filter({ hasText: sample }).last();
    await expect(element).toBeVisible();
    if (size) await expect(element).toHaveCSS("font-size", size);
    await element.evaluate((el) => el.setAttribute("data-font-probe", ""));
    try {
      const { root } = await cdp.send("DOM.getDocument");
      const { nodeId } = await cdp.send("DOM.querySelector", { nodeId: root.nodeId, selector: "[data-font-probe]" });
      const { fonts } = await cdp.send("CSS.getPlatformFontsForNode", { nodeId });
      const names = fonts.map((font) => font.familyName + " " + font.postScriptName).join(", ");
      expect(names).toMatch(/YaHei|雅黑|Noto Sans|PingFang|HarmonyOS Sans|MiSans/i);
      expect(names).not.toMatch(/SimSun|宋体/i);
    } finally {
      await element.evaluate((el) => el.removeAttribute("data-font-probe"));
    }
  }
  await app.navigate("自动重连", "自动重连规则");
  await checkText("#keepalive-default div", "网卡：默认路由", "13px");
  await app.navigate("日志", "运行日志");
  await checkText("main span", "检查完成", "13px");
  await app.navigate("设置与安全", "通用偏好");
  await checkText("main .font-mono", "测试目录");
});
