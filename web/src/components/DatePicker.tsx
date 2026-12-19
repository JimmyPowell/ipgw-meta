import { useState } from "react";
import { CalendarDays, ChevronLeft, ChevronRight } from "lucide-react";
import { Menu } from "./Overlays";
import { Button } from "./ui";
import { campusDay } from "../lib/history";
import { calendarPage, ranges, moveMonth, rangeName, weekdays } from "../lib/dates";

type Range = { from?: string; to?: string; apply: (from: string, to: string) => void };
export function DatePicker({ from = "", to = "", apply }: Range) {
  const name = rangeName(from, to);
  return (
    <Menu
      fitViewport
      label={"日期范围 " + (from || to ? from + " 至 " + to : name)}
      className="v-btn date-choice"
      button={
        <>
          <CalendarDays size={15} />
          <span className="truncate">{name}</span>
        </>
      }
    >
      {(close) => (
        <Calendar
          from={from}
          to={to}
          apply={(a, b) => {
            apply(a, b);
            close();
          }}
          cancel={close}
        />
      )}
    </Menu>
  );
}

function Calendar({ from = "", to = "", apply, cancel }: Range & { cancel: () => void }) {
  const today = campusDay(new Date());
  const [month, go] = useState((from || to || today).slice(0, 7));
  const [months, zoom] = useState(false);
  const [[a, b], select] = useState([from, to]);
  const [end, pickEnd] = useState(false);
  const setDay = (d: string) => {
    if (!end) {
      select([d, ""]);
      pickEnd(true);
    } else {
      select(d < a ? [d, a] : [a, d]);
      pickEnd(false);
    }
  };
  return (
    <div className="ip-calendar">
      <div className="ip-calendar-body space-y-1">
        <div role="group" aria-label="快捷日期范围" className="flex flex-wrap gap-0.5 border-b border-border pb-1.5">
          {ranges(today).map(([name, start, last]) => (
            <button
              key={name}
              className="flex-auto whitespace-nowrap px-1 text-xs"
              aria-pressed={start === a && b === last}
              onClick={() => {
                select([start, last]);
                pickEnd(false);
                go((last || today).slice(0, 7));
                zoom(false);
              }}
            >
              {name}
            </button>
          ))}
        </div>
        <div className="grid grid-cols-2 gap-2">
          {["开始日期", "结束日期"].map((v, i) => (
            <button
              key={v}
              className={"border px-2 py-1 text-left " + (end === !!i ? "border-primary" : "border-border")}
              disabled={i === 1 && !a}
              onClick={() => {
                pickEnd(!!i);
                go(((i ? b : a) || a || today).slice(0, 7));
                zoom(false);
              }}
            >
              <span className="block text-xs text-muted-foreground">{v}</span>
              {(i ? b : a)?.replaceAll("-", "/") || "不限"}
            </button>
          ))}
        </div>
        <div className="flex items-center justify-between">
          <button
            aria-label={months ? "上一年" : "上个月"}
            className="px-2"
            onClick={() => go(moveMonth(month, months ? -12 : -1))}
          >
            <ChevronLeft size={16} />
          </button>
          <button className="font-medium px-2" onClick={() => zoom(!months)}>
            {month.slice(0, 4)}年{!months && Number(month.slice(5)) + "月"}
          </button>
          <button
            aria-label={months ? "下一年" : "下个月"}
            className="px-2"
            onClick={() => go(moveMonth(month, months ? 12 : 1))}
          >
            <ChevronRight size={16} />
          </button>
        </div>
        {months ? (
          <div className="grid grid-cols-3 gap-1">
            {Array.from({ length: 12 }, (_, i) => (
              <button
                key={i}
                aria-pressed={Number(month.slice(5)) === i + 1}
                onClick={() => {
                  go(month.slice(0, 5) + String(i + 1).padStart(2, "0"));
                  zoom(false);
                }}
              >
                {i + 1}月
              </button>
            ))}
          </div>
        ) : (
          <div className="grid grid-cols-7 text-center tabular-nums gap-y-0.5">
            {weekdays.map((d) => (
              <span key={d} className="text-muted-foreground py-0.5">
                {d}
              </span>
            ))}
            {calendarPage(month).map((d) => (
              <button
                key={d}
                aria-label={d}
                className={d.startsWith(month) || d === a || d === b ? "" : "text-muted-foreground"}
                aria-pressed={d === a || d === b}
                data-between={d > a && d < b}
                onClick={() => setDay(d)}
              >
                {Number(d.slice(-2))}
              </button>
            ))}
          </div>
        )}
      </div>
      <div className="mx-2.5 flex shrink-0 justify-end gap-2 border-t border-border pt-1.5 pb-2">
        <Button size="sm" variant="ghost" onClick={cancel}>
          取消
        </Button>
        <Button size="sm" onClick={() => apply(a, b || a)}>
          确定
        </Button>
      </div>
    </div>
  );
}
