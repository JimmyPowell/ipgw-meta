import type { Filter, HistoryRow, Kind, Stats } from "./vault";
import type { CalendarMode } from "./trends";
export function retentionLabel(months?: number) {
  return months == null ? "仅本窗口" : months === 0 ? "永久保存" : `最近 ${months} 个自然月（含本月）`;
}

export type Details = { records: HistoryRow[]; total: number; coverage?: Stats["coverage"] };
type PageMemory = {
  filter: Filter;
  search: string;
  year: number;
  source: string;
  stats?: Stats;
  details?: Details;
  scroll: { left?: number };
};
export type Memory = Partial<Record<Kind, PageMemory>>;
export type ViewState = {
  kind: Kind;
  mode: CalendarMode;
  usageFocus?: { date: string; from: string; to: string };
  line: Partial<Record<Kind, boolean>>;
  collapsed: Partial<Record<Kind, boolean>>;
};
export const initialView: ViewState = { kind: "usage", mode: "day", line: {}, collapsed: {} };
