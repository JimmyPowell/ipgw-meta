import { useState } from "react";
import { Download } from "lucide-react";
import { download, type Account, type Filter } from "../lib/vault";
import { Menu, Sheet } from "./Overlays";
const errorText = (e: unknown) => (e instanceof Error ? e.message : "操作失败，请重试");
export function ExportCSV({ x, filter }: { x: Account; filter: Filter }) {
  const [error, setError] = useState("");
  return (
    <>
      <Menu
        label="导出 CSV"
        button={
          <>
            <Download size={14} />
            <span className="csv-label">CSV</span>
          </>
        }
      >
        {(close) => (
          <>
            {["redacted", "csv"].map((a) => (
              <button
                key={a}
                onClick={() => {
                  close();
                  void download(x, a, filter).catch((e) => setError(errorText(e)));
                }}
              >
                {a === "redacted" ? "隐藏 IP 和编号" : "含完整信息"}
              </button>
            ))}
          </>
        )}
      </Menu>
      {error && (
        <Sheet title="导出失败" close={() => setError("")}>
          {error}
        </Sheet>
      )}
    </>
  );
}
type PagerProps = { page: number; pages: number; onChange: (page: number) => void };

export function HistoryPager({ page, pages, onChange }: PagerProps) {
  // Reserve both sides of "999 / 999" even when filtering reduces the total.
  const digits = Math.max(3, String(pages).length);
  return (
    <div className="flex shrink-0 items-center gap-1 sm:gap-2">
      <button type="button" className="v-btn" disabled={page <= 1} onClick={() => onChange(page - 1)}>
        上一页
      </button>
      <span className="text-center tabular-nums whitespace-nowrap" style={{ minWidth: digits * 2 + 3 + "ch" }}>
        {page} / {pages}
      </span>
      <button type="button" className="v-btn" disabled={page >= pages} onClick={() => onChange(page + 1)}>
        下一页
      </button>
    </div>
  );
}
