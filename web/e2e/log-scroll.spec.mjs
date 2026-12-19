import { expect, test } from "./fixture.mjs";

test("log following respects the toggle and keeps working when the buffer is full", async ({ app, page }) => {
  const entry = id => ({ id, timestamp: 1000 + id, level: "info", source: "ui", message: "示例事件 " + id });
  const entries = Array.from({ length: 500 }, (_, i) => entry(i + 1));
  await app.start({ fixtures: { logs: { entries, level: "info", recording: false, file_size_bytes: 0 } } });
  await app.navigate("日志", "运行日志");
  const list = page.getByRole("region", { name: "日志列表" });
  const atBottom = () => list.evaluate(el =>
    el.scrollHeight > el.clientHeight && Math.abs(el.scrollHeight - el.clientHeight - el.scrollTop) < 1,
  );
  await expect.poll(atBottom).toBe(true);

  await app.button("自动滚底：开").click();
  await list.evaluate(el => { el.scrollTop = 0; });
  await app.emit("log", entry(501));
  await expect(list.getByText("示例事件 501", { exact: true })).toBeAttached();
  await expect(list.getByText("示例事件 1", { exact: true })).toHaveCount(0);
  expect(await list.evaluate(el => el.scrollTop)).toBe(0);

  await app.button("自动滚底：关").click();
  await expect.poll(atBottom).toBe(true);
  await list.evaluate(el => { el.scrollTop = 0; });
  await app.emit("log", entry(502));
  await expect(list.getByText("示例事件 502", { exact: true })).toBeAttached();
  await expect.poll(atBottom).toBe(true);
});
