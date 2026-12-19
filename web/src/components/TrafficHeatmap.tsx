import { useLayoutEffect, useMemo, useRef, useState } from "react";
import { annualCalendar, calendarMonths, weekHeight, heatScale, type CalendarMode } from "../lib/trends";
import { weekdays } from "../lib/dates";
import { campusDay } from "../lib/history";
import type { Point } from "../lib/vault";
import { formatBytes } from "../lib/utils";
import { Float } from "./Overlays";

const names: Record<string, string> = {
  official: "官方统计",
  usage: "明细小计",
  gateway: "网关估算",
  package: "套餐估算",
};
const valueText = (v?: number) => (v == null ? "无记录" : formatBytes(v));
const dayText = (date: string) => Number(date.slice(5, 7)) + "月" + Number(date.slice(8)) + "日";

type Props = {
  points: Point[];
  year: number;
  mode: CalendarMode;
  onChoose: (from: string, to: string) => void;
  scroll: { left?: number };
  initialDate?: string;
  onSelect?: (date: string) => void;
};
type Target = { el: HTMLButtonElement; index: number; fixed: boolean };
export function TrafficHeatmap({ points, year, mode, onChoose, scroll, initialDate, onSelect }: Props) {
  const today = campusDay(new Date());
  const cells = useMemo(() => annualCalendar(year, points, mode, today), [year, points, mode, today]);
  const months = useMemo(() => calendarMonths(cells), [cells]);
  const scale = useMemo(() => heatScale(cells.map((c) => c.value ?? 0)), [cells]);
  const peak = Math.max(0, ...cells.map((c) => c.value ?? 0));
  const first = cells.findIndex((c) => c.inside);
  const last = cells.length - 1 - [...cells].reverse().findIndex((c) => c.inside);
  const fallback =
    points
      .filter((p) => p.date.startsWith(String(year)) && p.date <= today)
      .map((p) => p.date)
      .sort()
      .pop() ?? (today.startsWith(String(year)) ? today : year + "-01-01");
  const [target, set] = useState<Target | null>(null);
  const [date, remember] = useState(initialDate ?? "");
  const selected = Math.max(
    first,
    cells.findIndex((c) => c.date === (date || fallback)),
  );
  const active = cells[target?.index ?? selected];
  const month = months.get(active.date.slice(0, 7));
  const container = useRef<HTMLDivElement>(null);
  const week = mode === "week",
    cumulative = mode === "cumulative";
  const weekText = (c: typeof active) => dayText(c.from) + " – " + dayText(c.to);
  // Use the latest selected cell on resize until the user pans the calendar.
  const selection = useRef(selected);
  const placed = useRef<number | undefined>(undefined);
  useLayoutEffect(() => {
    selection.current = selected;
  }, [selected]);
  useLayoutEffect(() => {
    const el = container.current;
    if (!el) return;
    const place = () => {
      if (!el.clientWidth) return;
      const position = Math.floor(selection.current / 7) * 17 - el.clientWidth * 0.75;
      el.scrollLeft = scroll.left ?? Math.max(0, position);
      placed.current = el.scrollLeft;
    };
    place();
    const resize = new ResizeObserver(place);
    resize.observe(el);
    return () => resize.disconnect();
  }, [scroll, year]);
  const selectDate = (next: string) => {
    remember(next);
    onSelect?.(next);
  };
  const pick = (el: HTMLButtonElement, i: number, fixed = false) => {
    set((old) => (old?.fixed && !fixed ? old : old?.fixed && old.el === el ? null : { el, index: i, fixed }));
    if (fixed) selectDate(cells[i].date);
  };
  const leave = () => set((t) => (t?.fixed ? t : null));
  const amount = cumulative ? month?.value : active.value;
  return (
    <div className="annual">
      <div className="chart-reading">
        <strong>{amount == null ? "—" : formatBytes(amount)}</strong>
        <span>
          {cumulative
            ? Number(active.date.slice(5, 7)) +
              " 月累计" +
              (month ? " · 截至 " + dayText(month.date) : " · 数据不全")
            : week
              ? weekText(active) + " · " + active.count + "/" + active.expected + " 天"
              : dayText(active.date)}
        </span>
        <span>
          {(week ? active.mixed : cumulative ? month?.mixed : false)
            ? "含小计或估算"
            : !week && !cumulative && active.sample
              ? names[active.sample.source ?? "usage"]
              : ""}
        </span>
      </div>
      <div className="flex gap-1 min-w-0 text-xs text-muted-foreground">
        <div className="flex flex-col shrink-0 gap-[3px] pt-[24px] w-4">
          {weekdays.map((label, row) => (
            <span key={label} className="h-[14px] leading-[14px]">
              {!week && row % 2 === 1 && label}
            </span>
          ))}
        </div>
        <div
          ref={container}
          onScroll={(e) => {
            const left = e.currentTarget.scrollLeft;
            if (left !== placed.current) {
              placed.current = undefined;
              scroll.left = left;
            }
            leave();
          }}
          className="calendar-scroll overflow-x-auto overscroll-x-contain min-w-0 pb-1"
        >
          <div className="relative pt-[22px] w-max">
            {cells.map(
              (c, i) =>
                c.inside &&
                c.date.endsWith("-01") && (
                  <span key={c.date} className="absolute top-0"
                    style={{ left: Math.floor(i / 7) * 17 + 2 }}>
                    {Number(c.date.slice(5, 7))}月
                  </span>
                ),
            )}
            <div
              className="calendar-cells"
              role="group"
              aria-label={year + " 年上网流量"}
              onMouseLeave={leave}
            >
              {cells.map((c, i) => {
                const v = week ? c.value : c.sample?.value;
                const level = week ? (i % 7 >= 7 - weekHeight(v ?? 0, peak) ? 3 : 0) : scale(c.value ?? 0);
                if (!c.inside) return <span key={c.date} data-level={week ? level : undefined} />;
                return (
                  <button
                    key={c.date}
                    type="button"
                    data-date={c.date}
                    data-level={level}
                    aria-current={i === selected && (onSelect || initialDate) ? "date" : undefined}
                    className={onSelect || initialDate ? "aria-[current=date]:ring-1 ring-foreground ring-offset-1 ring-offset-card" : undefined}
                    tabIndex={i === selected ? 0 : -1}
                    aria-label={(week ? weekText(c) : c.date) + "，" + valueText(v)}
                    aria-pressed={Boolean(target?.fixed && target.index === i)}
                    onMouseEnter={(e) => pick(e.currentTarget, i)}
                    onFocus={(e) => {
                      if (e.currentTarget.matches(":focus-visible")) {
                        selectDate(c.date);
                        pick(e.currentTarget, i);
                      }
                    }}
                    onBlur={leave}
                    onClick={(e) => pick(e.currentTarget, i, true)}
                    onKeyDown={(e) => {
                      const delta: Record<string, number> = {
                        ArrowDown: 1,
                        ArrowUp: -1,
                        ArrowRight: 7,
                        ArrowLeft: -7,
                      };
                      if (!(e.key in delta)) return;
                      e.preventDefault();
                      set(null);
                      const n = Math.max(first, Math.min(last, i + delta[e.key]));
                      const el = e.currentTarget.parentElement!.children[n] as HTMLButtonElement;
                      el.focus({ preventScroll: true });
                      el.scrollIntoView({ block: "nearest", inline: "nearest" });
                    }}
                  />
                );
              })}
            </div>
          </div>
        </div>
      </div>
      {target && (
        <Float anchor={target.el} close={() => set(null)} soft={!target.fixed} focus={target.fixed}>
          <div className={target.fixed ? "p-3" : ""}>
            <div>{week ? weekText(active) : dayText(active.date)}</div>
            <strong>{valueText(week ? active.value : active.sample?.value)}</strong>
            {week && active.count < active.expected && (
              <div className="text-xs text-muted-foreground">
                已统计 {active.count}/{active.expected} 天
              </div>
            )}
            {target.fixed && (
              <button
                type="button"
                className="block mt-2 text-xs inline-action"
                onClick={() => {
                  set(null);
                  onChoose(week ? active.from : active.date, week ? active.to : active.date);
                }}
              >
                {week ? "查看当周明细" : cumulative && onSelect ? "查看当月明细" : "查看当日明细"}
              </button>
            )}
          </div>
        </Float>
      )}
      <div className="flex items-center gap-1 justify-end text-xs text-muted-foreground mt-2">
        {week ? (
          <>最高周 {formatBytes(peak)}</>
        ) : (
          <>
            少
            {[0, 1, 2, 3, 4].map((n) => (
              <i key={n} data-level={n} />
            ))}
            多
          </>
        )}
      </div>
    </div>
  );
}
