import { expect, test } from "./fixture.mjs";

async function openHistory(app, page, tab) {
  await app.start({ accounts: ["demo"] });
  await app.navigate("套餐与账单", "上网流量");
  await app.button(tab).click();
  const date = page.locator(".history-tools .date-choice");
  await expect(date).toHaveText("全部日期");
  return date;
}

// Measure before clicking inside the panel: Playwright would scroll hidden controls into view.
function measure(calendar) {
  const panel = calendar.closest(".ip-float");
  const body = calendar.querySelector(".ip-calendar-body");
  const rect = (el) => el.getBoundingClientRect();
  const box = rect(panel);
  const area = rect(body);
  const controls = [...calendar.querySelectorAll("button")];
  const actions = controls.filter((el) => !body.contains(el));
  const presets = [...body.querySelectorAll('[aria-label="快捷日期范围"] button')];
  const cards = controls.filter((el) => /^(开始|结束)日期/.test(el.textContent)).map(rect);
  const days = controls.filter((el) => /^\d{4}-\d\d-\d\d$/.test(el.ariaLabel)).map(rect);
  const inside = (item, bounds) =>
    item.width > 0 && item.height > 0 && item.top >= bounds.top - 1 && item.bottom <= bounds.bottom + 1 &&
    item.left >= bounds.left - 1 && item.right <= bounds.right + 1;
  return {
    inViewport: inside(box, { top: 10, left: 10, bottom: innerHeight - 10, right: innerWidth - 10 }),
    noOverflow: [panel, calendar, body].every((el) => el.scrollWidth <= el.clientWidth + 1) &&
      [panel, calendar].every((el) => el.scrollHeight <= el.clientHeight + 1),
    actions: actions.filter((el) => inside(rect(el), box) && rect(el).top >= area.bottom - 1).map((el) => el.textContent),
    bodyScroll: body.scrollHeight > body.clientHeight + 1,
    centered: Math.abs(box.left + box.right - innerWidth) <= 2 && Math.abs(box.top + box.bottom - innerHeight) <= 2,
    weeks: new Set(days.map((d) => d.top)).size,
    presets: presets.map((el) => el.textContent),
    presetsInRow: new Set(presets.map((el) => rect(el).top)).size === 1,
    aligned: cards.length === 2 && days.length === 42 &&
      Math.abs(cards[0].left - days[0].left) < 1 && Math.abs(cards[1].right - days[6].right) < 1 &&
      Math.abs(cards[0].width - cards[1].width) < 1 &&
      days[0].left - box.left <= 12 && box.right - days[6].right <= 12,
    days: days.length,
    square: days.every((d) => d.width >= 30 && d.width <= 32 && Math.abs(d.width - d.height) < 0.1),
    allVisible: controls.filter((el) => body.contains(el)).every((el) => inside(rect(el), area)),
    edges: days.slice(0, 7).concat(days.slice(-7)).every((d) => inside(d, box) && inside(d, area)),
  };
}

const visiblePanel = { inViewport: true, noOverflow: true, actions: ["取消", "确定"], weeks: 6, days: 42 };
const fullCalendar = {
  ...visiblePanel, bodyScroll: false, allVisible: true, edges: true, square: true, aligned: true,
  presets: ["今天", "近 7 天", "近 30 天", "全部"], presetsInRow: true,
};

for (const [width, height, top, placement] of [
  [1040, 700, 32, "below"],
  [1040, 700, 325, "overlap"],
  [1040, 700, 620, "above"],
  [760, 520, 35, "below"],
  [760, 520, 235, "overlap"],
  [760, 520, 450, "above"],
]) {
  test(`date picker at ${width}x${height}, y=${top} opens ${placement} without scrolling`, async ({ app, page }) => {
    const date = await openHistory(app, page, "结算账单");
    await page.setViewportSize({ width, height });
    // Keep the real trigger and portal. Isolate the documented coordinates from chart and table heights.
    await date.evaluate((el, y) => {
      Object.assign(el.style, {
        position: "fixed", right: "48px", top: y + "px", width: "184px", height: "36px", zIndex: "100",
      });
    }, top);
    await expect.poll(() => date.boundingBox()).toEqual({ x: width - 232, y: top, width: 184, height: 36 });
    await date.click();
    const calendar = page.locator(".ip-calendar");
    await expect.poll(() => calendar.evaluate(measure)).toMatchObject(fullCalendar);
    const box = await page.locator(".ip-float:has(.ip-calendar)").boundingBox();
    expect(box.width).toBeCloseTo(246, 0);
    expect(box.height).toBeGreaterThanOrEqual(400);
    expect(box.height).toBeLessThanOrEqual(430);
    if (placement === "overlap") {
      expect(box.y).toBeLessThan(top + 36);
      expect(box.y + box.height).toBeGreaterThan(top);
    } else {
      expect(Math.abs(box.x + box.width - (width - 48))).toBeLessThanOrEqual(1);
      const gap = placement === "below" ? box.y - (top + 36) : top - (box.y + box.height);
      expect(Math.abs(gap - 8)).toBeLessThanOrEqual(1);
    }
  });
}

