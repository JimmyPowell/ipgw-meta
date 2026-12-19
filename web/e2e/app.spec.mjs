import { test, expect, checkBudget } from "./fixture.mjs";

function deferredRequest() {
  let resolve;
  const promise = new Promise((done) => {
    resolve = done;
  });
  return { promise, resolve };
}

for (const mode of ["read", "fresh", "upgrade", "dev", "tray", "mini"]) {
  test("cold start " + mode, async ({ app, page }) => {
    const compact = mode === "mini" || mode === "tray";
    await app.start({
      mode,
      desktop: compact || mode === "dev",
      tray: mode === "tray",
      mini: mode === "mini",
      accounts: mode === "read" ? ["demo"] : [],
    });
    if (compact) {
      await expect(page.getByTitle(mode === "mini" ? "切换完整窗口" : "打开完整仪表盘")).toBeVisible();
      expect(app.operations).not.toContain("update/preview");
    } else if (["upgrade", "dev"].includes(mode)) {
      await expect(page.getByRole("dialog")).toContainText("IPGW-Meta 官网");
      await expect(page.getByRole("dialog")).toContainText("ipgw-meta.unbalancedcat.cn");
      await page.keyboard.press("Escape");
      await expect(page.getByRole("dialog")).toHaveCount(0);
      if (mode === "upgrade")
        await expect.poll(() => app.operations.includes("update/changelog/seen")).toBe(true);
      else expect(app.operations).not.toContain("update/changelog/seen");
    } else {
      await expect.poll(() => app.operations.includes("update/changelog")).toBe(true);
      await expect(page.getByRole("dialog")).toHaveCount(0);
    }
    checkBudget(app.files, mode);
    if (mode === "fresh") {
      await app.navigate("套餐与账单", "保存和同步账单历史");
      await app.button("前往设置 →").click();
      await expect(page.locator("#history-settings")).toBeInViewport();
    }
  });
}

test("management gate keeps pages and event stream dormant", async ({ app, page }) => {
  await app.start({ authenticated: false });
  await expect(page.getByPlaceholder(/WebUI 管理令牌/)).toBeVisible();
  expect(app.operations).toEqual(["auth/status"]);
  expect(await page.evaluate(() => window.streams.length)).toBe(0);
});

test("desktop routes share the session, local history and one event stream", async ({ app, page }) => {
  await app.start({ accounts: ["demo"] });
  await app.navigate("在线设备", "在线设备管理");
  await app.navigate("套餐与账单", "套餐总览");
  const filter = page.getByPlaceholder("查找 IP");
  await filter.fill("demo-filter");
  await app.button("结算账单").click();
  await expect(page.getByPlaceholder("查找编号")).toBeVisible();
  await app.button("上网明细").click();
  await expect(filter).toHaveValue("demo-filter");
  const loaded = new Set(app.files);
  await app.navigate("首页", "校园网连接状态");
  await app.navigate("套餐与账单", "套餐总览");
  await expect(filter).toHaveValue("demo-filter");
  expect(new Set(app.files)).toEqual(loaded);
  await app.navigate("账号配置", "已保存的账号配置");
  await app.navigate("网络网卡", "多网卡枚举");
  await app.navigate("自动重连", "自动重连规则");
  await app.navigate("日志", "运行日志");
  await app.navigate("设置与安全", "账单与历史");
  expect(app.files.some((f) => f.includes("/SnapshotTool-"))).toBe(false);
  await app.button("流量对比").click();
  await expect(page.getByText("记录当前用量", { exact: true })).toBeVisible();
  expect(await page.evaluate(() => window.streams.length)).toBe(1);
  expect(app.operations.filter((op) => op === "status")).toHaveLength(1);
});

