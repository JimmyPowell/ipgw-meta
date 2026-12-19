import { expect, test } from "./fixture.mjs";

test("processed rows, saved rows and filtered totals stay distinct on repeated syncs", async ({ app, page }) => {
  let round = 0;
  await app.start({
    accounts: ["demo"],
    response(op, request, data) {
      if (op === "account/history/accounts") {
        data.accounts.demo.policy.months = { bills: 3, usage: 0, daily: 12 };
        data.accounts.demo.count = 3;
      }
      if (op === "account/history/sync" && round) {
        return { demo: {
          id: "query-" + round, account: "demo", state: "done", message: "同步完成",
          kind: "bills", count: 29, page: 3, updated: 1700000000 + round,
        } };
      }
      if (op === "account/history/records") {
        const { filter } = request.postDataJSON();
        if (filter.kind !== "bills") return;
        const records = [1, 2, 3].slice(0, filter.from ? 1 : 3).map((n) => ({
          kind: "bills", key: String(n), at: "2026-12-0" + n, value: n, cost: 0, seconds: 1,
        }));
        return { total: records.length, records };
      }
    },
  });
  await app.navigate("套餐与账单", "上网流量");
  await app.button("结算账单").click();
  const tools = page.locator(".history-tools");
  const dialog = page.getByRole("dialog");
  await app.button("刷新近期记录").click();
  await expect(dialog).toContainText("最多 5 页");
  await expect(dialog).toContainText("结算账单 · 最近 3 个自然月（含本月）");
  await expect(dialog).toContainText("先延长保存期限");
  await expect(dialog).not.toContainText("永久保存");
  await expect(dialog.locator('input[type="password"]')).toHaveCSS("font-size", "14px");
  await expect(dialog.getByRole("button", { name: "确认查询" })).toHaveCSS("font-size", "12px");
  await app.button("取消").click();
  // Drive the local poller with synthetic results, without submitting credentials.
  for (round = 1; round <= 2; round++) {
    const polled = page.waitForResponse((r) => r.url().endsWith("/history/sync"));
    await page.evaluate(() => window.dispatchEvent(new Event("history-progress")));
    await polled;
    await app.button("最近同步").click();
    await expect(dialog).toContainText("本次处理 29 条");
    await expect(dialog).not.toContainText("新增");
    await page.keyboard.press("Escape");
    await expect(tools).toContainText("当前显示 3 条");
  }
  await tools.locator(".date-choice").click();
  await app.button("近 30 天").click();
  await app.button("确定").click();
  await expect(tools).toContainText("当前显示 1 条");
  await app.button("显示范围").click();
  await expect(page.getByRole("tooltip")).toContainText("已按当前条件筛选");
  await expect(page.getByRole("tooltip")).toContainText("最近 3 个自然月");
  await page.keyboard.press("Escape");
  await app.button("拉取全部历史").click();
  await expect(dialog).toContainText("各类仍按保存期限保留");
  await expect(dialog).toContainText("上网明细 · 永久保存");
  await expect(dialog).toContainText("缴费记录 · 仅本窗口");
  await expect(dialog).toContainText("每日流量 · 最近 12 个自然月");
  await expect(dialog).toContainText("结算账单 · 最近 3 个自然月");
  const scope = dialog.getByRole("combobox", { name: "同步范围" });
  await scope.click();
  await page.getByRole("option", { name: "缴费记录" }).click();
  await expect(dialog).not.toContainText("延长保存期限");
  await expect(dialog).not.toContainText("永久保存");
  await app.button("取消").click();
});

test("temporary storage and daily-only refresh never promise persisted or paginated data", async ({ app, page }) => {
  await app.start({
    accounts: ["demo"],
    response(op, request, data) {
      if (op === "account/history/accounts") data.storage = "temporary";
    },
  });
  await app.navigate("套餐与账单", "上网流量");
  await expect(page.getByText(/暂无记录，可选择/)).toContainText("刷新近期记录");
  await app.button("刷新近期记录").click();
  const dialog = page.getByRole("dialog");
  await expect(dialog).toContainText("上网明细 · 仅本窗口");
  await expect(dialog).toContainText("每日流量 · 仅本窗口");
  await expect(dialog).not.toContainText("延长保存期限");
  await dialog.getByRole("combobox", { name: "同步范围" }).click();
  await page.getByRole("option", { name: "每日流量", exact: true }).click();
  await expect(dialog).not.toContainText("5 页");
  await expect(dialog).not.toContainText("上网明细");
  await app.button("取消").click();
});
