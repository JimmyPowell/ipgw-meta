import { test, expect } from "./fixture.mjs";

test.describe("332×360 compact windows", () => {
  test.use({ viewport: { width: 332, height: 360 }, deviceScaleFactor: 1.25 });
  for (const mode of ["tray", "mini"]) {
    for (const count of [0, 1, 5]) {
      test(`${mode} with ${count} profiles keeps actions in view`, async ({ app, page }) => {
        const accounts = Array.from({ length: count }, (_, i) => "demo-" + i);
        const profiles = accounts.map((username, i) => ({
          name: "校园网演示配置名称很长以测试窄窗口的显示效果-" + i,
          username,
          credential: { provider: "prompt" },
          is_default: i === 0,
        }));
        await app.start({
          mode,
          desktop: true,
          tray: mode === "tray",
          mini: mode === "mini",
          accounts,
          fixtures: {
            profiles: { profiles, default_profile: profiles[0]?.name ?? "" },
            keepalive: { rules: [], enabled_count: 12, online_count: 10, alert_count: 2 },
            status: count
              ? {
                  session: "online",
                  username: accounts[0],
                  online_ip: "192.0.2.1",
                  summary: { traffic_bytes: 123456789101, duration_seconds: 1234567 },
                }
              : { session: "offline" },
          },
        });
        await expect(page.getByTitle(mode === "mini" ? "切换完整窗口" : "打开完整仪表盘")).toBeInViewport();
        const rows = page.getByRole("button", { name: /^校园网演示配置/ });
        await expect(rows).toHaveCount(count);
        if (count) {
          await expect(page.getByText("本次用量")).toBeVisible();
          await expect(rows.first()).toBeInViewport({ ratio: 1 });
          await rows.last().scrollIntoViewIfNeeded();
          await expect(rows.last()).toBeInViewport({ ratio: 1 });
        }
        for (const label of ["登录", "扫码", "注销"]) {
          await expect(app.button(label)).toBeInViewport({ ratio: 1 });
        }
        await expect(page.getByText("10/12 在线 · 暂停 2")).toBeInViewport({ ratio: 1 });
        await expect(page.getByRole("switch", { name: "切换自动重连" })).toBeInViewport({ ratio: 1 });
        expect(await page.locator("#root").evaluate((el) =>
          el.scrollHeight <= el.clientHeight && el.scrollWidth <= el.clientWidth,
        )).toBe(true);
      });
    }
  }
});

for (const width of [320, 1280]) {
  test("chart labels and geometry at " + width, async ({ app, page }) => {
    await page.setViewportSize({ width, height: 840 });
    await app.start({
      accounts: ["demo"],
      response(op, request, data) {
        if (op !== "account/history/statistics") return;
        const { kind, from } = request.postDataJSON().filter;
        if (kind === "recharges") {
          const date = from.slice(0, 7);
          return { ...data, points: [{ date, key: date, value: -1234567890, count: 1 }] };
        }
        if (kind === "bills") {
          return {
            ...data,
            points: Array.from({ length: 14 }, (_, i) => ({
              date: "2025-12-" + (10 + i),
              key: String(i),
              value: (i + 1) * 123456789,
              count: 1,
            })),
          };
        }
      },
    });
    await app.navigate("套餐与账单", "上网流量");
    const calendar = page.locator(".calendar-cells");
    await expect(calendar).toBeVisible();
    const firstCell = () => calendar.locator("button").first().evaluate((el) => {
      const rect = el.getBoundingClientRect();
      const slot = el.closest(".chart-slot").getBoundingClientRect();
      return [rect.x - slot.x, rect.y - slot.y, rect.width, rect.height];
    });
    const initial = await firstCell();
    for (const day of ["一", "三", "五"]) {
      const label = page.locator(".annual").getByText(day, { exact: true });
      const offset = await label.evaluate((el) => {
        const cells = el.closest(".annual").querySelector(".calendar-cells");
        const row = "日一二三四五六".indexOf(el.textContent);
        const center = (node) => node.getBoundingClientRect().y + node.getBoundingClientRect().height / 2;
        return center(el) - center(cells.children[row]);
      });
      expect(Math.abs(offset)).toBeLessThanOrEqual(1);
    }
    for (const mode of ["周", "月累计", "日"]) {
      await app.button(mode).click();
      expect(await firstCell()).toEqual(initial);
    }
    for (const [tab, title] of [["结算账单", "每笔结算流量"], ["缴费记录", "每月缴费金额"]]) {
      await app.button(tab).click();
      await expect(page.getByRole("group", { name: title })).toBeVisible();
      if (tab === "缴费记录") await expect(page.locator(".chart-reading")).toContainText("-12345678.90");
      const clipped = await page.locator(".chart-slot svg text").evaluateAll((labels) =>
        labels.filter((label) => {
          const box = label.getBBox();
          const svg = label.ownerSVGElement;
          return box.x < -1 || box.y < -1 || box.x + box.width > svg.clientWidth + 1 ||
            box.y + box.height > svg.clientHeight + 1;
        }).map((label) => label.textContent),
      );
      expect(clipped).toEqual([]);
      expect(await page.locator(".chart-slot").evaluate((el) => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(1);
    }
  });
}