test("late load cannot replace a newer tab or consume form edits", async ({ app, page }) => {
  const gate = deferredRequest();
  await app.start({
    block: async (path) => {
      if (path.includes("/history-")) await gate.promise;
    },
  });
  await app.button("套餐与账单").click();
  await expect(page.getByText("正在加载界面…")).toBeVisible();
  await app.navigate("首页", "校园网连接状态");
  gate.resolve();
  await page
    .getByRole("button", { name: /添加账号配置/ })
    .first()
    .click();
  const field = page.locator("#profile-user");
  await field.fill("local-draft");
  await app.emit("history_changed", { profiles: true });
  await expect.poll(() => app.operations.filter((op) => op === "profiles").length).toBe(2);
  await app.emit("status", { session: "online", username: "other" });
  await expect(field).toHaveValue("local-draft");
  await expect(page.getByRole("dialog")).toContainText("每次输入");
  await page.getByRole("dialog").getByRole("button", { name: "关闭" }).click();
  await expect(page.getByText("校园网连接状态", { exact: true })).toBeVisible();
});

for (const failures of [1, 2]) {
  test("chunk failure, explicit retries " + failures, async ({ app, page }) => {
    let calls = 0;
    await app.start({ block: (path) => path.includes("/LogsPage-") && ++calls <= failures });
    await app.button("日志").click();
    await expect(app.button("重试")).toBeVisible();
    await expect(app.button("重新加载应用")).toHaveCount(0);
    await app.button("重试").click();
    if (failures === 2) {
      await expect(app.button("重新加载应用")).toBeVisible();
      await expect(page.locator("main")).toContainText("未保存");
      await app.button("重试").click();
    }
    await expect(page.locator("main")).toContainText("运行日志");
    expect(calls).toBe(failures + 1);
    expect(app.operations.filter((op) => op === "auth/status")).toHaveLength(1);
  });
}

