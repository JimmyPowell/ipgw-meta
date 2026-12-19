import { ExportCSV, HistoryPager } from "./HistoryControls";
import { retentionLabel, type Details, type Memory, type ViewState } from "../lib/historyView";
import { useEffect, useLayoutEffect, useMemo, useState } from "react";
import { RotateCcw, X } from "lucide-react";
import {
  categories,
  postHistory,
  type Account,
  type HistoryRow,
  type Filter,
  type Stats,
  type Vault,
  type Point,
} from "../lib/vault";
import { campusDay, campusTime } from "../lib/history";
import { formatMoney, formatBytes, formatDuration } from "../lib/utils";
import { paymentMonths } from "../lib/trends";
import { TrafficHeatmap } from "./TrafficHeatmap";
import { SeriesChart } from "./SeriesChart";
import { DisclosureChevron, Select } from "./ui";
import { Help } from "./Overlays";
import { DatePicker } from "./DatePicker";
const titles = { usage: "上网流量", bills: "结算流量", recharges: "每月缴费" };
const amount = (n?: number) => (n == null ? "—" : formatMoney({ currency: "CNY", minor_units: n }));
const errorText = (e: unknown) => (e instanceof Error ? e.message : "操作失败，请重试");
const shortTime = (s?: string) => s?.split(".")[0].replace("T", " ") ?? "—";
const duration = (r: HistoryRow) => (r.source === "gateway" ? "—" : formatDuration(r.seconds ?? 0));
const header = "flex flex-wrap items-center gap-2";
export function HistoryView({
  pull,
  x,
  vault,
  view,
  change,
  memory,
}: {
  vault: Vault;
  view: ViewState;
  change: (v: ViewState) => void;
  x: Account;
  memory?: Memory;
  pull?: () => void;
}) {
  const { kind, mode } = view;
  const usage = kind === "usage",
    money = kind === "recharges",
    displayYear = usage || money;
  const currentYear = Number(campusDay(new Date()).slice(0, 4));
  const cached = memory?.[kind];
  const [year, setYear] = useState(cached?.year ?? currentYear);
  const [source, setSource] = useState(cached?.source ?? (usage ? "combined" : ""));
  const [stats, setStats] = useState<Stats | undefined>(cached?.stats);
  const [filter, set] = useState<Filter>(cached?.filter ?? { kind, page: 1, size: 10 });
  const [details, setDetails] = useState<Details | undefined>(cached?.details);
  const [error, setError] = useState("");
  const [chartError, setChartError] = useState("");
  const [search, setSearch] = useState(cached?.search ?? "");
  const [scroll, setScroll] = useState<{ left?: number }>(cached?.scroll ?? {});
  const [focus, setFocus] = useState({ date: "", revision: 0 });
  const collapsed = view.collapsed[kind],
    line = Boolean(view.line[kind]);
  const update = (f: Partial<Filter>) => {
    set((prev) => ({ ...prev, page: 1, ...f }));
    setError("");
  };
  useLayoutEffect(() => {
    if (memory) memory[kind] = { year, source, stats, filter, search, details, scroll };
  }, [memory, kind, year, source, stats, filter, search, details, scroll]);
  // Consume a deep link once, even if this page was already mounted. Subsequent
  // tab changes should restore the user's own filters from page memory.
  useLayoutEffect(() => {
    if (!usage || !view.usageFocus) return;
    const { date, from, to } = view.usageFocus;
    const nextYear = Number(date.slice(0, 4));
    if (nextYear !== year || source !== "combined") setStats(undefined);
    setYear(nextYear);
    setSource("combined");
    setSearch("");
    setDetails(undefined);
    set({ kind, page: 1, size: filter.size, from, to });
    setScroll({});
    setFocus(prev => ({ date, revision: prev.revision + 1 }));
    change({ ...view, usageFocus: undefined });
  }, [view, change, kind, usage, year, source, filter.size]);
  useEffect(() => {
    if (collapsed) return;
    let live = true;
    setChartError("");
    postHistory<Stats>("statistics", x, {
      filter: { kind, source, ...(displayYear ? { from: year + "-01-01", to: year + "-12-31" } : {}) },
    })
      .then((data) => {
        if (!live) return;
        if (source === "estimates" && !data.points.length) {
          setSource("combined");
          setStats(undefined);
          return;
        }
        setStats(data);
      })
      .catch((e) => {
        if (live) setChartError(errorText(e));
      });
    return () => {
      live = false;
    };
  }, [x.id, kind, source, year, vault.epoch, collapsed, displayYear]);
  useEffect(() => {
    let live = true;
    setError("");
    const timer = window.setTimeout(
      () => {
        postHistory<Details>("records", x, { filter })
          .then((data) => {
            if (!live) return;
            if (!data.records.length && (filter.page ?? 1) > 1) {
              update({ page: 1 });
              return;
            }
            setDetails(data);
          })
          .catch((e) => {
            if (live) setError(errorText(e));
          });
      },
      filter.search ? 120 : 0,
    );
    return () => {
      live = false;
      window.clearTimeout(timer);
    };
  }, [x.id, filter, vault.epoch]);
  const points = useMemo(
    () =>
      !stats
        ? []
        : money
          ? paymentMonths(year, stats.points, stats.coverage)
          : [...stats.points].sort((a, b) => a.date.localeCompare(b.date)),
    [stats, year, money],
  );
  const partial = details?.coverage?.complete === false;
  const page = filter.page ?? 1,
    pages = Math.max(1, Math.ceil((details?.total ?? 0) / (filter.size ?? 10)));
  const pickPoint = (p: Point) => {
    const d = p.date.length === 7 ? p.date + "-01" : p.date.slice(0, 10);
    update({
      from: d,
      to: money ? new Date(Date.UTC(year, Number(p.date.slice(-2)), 0)).toISOString().slice(0, 10) : d,
    });
  };
  const official = stats?.sources?.filter((v) => v.source === "official") ?? [];
  const estimates = stats?.sources?.some((v) => v.source === "package" || v.source === "gateway");
  const options = [
    { value: "combined", label: "综合" },
    { value: "official", label: "官方统计" },
    { value: "usage", label: "明细小计" },
  ];
  if (estimates || source === "estimates") options.push({ value: "estimates", label: "快照估算" });
  const clear = () => {
    setSearch("");
    update({ from: "", to: "", search: "" });
  };
  return (
    <>
      <div className="v-panel min-w-0" data-no-tab-swipe="" aria-label={titles[kind]}>
        <div className="chart-head" data-collapsed={!!collapsed}>
          <div className="flex items-center gap-2">
            <button
              className="inline-flex items-center gap-1 font-semibold text-sm"
              aria-expanded={!collapsed}
              onClick={() => change({ ...view, collapsed: { ...view.collapsed, [kind]: !collapsed } })}
            >
              <DisclosureChevron />
              {titles[kind]}
            </button>
            {usage && (
              <Select
                ariaLabel="数据来源"
                className="w-28"
                value={source}
                onValueChange={setSource}
                options={options}
              />
            )}
            <Help info label="图表说明">
              {usage
                ? "每天优先采用官方统计，缺日时依次取下线日明细、套餐和网关估算。月累计每月 1 日重置，缺日后留空。"
                : money
                  ? "按校园自然月汇总，保留金额正负号。未覆盖的月份留空。"
                  : "每笔按结算日期展示，同月可有多笔。"}
              {official.length > 0 && (
                <div>
                  官方统计 {official[0].date} 至 {official.at(-1)?.date} · {official.length} 天
                </div>
              )}
              {usage && !estimates && <div>同日同来源至少两次有效采样才可估算。</div>}
              {stats?.coverage && (
                <div>
                  最近同步 {campusTime(new Date(stats.coverage.updated * 1000))} ·{" "}
                  {stats.coverage.complete ? "已到官网末页" : "部分记录"}
                </div>
              )}
              {Boolean(stats?.skipped) && <div>{stats?.skipped} 笔未纳入</div>}
            </Help>
          </div>
          {!collapsed && (
            <div className="flex gap-2 items-center justify-between">
              {displayYear && (
                <Select
                  ariaLabel="年份"
                  value={String(year)}
                  onValueChange={(v) => {
                    setYear(+v);
                    setFocus({ date: "", revision: 0 });
                    setStats(undefined);
                    setScroll({});
                    setSource(usage ? "combined" : "");
                    update({ from: "", to: "" });
                  }}
                  options={Array.from({ length: currentYear - 1999 }, (_, i) => ({
                    value: String(currentYear - i),
                    label: currentYear - i + " 年",
                  }))}
                />
              )}
              <div className="v-switch">
                {usage
                  ? (["day", "week", "cumulative"] as const).map((m) => (
                      <button key={m} aria-pressed={mode === m} onClick={() => change({ ...view, mode: m })}>
                        {{ day: "日", week: "周", cumulative: "月累计" }[m]}
                      </button>
                    ))
                  : ["柱状图", "折线图"].map((t, i) => (
                      <button
                        key={t}
                        aria-pressed={line === Boolean(i)}
                        onClick={() => change({ ...view, line: { ...view.line, [kind]: Boolean(i) } })}
                      >
                        {t}
                      </button>
                    ))}
              </div>
            </div>
          )}
        </div>
        {!collapsed && (
          <div className="chart-slot" aria-busy={!stats && !chartError}>
            {chartError && (
              <div role="alert" className="chart-alert">
                {chartError} <button onClick={vault.reload}>重试</button>
              </div>
            )}
            {!stats ? (
              !chartError && <div className="chart-skeleton" role="status" aria-label="正在读取图表" />
            ) : usage ? (
              <TrafficHeatmap
                key={year + "-" + focus.revision}
                initialDate={focus.date}
                points={stats.points}
                year={year}
                mode={mode}
                scroll={scroll}
                onChoose={(from, to) => update({ from, to })}
              />
            ) : points.length ? (
              <SeriesChart
                key={year}
                points={points}
                money={money}
                line={line}
                onPick={pickPoint}
                scroll={scroll}
              />
            ) : (
              <div className="m-auto text-muted-foreground">暂无记录</div>
            )}
          </div>
        )}
      </div>
      <div className="history-tools">
        <strong>
          {categories[kind]}{" "}
          <span className="font-normal text-muted-foreground tabular-nums">
            {details ? "当前显示 " + details.total + " 条" : "—"}
          </span>
          <span className="history-coverage">
            {details && (
              <Help info label={partial ? "部分记录" : "显示范围"} trigger={partial ? "部分记录" : undefined}>
                <p>{categories[kind]} · {retentionLabel(vault.storage === "temporary" ? undefined : x.policy.months[kind])}</p>
                <p>{filter.from || filter.to || filter.search ? "已按当前条件筛选" : "未附加筛选"}，共 {details.total} 条。</p>
                {partial && <p>尚未拉到末页。刷新近期记录每类最多 5 页。</p>}
                {details.coverage?.from && details.coverage.to && (
                  <p>
                    {details.coverage.from} 至 {details.coverage.to}
                  </p>
                )}
                {details.coverage && <p>最近查询 {campusTime(new Date(details.coverage.updated * 1000))}</p>}
                {partial && (
                  <button className="v-btn mt-2" disabled={!pull} onClick={pull}>
                    拉取全部历史
                  </button>
                )}
              </Help>
            )}
          </span>
        </strong>
        <div className="history-search">
          <input
            type="text"
            aria-label={usage ? "查找 IP" : "查找编号"}
            placeholder={usage ? "查找 IP" : "查找编号"}
            value={search}
            onChange={(e) => {
              setSearch(e.target.value);
              update({ search: e.target.value.trim() });
            }}
          />
          {search && (
            <button
              aria-label="清空搜索"
              onClick={() => {
                setSearch("");
                update({ search: "" });
              }}
            >
              <X size={14} />
            </button>
          )}
        </div>
        <DatePicker from={filter.from} to={filter.to} apply={(from, to) => update({ from, to })} />
        <button
          className="v-btn"
          aria-label="重置筛选"
          disabled={!filter.from && !filter.to && !search}
          onClick={clear}
        >
          <RotateCcw size={15} />
        </button>
        <ExportCSV x={x} filter={filter} />
      </div>
      {error && (
        <div role="alert">
          {error} <button onClick={vault.reload}>重试</button>
        </div>
      )}
      <div className="sm:hidden space-y-2">
        <Select
          ariaLabel="排序"
          value={(filter.sort ?? "stamp") + (filter.asc ? "+" : "-")}
          onValueChange={(v) => update({ sort: v.slice(0, -1), asc: v.endsWith("+") })}
          options={["时间从新到旧", "时间从旧到新", "数值从高到低", "数值从低到高"].map((label, i) => ({
            label,
            value: ["stamp-", "stamp+", "value-", "value+"][i],
          }))}
        />
        {details?.records.map((r) => (
          <article className="border-b border-border py-2 space-y-1 tabular-nums" key={r.key}>
            <div className={header + " justify-between"}>
              <span>
                {shortTime(r.at)}
                {r.imported && " · 导入"}
              </span>
              <strong>{money ? amount(r.value) : formatBytes(r.value)}</strong>
            </div>
            <div className={header + " text-muted-foreground justify-between"}>
              {usage ? (
                <>
                  <span>{r.ip}</span>
                  <span>{duration(r)}</span>
                </>
              ) : (
                <span className="break-all">{r.number}</span>
              )}
              {kind === "bills" && (
                <span>
                  {amount(r.cost)} · {duration(r)}
                </span>
              )}
            </div>
            {usage && <div className="text-muted-foreground">上线 {shortTime(r.start)}</div>}
          </article>
        ))}
      </div>
      <div className="hidden sm:block overflow-x-auto overscroll-x-contain" data-no-tab-swipe="">
        <table className="w-full text-left whitespace-nowrap tabular-nums">
          <thead>
            <tr>
              <th>{usage ? "上线时间" : "编号"}</th>
              <th>
                <button
                  onClick={() => update({ sort: "stamp", asc: filter.sort === "value" ? false : !filter.asc })}
                >
                  {usage ? "下线时间" : money ? "缴费时间" : "结算日期"}{" "}
                  {filter.sort !== "value" ? (filter.asc ? "↑" : "↓") : "↕"}
                </button>
              </th>
              {usage && <th>IP 地址</th>}
              <th>
                <button
                  onClick={() => update({ sort: "value", asc: filter.sort === "value" ? !filter.asc : false })}
                >
                  {money ? "缴费金额" : "流量"} {filter.sort === "value" ? (filter.asc ? "↑" : "↓") : "↕"}
                </button>
              </th>
              {!money && <th>时长</th>}
              {kind === "bills" && <th>费用</th>}
            </tr>
          </thead>
          <tbody>
            {details?.records.map((r) => (
              <tr key={r.key}>
                <td>
                  {usage ? shortTime(r.start) : r.number}
                  {r.imported && " · 导入"}
                </td>
                <td>{shortTime(r.at)}</td>
                {usage && <td className="font-mono">{r.ip}</td>}
                <td>{money ? amount(r.value) : formatBytes(r.value)}</td>
                {!money && <td>{duration(r)}</td>}
                {kind === "bills" && <td>{amount(r.cost)}</td>}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {!details?.records.length && (
        <p className="text-muted-foreground text-center">
          {!details
            ? "读取中…"
            : filter.from || filter.to || search
              ? "没有符合筛选的记录"
              : "暂无记录，可选择「刷新近期记录」或「拉取全部历史」"}
        </p>
      )}
      <div className={header + " justify-end"}>
        <Select
          className="mr-auto max-sm:px-2"
          ariaLabel="每页显示"
          value={String(filter.size)}
          onValueChange={(v) => update({ size: +v })}
          options={[10, 20, 50, 100].map((v) => ({ value: String(v), label: v + " 条 / 页" }))}
        />
        <HistoryPager page={page} pages={pages} onChange={(page) => update({ page })} />
      </div>
    </>
  );
}
