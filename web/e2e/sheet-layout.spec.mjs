import { expect, test } from "./fixture.mjs";

// The dialog has a maximum height but no fixed one. With a 0% flex basis WebKit
// ignored the content height, so a short body collapsed to its padding (#90).
const measure = (sheet) =>
  sheet.evaluate((node) => {
    const [header, body] = node.children;
    const box = node.getBoundingClientRect();
    return {
      height: box.height,
      inside: box.top >= 0 && box.bottom <= innerHeight && box.left >= 0 && box.right <= innerWidth,
      header: header.getBoundingClientRect().height,
      visible: body.clientHeight,
      content: body.scrollHeight,
      limit: innerHeight * 0.9,
    };
  });

async function expectWhole(sheet) {
  const size = await measure(sheet);
  expect(size.inside).toBe(true);
  expect(size.content).toBeGreaterThan(80);
  expect(size.visible).toBe(size.content);
  // Only the one-pixel borders remain besides the header and the body.
  expect(Math.abs(size.height - size.header - size.visible)).toBeLessThanOrEqual(3);
}

async function expectScrollable(sheet, limit) {
  await sheet.evaluate((node) => {
    const text = document.createElement("p");
    text.textContent = "保存范围和数据处理说明。".repeat(600);
    node.children[1].prepend(text);
  });
  const size = await measure(sheet);
  expect(size.inside).toBe(true);
  expect(size.content).toBeGreaterThan(size.visible);
  expect(Math.abs(size.height - (limit ?? size.limit))).toBeLessThanOrEqual(2);
}

const month = { usage: 12 };
const history = {
  "account/history/preview": { usage: 3 },
  "account/history/accounts": {
    storage: "ready",
    accounts: {
      demo: {
        id: "demo",
        user: "demo",
        profiles: ["campus-demo"],
        count: 1,
        reduced: 0,
        policy: { revision: "local", months: month, archived: false, auto: false, hours: 6 },
      },
    },
    bytes: 0,
    warning: "",
  },
};

for (const [width, height] of [
  [1040, 700],
  [390, 844],
]) {
  test.describe(`${width}×${height}`, () => {
    // Navigate in the desktop layout, then open the dialog at the target size.
    async function openSettings(app, page) {
      await app.start({ accounts: ["demo"], fixtures: history });
      await app.navigate("设置与安全", "通用偏好");
      await page.setViewportSize({ width, height });
      return page.locator("#history-settings");
    }

    test("history confirmation fits short text and scrolls long text", async ({ app, page }) => {
      const settings = await openSettings(app, page);
      await settings.getByRole("button", { name: /^持久保存/ }).click();
      await settings.getByRole("switch", { name: "全部持久保存" }).click();
      await settings.getByRole("button", { name: "应用更改" }).click();
      const sheet = page.getByRole("dialog", { name: "确认历史操作" });
      await expectWhole(sheet);
      const confirm = sheet.getByRole("button", { name: "确认", exact: true });
      const cancel = sheet.getByRole("button", { name: "取消", exact: true });
      await expect(confirm).toBeInViewport({ ratio: 1 });
      await expect(cancel).toBeInViewport({ ratio: 1 });
      await expectScrollable(sheet);
      await expect(confirm).not.toBeInViewport();
      await confirm.scrollIntoViewIfNeeded();
      await expect(confirm).toBeInViewport({ ratio: 1 });
      await cancel.click();
      await expect(sheet).toHaveCount(0);
      expect(app.operations).not.toContain("account/history/settings");
    });

    test("wide comparison keeps its content visible", async ({ app, page }) => {
      const settings = await openSettings(app, page);
      await settings.getByRole("button", { name: "流量对比" }).click();
      const sheet = page.getByRole("dialog", { name: "流量对比" });
      await expect(sheet.getByRole("button", { name: "记录当前用量" })).toBeInViewport({ ratio: 1 });
      if (width > 600) await expectWhole(sheet);
      else expect((await measure(sheet)).height).toBeCloseTo(height, 0); // Fullscreen on phones.
      await expectScrollable(sheet, width > 600 ? undefined : height);
    });
  });
}
