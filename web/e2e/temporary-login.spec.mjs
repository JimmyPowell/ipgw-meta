import { expect, test } from "./fixture.mjs";

const labels = ["扫码登录", "密码登录", "IPGW Key 登录", "短信登录"];
const login = (scope) => scope.getByRole("region", { name: "临时登录" });

async function checkLayout(section, rows, inline = false) {
  const layout = await section.evaluate((node, labels) => {
    const buttons = [...node.querySelectorAll("button")].filter((b) => labels.includes(b.textContent.trim()));
    const rects = buttons.map((b) => b.getBoundingClientRect());
    const label = [...node.querySelectorAll("span")].find((s) => s.textContent === "临时登录").getBoundingClientRect();
    return {
      labels: buttons.map((b) => b.textContent.trim()),
      inset: rects[0].left - buttons[0].parentElement.getBoundingClientRect().left,
      gaps: rects.slice(1).map((rect, i) => rect.left - rects[i].right),
      rows: new Set(rects.map((r) => r.top)).size,
      inline: label.top >= rects[0].top && label.bottom <= rects[0].bottom,
      overflow: node.scrollWidth > node.clientWidth + 1 || buttons.some((button, index) => {
        const range = document.createRange();
        range.selectNodeContents(button);
        const content = range.getBoundingClientRect();
        return content.left < rects[index].left || content.right > rects[index].right;
      }),
    };
  }, labels);
  expect(layout).toMatchObject({ labels, rows, inline, overflow: false });
  if (rows === 1) {
    expect(layout.inset).toBe(0);
    expect(layout.gaps).toEqual([8, 8, 8]);
  }
}

test("temporary login fits the available card width and keeps help centered", async ({ app, page }) => {
  await app.start({ mode: "fresh" });
  const section = login(page);
  await expect(section.getByRole("button", { name: "密码和 IPGW Key 怎么选" })).toBeVisible();
  for (const [width, rows] of [[239, 4], [240, 2], [280, 2], [459, 2], [460, 1], [549, 1], [550, 1]]) {
    await section.evaluate((node, size) => (node.style.width = size + "px"), width);
    await checkLayout(section, rows, width >= 550);
  }
  const label = await section.getByText("临时登录", { exact: true }).boundingBox();
  const icon = await section.getByRole("button", { name: "密码和 IPGW Key 怎么选" }).locator("svg").boundingBox();
  expect(Math.abs(label.y + label.height / 2 - icon.y - icon.height / 2)).toBeLessThanOrEqual(1);
  await section.evaluate((node) => node.style.removeProperty("width"));
  await page.setViewportSize({ width: 320, height: 810 });
  // Wait for the mobile dock to replace the desktop sidebar after matchMedia changes.
  await expect(app.button("配置")).toBeVisible();
  await checkLayout(section, 2);
});

test("offline first launch opens each confirmation form without starting authentication", async ({ app, page }) => {
  await app.start({ mode: "fresh" });
  const section = login(page);
  await expect(section.getByText("添加账号配置 →")).toBeVisible();
  for (const name of labels) {
    await section.getByRole("button", { name, exact: true }).click();
    await expect(page.getByText(name.startsWith("IPGW") ? "一次性 IPGW Key 登录" : "一次性" + name)).toBeVisible();
    await expect(page.getByPlaceholder("目标学号 / 工号")).toHaveValue("");
    await expect(app.button("继续登录")).toBeDisabled();
    await app.button("取消").click();
  }
  expect(app.operations).not.toContain("login");
});

test("empty profiles while already online keep add, logout and temporary actions distinct", async ({ app, page }) => {
  await app.start({ mode: "fresh", fixtures: { status: { session: "online", username: "demo" } } });
  await expect(app.button("添加账号配置")).toBeVisible();
  await expect(login(page).getByText("添加账号配置 →")).toHaveCount(0);
  await expect(app.button("注销")).toBeVisible();
  await expect(login(page).getByText("扫码登录")).toBeEnabled();
  await app.button("添加账号配置").click();
  await expect(page.locator("#profile-user")).toHaveValue("");
  await expect(app.button("使用当前在线账号")).toBeVisible();
});

test("pending and failed configuration reads never show first-use actions", async ({ app, page }) => {
  let release;
  const pending = new Promise((resolve) => (release = resolve));
  const loading = app.start({
    failure: async (op) => {
      if (op !== "profiles") return;
      await pending;
      return { status: 500, error: { code: "config", message: "test" } };
    },
  });
  try {
    await expect(page.getByText("正在读取账号配置…")).toBeVisible();
    await expect(login(page)).toHaveCount(0);
  } finally {
    release();
    await loading;
  }
  await expect(page.getByText(/账号配置读取失败/)).toBeVisible();
  await expect(login(page)).toHaveCount(0);
  await expect(page.getByRole("button", { name: /添加账号配置/ })).toHaveCount(0);
});

test("fresh preview uses the same layout in the smaller dialog and has no live controls", async ({ app, page }) => {
  await app.start({ mode: "dev", desktop: true });
  await expect(page.getByRole("dialog")).toBeVisible();
  await page.keyboard.press("Escape");
  await app.navigate("设置与安全", "开发调试");
  await app.button("首次安装").click();
  const dialog = page.getByRole("dialog", { name: "首次安装预览" });
  const section = login(dialog);
  const heading = await dialog.getByText("校园网未连接").boundingBox();
  await checkLayout(section, 1);
  expect((await section.boundingBox()).y - heading.y - heading.height).toBeGreaterThanOrEqual(12);
  await expect(section.getByRole("button")).toHaveCount(5);
  await expect(section.locator("button:enabled, a")).toHaveCount(0);
  await page.setViewportSize({ width: 320, height: 810 });
  await checkLayout(section, 2);
  await page.keyboard.press("Escape");
  await expect(dialog).toHaveCount(0);
  expect(app.operations).not.toContain("update/changelog/seen");
});
