import { useLayoutEffect, useRef, useState } from "react";
import { adjacentMonths, paymentAxis } from "../lib/trends";
import { chartScale } from "../lib/history";
import { formatBytes, formatMoney } from "../lib/utils";

type Point = { key: string; date: string; value: number; count: number; break?: boolean; unknown?: boolean };

export function SeriesChart({
  points,
  money,
  line,
  scroll,
  onPick,
}: {
  points: Point[];
  money: boolean;
  line: boolean;
  scroll: { left?: number };
  onPick: (p: Point) => void;
}) {
  const [key, setKey] = useState("");
  const [width, setWidth] = useState(540);
  const viewport = useRef<HTMLDivElement>(null);
  const active =
    points.find((p) => p.key === key) ??
    [...points].reverse().find((p) => !p.unknown) ??
    points[points.length - 1];
  const display = (p: Point) =>
    p.unknown
      ? "未覆盖"
      : money
        ? formatMoney({ currency: "CNY", minor_units: p.value })
        : formatBytes(p.value);
  const scale = money ? paymentAxis(points.map((p) => p.value)) : byteAxis(points);
  const { label, unit, bottom, top } = scale;
  const ticks = Array.from(
    { length: Math.round((top - bottom) / scale.step) + 1 },
    (_, n) => bottom + scale.step * n,
  );
  const tickLabels = ticks.map((t) => String(Number((t / unit).toFixed(3))));
  const digits = Math.max(...tickLabels.map((s) => s.length));
  const plot = Math.max(180, width, points.length * 38);
  const step = plot / points.length;
  const x = (i: number) => step * (i + 0.5);
  const y = (value: number) => 164 - ((value - bottom) / (top - bottom)) * 136;
  const bar = Math.min(44, step * 0.58);
  const every = Math.ceil(64 / step);

  useLayoutEffect(() => {
    const el = viewport.current;
    if (!el) return;
    const measure = () => {
      if (el.clientWidth) setWidth(el.clientWidth);
    };
    measure();
    const resize = new ResizeObserver(measure);
    resize.observe(el);
    return () => resize.disconnect();
  }, []);
  useLayoutEffect(() => {
    const el = viewport.current;
    if (el) el.scrollLeft = scroll.left ?? el.scrollWidth;
  }, [width, points.length, scroll]);
  return (
    <>
      <div className="chart-reading" aria-live="polite">
        <strong className="text-lg text-foreground">{display(active)}</strong>
        <span>{active.date.split(".")[0]}</span>
        {money && !active.unknown && <span>· {active.count} 笔</span>}
      </div>
      <div className="flex text-xs text-muted-foreground select-none tabular-nums">
        <svg
          style={{ width: `max(48px, ${digits}ch + 12px)` }}
          height={198}
          className="shrink-0"
          aria-hidden="true"
        >
          <text x="100%" dx={-8} y={14} textAnchor="end" fill="currentColor">
            {label}
          </text>
          {ticks.map((t, i) => (
            <text key={t} x="100%" dx={-8} y={y(t) + 4} textAnchor="end" fill="currentColor">
              {tickLabels[i]}
            </text>
          ))}
        </svg>
        <div
          ref={viewport}
          onScroll={(e) => {
            scroll.left = e.currentTarget.scrollLeft;
          }}
          className="min-w-0 flex-1 overflow-x-auto overscroll-x-contain"
        >
          <svg
            width={plot}
            height={198}
            role="group"
            aria-label={money ? "每月缴费金额" : "每笔结算流量"}
            className="block"
          >
            {ticks.map((t) => (
              <line
                key={t}
                x1={0}
                x2={plot}
                y1={y(t)}
                y2={y(t)}
                stroke="currentColor"
                opacity={t ? 0.18 : 0.5}
                strokeDasharray={t ? "3 4" : undefined}
              />
            ))}
            {line &&
              points
                .slice(1)
                .map(
                  (p, i) =>
                    !p.break &&
                    !p.unknown &&
                    !points[i].unknown &&
                    (!money || adjacentMonths(points[i].date, p.date)) && (
                      <line
                        key={p.key}
                        x1={x(i)}
                        y1={y(points[i].value)}
                        x2={x(i + 1)}
                        y2={y(p.value)}
                        className="stroke-teal-600 dark:stroke-teal-400"
                        strokeWidth={2.5}
                      />
                    ),
                )}
            {points.map((p, i) => {
              const selected = p.key === active.key;
              const name = p.date + "，" + display(p) + (money && !p.unknown ? "，" + p.count + " 笔" : "");
              return (
                <g
                  key={p.key}
                  tabIndex={selected ? 0 : -1}
                  role="button"
                  aria-pressed={selected}
                  aria-label={name}
                  className="cursor-pointer outline-none focus-visible:stroke-foreground"
                  onMouseEnter={() => setKey(p.key)}
                  onClick={() => {
                    setKey(p.key);
                    onPick(p);
                  }}
                  onFocus={() => setKey(p.key)}
                  onKeyDown={(e) => {
                    if (e.key === "Enter" || e.key === " ") {
                      e.preventDefault();
                      onPick(p);
                      return;
                    }
                    const next =
                      e.key === "ArrowLeft"
                        ? e.currentTarget.previousElementSibling
                        : e.key === "ArrowRight"
                          ? e.currentTarget.nextElementSibling
                          : null;
                    if (next?.getAttribute("role") === "button") {
                      e.preventDefault();
                      (next as SVGGElement).focus();
                      next.scrollIntoView({ block: "nearest", inline: "nearest" });
                    }
                  }}
                >
                  <rect
                    x={x(i) - step / 2}
                    width={step}
                    y={17}
                    height={173}
                    rx={5}
                    className={selected ? "fill-teal-500/10" : "fill-transparent"}
                  />
                  {p.unknown || (!line && p.value === 0) ? null : line ? (
                    <circle
                      cx={x(i)}
                      cy={y(p.value)}
                      r={selected ? 5 : 3.5}
                      className="fill-teal-600 dark:fill-teal-400 stroke-card"
                      strokeWidth={1.5}
                    />
                  ) : (
                    <rect
                      x={x(i) - bar / 2}
                      width={bar}
                      y={Math.min(y(0), y(p.value))}
                      height={Math.max(1, Math.abs(y(0) - y(p.value)))}
                      rx={4}
                      className={selected ? "fill-teal-700 dark:fill-teal-300" : "fill-teal-500/70"}
                    />
                  )}
                  {i % every === 0 && (
                    <text
                      x={x(i)}
                      y={184}
                      textAnchor="middle"
                      fill="currentColor"
                      stroke="none"
                    >
                      {money ? Number(p.date.slice(5, 7)) + "月" : p.date.slice(2, 7)}
                    </text>
                  )}
                </g>
              );
            })}
          </svg>
        </div>
      </div>
    </>
  );
}

function byteAxis(points: Point[]) {
  const { unit, label, tick, top } = chartScale(points.map((p) => ({ traffic_bytes: p.value })));
  return { unit, label, bottom: 0, step: tick * unit, top };
}