for (const width of [320, 360, 390]) {
  test("mobile navigation " + width, async ({ app, page }) => {
    await page.setViewportSize({ width, height: 810 });
    await page.emulateMedia({ colorScheme: width === 360 ? "dark" : "light" });
    await app.start({ accounts: ["demo"] });
    await app.navigate("套餐与账单", "套餐总览");
    await expect(page.getByPlaceholder("查找 IP")).toBeVisible();
    await app.navigate("系统", "通用偏好");
    await app.navigate("关于", "东北大学校园网跨平台认证");
    await app.navigate("配置", "已保存的账号配置");
    await app.navigate("状态", "套餐总览");
    expect(await page.locator("main").evaluate((el) => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(
      1,
    );
  });
}

test("account change resets filters and rejects late history", async ({ app, page }) => {
  const held = deferredRequest();
  const started = deferredRequest();
  await app.start({
    accounts: ["one", "two"],
    response: async (op, request) => {
      if (op !== "account/history/records") return;
      const { account, filter } = request.postDataJSON();
      if (account === "one" && filter.search) {
        started.resolve();
        await held.promise;
      }
      return {
        total: 1,
        records: [
          {
            key: account,
            ip: account + "-row",
            value: 1,
            seconds: 1,
            at: "2026-02-01 12:00:00",
            start: "2026-02-01 11:59:59",
          },
        ],
      };
    },
  });
  await app.navigate("套餐与账单", "套餐总览");
  await expect(page.locator("main")).toContainText("one-row");
  const filter = page.getByPlaceholder("查找 IP");
  await filter.fill("filtered");
  await started.promise;
  await page.getByRole("combobox").filter({ hasText: "campus-one" }).click();
  await page.getByRole("option", { name: /campus-two/ }).click();
  await expect(page.locator("main")).toContainText("two-row");
  await expect(filter).toHaveValue("");
  const arrived = page.waitForResponse(
    (r) => r.url().endsWith("/records") && r.request().postDataJSON().account === "one",
  );
  held.resolve();
  await (await arrived).finished();
  await app.emit("status", { session: "offline" });
  await expect(page.locator("main")).not.toContainText("one-row");
  await expect(page.locator("main")).toContainText("two-row");
});

test("dev previews do not consume a release or authenticate a campus profile", async ({ app, page }) => {
  await app.start({ mode: "dev", desktop: true });
  await expect(page.getByRole("dialog")).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await app.navigate("设置与安全", "开发调试");
  for (const name of ["首次安装", "老用户升级", "账单引导"]) {
    await app.button(name).click();
    await expect(page.getByRole("dialog")).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(page.getByRole("dialog")).toHaveCount(0);
  }
  expect(app.operations.some((op) => op.startsWith("update/changelog"))).toBe(false);
  expect(app.operations.filter((op) => op === "update/preview")).toHaveLength(1);
});

test.describe("scaled desktop", () => {
  test.use({ deviceScaleFactor: 1.5, colorScheme: "dark" });
  test("desktop profile draft, sheet and chart state", async ({ app, page }) => {
    await app.start({ desktop: true, accounts: ["demo"] });
    await app.navigate("账号配置", "已保存的账号配置");
    await app.button("新增配置").click();
    const dialog = page.getByRole("dialog");
    await expect(dialog).toContainText("系统钥匙串");
    await dialog.getByRole("button", { name: "关闭" }).click();
    await app.navigate("套餐与账单", "套餐总览");
    const chart = app.button("上网流量");
    await chart.click();
    await expect(chart).toHaveAttribute("aria-expanded", "false");
    await app.button("拉取全部历史").click();
    await expect(app.button("取消")).toBeVisible();
    await app.button("取消").click();
    await app.navigate("首页", "校园网连接状态");
    await app.navigate("套餐与账单", "上网流量");
    await expect(chart).toHaveAttribute("aria-expanded", "false");
  });
});

test("history layout is stable through delayed statistics, folding and revisits", async ({ app, page }) => {
  await page.setViewportSize({ width: 390, height: 840 });
  const gate = deferredRequest();
  await app.start({
    accounts: ["demo"],
    response: async (op) => {
      if (op === "account/history/statistics") await gate.promise;
      if (op === "account/history/records")
        return {
          records: [],
          total: 0,
          coverage: { complete: false, updated: 1 },
        };
    },
  });
  await app.navigate("套餐与账单", "上网流量");
  const top = () => page.locator(".history-tools").evaluate((el) => el.offsetTop);
  await expect(page.locator(".chart-skeleton")).toBeVisible();
  const start = await top();
  gate.resolve();
  const heatmap = page.locator(".annual .overflow-x-auto");
  await expect(heatmap).toBeVisible();
  expect(await top()).toBe(start);
  await app.button("周").click();
  await heatmap.evaluate((el) => {
    el.scrollLeft = 85;
    el.dispatchEvent(new Event("scroll"));
  });
  await app.button("结算账单").click();
  await expect(app.button("结算流量")).toBeVisible();
  expect(await top()).toBe(start);
  await app.button("折线图").click();
  await app.button("缴费记录").click();
  await expect(app.button("每月缴费")).toBeVisible();
  expect(await top()).toBe(start);
  await app.button("上网明细").click();
  await expect(app.button("周")).toHaveAttribute("aria-pressed", "true");
  await expect.poll(() => heatmap.evaluate((el) => el.scrollLeft)).toBe(85);
  await app.button("上网流量").click();
  await expect(page.locator(".history-coverage")).toContainText("部分记录");
  await app.button("结算账单").click();
  await expect(app.button("折线图")).toHaveAttribute("aria-pressed", "true");
});

test("a failed tool only retries its own chunk and keeps the editor open", async ({ app, page }) => {
  await app.start({ accounts: ["demo"], block: (path) => path.includes("/SnapshotTool-") });
  await app.navigate("设置与安全", "账单与历史");
  const settings = page.locator("#history-settings");
  await settings.getByRole("button", { name: /^持久保存/ }).click();
  await expect(settings.getByText("每日流量", { exact: true })).toBeVisible();
  await app.button("流量对比").click();
  const dialog = page.getByRole("dialog", { name: "加载窗口" });
  await expect(dialog).toContainText("重试");
  await dialog.getByRole("button", { name: "取消" }).click();
  await expect(dialog).toHaveCount(0);
  await expect(settings.getByText("每日流量", { exact: true })).toBeVisible();
  expect(app.operations).not.toContain("account/history/snapshots");
});