test("resizing an open picker keeps actions fixed when only its body fits by scrolling", async ({ app, page }) => {
  const date = await openHistory(app, page, "上网明细");
  await date.click();
  const calendar = page.locator(".ip-calendar");
  for (const width of [390, 360, 320]) {
    await page.setViewportSize({ width, height: 700 });
    await expect.poll(() => calendar.evaluate(measure)).toMatchObject(fullCalendar);
  }
  const compact = { ...visiblePanel, centered: true, bodyScroll: true };
  for (const [width, height] of [[760, 340], [320, 280]]) {
    await page.setViewportSize({ width, height });
    await expect.poll(() => calendar.evaluate(measure)).toMatchObject(compact);
  }
  const confirm = calendar.getByRole("button", { name: "确定", exact: true });
  const before = await confirm.boundingBox();
  const body = calendar.locator(".ip-calendar-body");
  await body.evaluate((el) => (el.scrollTop = el.scrollHeight));
  await expect.poll(() => body.evaluate((el) => el.scrollTop)).toBeGreaterThan(0);
  await expect.poll(() => calendar.evaluate(measure)).toMatchObject(compact);
  expect(await confirm.boundingBox()).toEqual(before);
  await page.setViewportSize({ width: 760, height: 520 });
  await expect.poll(() => calendar.evaluate(measure)).toMatchObject(fullCalendar);
});

test("dismissals discard the draft, confirmation orders a reversed range", async ({ app, page }) => {
  const date = await openHistory(app, page, "缴费记录");
  const calendar = page.locator(".ip-calendar");
  const choice = (name) => calendar.getByRole("button", { name, exact: true });
  for (const dismiss of ["取消", "Escape", "outside"]) {
    await date.press("Enter");
    await choice("近 7 天").click();
    await expect(choice("近 7 天")).toHaveAttribute("aria-pressed", "true");
    if (dismiss === "取消") await choice("取消").click();
    if (dismiss === "outside") await page.mouse.click(2, 2);
    if (dismiss === "Escape") {
      await page.keyboard.press("Escape");
      await expect(date).toBeFocused();
    }
    await expect(calendar).toHaveCount(0);
    await expect(date).toHaveText("全部日期");
  }
  await date.click();
  await calendar.locator('button[aria-label$="-18"]').click();
  await calendar.locator('button[aria-label$="-16"]').click();
  await expect.poll(() => calendar.evaluate(measure)).toMatchObject(fullCalendar);
  for (const label of ["开始日期", "结束日期"]) {
    const card = calendar.getByRole("button", { name: new RegExp(label) });
    await expect(card).toHaveText(/\d{4}\/\d{2}\/\d{2}$/);
    expect(await card.evaluate((el) => el.scrollWidth <= el.clientWidth && el.clientHeight < 52)).toBe(true);
  }
  await choice("确定").click();
  await expect(date).toHaveText(/^\d\d\/16 – \d\d\/18$/);
});

test("keyboard presets remain reachable and scroll into view in a short window", async ({ app, page }) => {
  const date = await openHistory(app, page, "结算账单");
  await page.setViewportSize({ width: 760, height: 340 });
  await date.press("Space");
  const calendar = page.locator(".ip-calendar");
  const choice = name => calendar.getByRole("button", { name, exact: true });
  await expect(choice("今天")).toBeFocused();
  await page.keyboard.press("Tab");
  await expect(choice("近 7 天")).toBeFocused();
  await page.keyboard.press("Space");
  await expect(choice("近 7 天")).toHaveAttribute("aria-pressed", "true");
  await page.keyboard.press("Shift+Tab");
  await expect(choice("今天")).toBeFocused();
  await page.keyboard.press("Space");
  await expect(choice("今天")).toHaveAttribute("aria-pressed", "true");
  const days = calendar.locator('button[aria-label^="20"]');
  await days.last().focus();
  await expect(days.last()).toBeInViewport({ ratio: 1 });
  await expect.poll(() => calendar.locator(".ip-calendar-body").evaluate(el => el.scrollTop)).toBeGreaterThan(0);
  await page.keyboard.press("Tab");
  await expect(choice("取消")).toBeFocused();
  await page.keyboard.press("Tab");
  await expect(choice("确定")).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(calendar).toHaveCount(0);
  await expect(date).toHaveText(/^\d{4}\/\d{2}\/\d{2}$/);
});

test("Escape dismisses the readings calendar before its parent dialog", async ({ app, page }) => {
  await app.start({ accounts: ["demo"] });
  await app.navigate("设置与安全", "账单与历史");
  await app.button("流量对比").click();
  const dialog = page.getByRole("dialog", { name: "流量对比" });
  const date = dialog.locator(".date-choice");
  await page.setViewportSize({ width: 760, height: 520 });
  await date.click();
  const calendar = dialog.locator(".ip-calendar");
  await expect.poll(() => calendar.evaluate(measure)).toMatchObject(fullCalendar);
  await page.keyboard.press("Escape");
  await expect(calendar).toHaveCount(0);
  await expect(date).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(dialog).toHaveCount(0);
});
