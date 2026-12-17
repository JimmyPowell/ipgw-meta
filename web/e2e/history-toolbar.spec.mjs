import { expect, test } from "./fixture.mjs";

async function checkToolbar(tools) {
  const layout = await tools.evaluate((node) => {
    const date = node.querySelector(".date-choice");
    const controls = [...node.querySelectorAll(":scope > button")].map((el) => el.getBoundingClientRect());
    const text = date.querySelector("span");
    return {
      dateWidth: date.getBoundingClientRect().width,
      gaps: controls.slice(1).map((box, i) => box.left - controls[i].right),
      singleRow: controls.every((box) => box.top === controls[0].top),
      usable: controls.every((box) => box.width >= 36 && box.height >= 36),
      overflow: [node, node.querySelector("strong"), text].some((el) => el.scrollWidth > el.clientWidth + 1),
    };
  });
  expect(layout).toMatchObject({ gaps: [8, 8], singleRow: true, usable: true, overflow: false });
  expect(layout.dateWidth).toBeLessThanOrEqual(184);
  return layout.dateWidth;
}

for (const tab of ["上网明细", "结算账单", "缴费记录"]) {
  test(tab + " keeps date, reset and CSV grouped when wrapping", async ({ page, app }) => {
    await app.start({
      accounts: ["demo"],
      fixtures: {
        "account/history/records": { records: [], total: 12345, coverage: { complete: false, updated: 1 } },
      },
    });
    await app.navigate("套餐与账单", "上网流量");
    await app.button(tab).click();
    const tools = page.locator(".history-tools");
    await expect(tools).toContainText("部分记录");
    const date = tools.locator(".date-choice");
    const reset = app.button("重置筛选");
    const vault = page.locator("section.vault");
    const sizes = async () => {
      const widths = [];
      await page.setViewportSize({ width: 1280, height: 860 });
      // 47rem is a container breakpoint, independent of the outer window.
      for (const width of [753, 752, 747, 369]) {
        await vault.evaluate((node, w) => (node.style.width = w + "px"), width);
        expect(await checkToolbar(tools)).toBe(184);
      }
      await vault.evaluate((node) => node.style.removeProperty("width"));
      for (const width of [390, 360, 320]) {
        await page.setViewportSize({ width, height: 840 });
        await expect(app.button("配置")).toBeVisible();
        expect(await vault.evaluate((el) => el.scrollWidth <= el.clientWidth + 1)).toBe(true);
        widths.push(await checkToolbar(tools));
      }
      return widths;
    };

    await expect(date).toHaveText("全部日期");
    await expect(reset).toBeDisabled();
    const initial = await sizes();
    await date.click();
    const calendar = page.locator(".ip-calendar");
    await calendar.locator('button[aria-label$="-14"]').click();
    await calendar.getByRole("button", { name: /^\d{4}年\d+月$/ }).click();
    await app.button("上一年").click();
    await app.button("12月").click();
    await calendar.locator('button[aria-label$="-12-31"]').click();
    await app.button("确定").click();
    await expect(date).toHaveText(/^\d\d\/12\/31 – \d\d\/\d\d\/14$/);
    expect(await sizes()).toEqual(initial);
    await reset.click();
    await expect(date).toHaveText("全部日期");
    await app.button("导出 CSV").click();
    await expect(app.button("隐藏 IP 和编号")).toBeVisible();
    await page.keyboard.press("Escape");
  });
}
