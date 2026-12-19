import { useEffect, useMemo, useRef, useState } from "react";
import {
  Download,
  FolderOpen,
  Pause,
  Play,
  ScrollText,
  Search,
  Trash2,
} from "lucide-react";
import type { LogLevel, LogSnapshot } from "../lib/api";
import { formatFileSize } from "../lib/utils";
import { Badge, Button, Card, Input, Select } from "./ui";

const LEVEL_STYLES: Record<LogLevel, string> = {
  debug: "bg-zinc-500/15 text-zinc-500 dark:text-zinc-400",
  info: "bg-sky-500/15 text-sky-600 dark:text-sky-400",
  warn: "bg-amber-500/15 text-amber-600 dark:text-amber-400",
  error: "bg-red-500/15 text-red-600 dark:text-red-400",
};

export function LogsView({
  snapshot,
  canOpenPaths,
  onToggleRecording,
  onChangeLevel,
  onClear,
  onOpenLogDir,
}: {
  snapshot: LogSnapshot | null;
  canOpenPaths: boolean;
  onToggleRecording: (enabled: boolean) => void;
  onChangeLevel: (level: LogLevel) => void;
  onClear: () => void;
  onOpenLogDir: () => void;
}) {
  const [sourceFilter, setSourceFilter] = useState<string>("all");
  const [query, setQuery] = useState("");
  const [autoScroll, setAutoScroll] = useState(true);
  const streamRef = useRef<HTMLDivElement | null>(null);

  const entries = snapshot?.entries ?? [];
  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    return entries.filter((e) => {
      if (sourceFilter !== "all" && e.source !== sourceFilter) return false;
      if (q && !e.message.toLowerCase().includes(q) && !e.source.toLowerCase().includes(q)) {
        return false;
      }
      return true;
    });
  }, [entries, sourceFilter, query]);

  // At the 500-entry limit new records replace old ones without changing the count.
  const lastId = filtered.at(-1)?.id;
  useEffect(() => {
    const stream = streamRef.current;
    if (!autoScroll || !stream || lastId === undefined) return;
    // Scroll only this pane. scrollIntoView also moves the page hosting the demo.
    stream.scrollTo({
      top: stream.scrollHeight,
      behavior: window.matchMedia("(prefers-reduced-motion: reduce)").matches ? "instant" : "smooth",
    });
  }, [filtered.length, lastId, autoScroll]);

  const recording = Boolean(snapshot?.recording);
  const level: LogLevel = snapshot?.level ?? "info";

  return (
    <Card className="p-5 flex flex-col gap-4 h-[calc(100vh-5.5rem)] min-h-[420px]">
      <div className="flex flex-wrap items-center justify-between gap-2 shrink-0">
        <div className="space-y-0.5 min-w-0">
          <div className="flex flex-wrap items-center gap-2">
            <ScrollText className="h-4 w-4 text-muted-foreground" />
            <h2 className="text-base font-semibold">运行日志（已脱敏）</h2>
            <Badge tone={recording ? "success" : "neutral"}>
              {recording ? "磁盘记录中" : "仅内存缓冲"}
            </Badge>
            {snapshot && snapshot.file_size_bytes > 0 && (
              <span className="text-meta tabular-nums text-muted-foreground">
                {formatFileSize(snapshot.file_size_bytes)}
              </span>
            )}
          </div>
          <p className="text-note text-muted-foreground">
            内存保留最近 500 条；手动开启磁盘记录后自动按 5 MB × 3 轮转，严禁记录密码/验证码/Ticket
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-1.5">
          <Button
            size="sm"
            variant={recording ? "destructive" : "primary"}
            onClick={() => onToggleRecording(!recording)}
          >
            {recording ? (
              <>
                <Pause className="h-3.5 w-3.5" />
                暂停记录
              </>
            ) : (
              <>
                <Play className="h-3.5 w-3.5" />
                开启磁盘记录
              </>
            )}
          </Button>
          {canOpenPaths && (
            <Button size="sm" variant="outline" onClick={onOpenLogDir}>
              <FolderOpen className="h-3.5 w-3.5" />
              日志目录
            </Button>
          )}
          <a
            href="/api/v1/logs/download"
            download="ipgw-meta.log"
            className="inline-flex h-8 items-center gap-1.5 rounded-lg border border-border bg-card px-3 text-xs font-medium text-foreground hover:bg-muted transition-colors"
          >
            <Download className="h-3.5 w-3.5" />
            导出
          </a>
          <Button size="sm" variant="ghost" onClick={onClear} title="清空内存视图">
            <Trash2 className="h-3.5 w-3.5" />
          </Button>
        </div>
      </div>

      {/* Filters bar */}
      <div className="flex flex-wrap items-center gap-2 shrink-0 text-xs">
        <div className="w-24 shrink-0">
          <Select
            value={level}
            onValueChange={(v) => onChangeLevel(v as LogLevel)}
            className="w-full h-8"
            options={[
              { value: "debug", label: "Debug" },
              { value: "info", label: "Info" },
              { value: "warn", label: "Warn" },
              { value: "error", label: "Error" },
            ]}
          />
        </div>
        <div className="w-28 shrink-0">
          <Select
            value={sourceFilter}
            onValueChange={setSourceFilter}
            className="w-full h-8"
            options={[
              { value: "all", label: "全部来源" },
              { value: "core", label: "core（认证）" },
              { value: "reconnect", label: "reconnect（重连）" },
              { value: "webui", label: "webui（服务）" },
              { value: "desktop", label: "desktop（桌面）" },
            ]}
          />
        </div>
        <div className="relative flex-1 min-w-32">
          <Search className="h-3.5 w-3.5 text-muted-foreground absolute left-2.5 top-1/2 -translate-y-1/2 pointer-events-none" />
          <Input
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="过滤日志关键词…"
            className="h-8 pl-8 text-xs"
          />
        </div>
        <Button
          size="sm"
          variant={autoScroll ? "secondary" : "ghost"}
          onClick={() => setAutoScroll((v) => !v)}
        >
          {autoScroll ? "自动滚底：开" : "自动滚底：关"}
        </Button>
      </div>

      {/* Log stream (single-line horizontal scroll, no wrapping) */}
      <div
        ref={streamRef}
        role="region"
        aria-label="日志列表"
        data-no-tab-swipe
        className="flex-1 overflow-x-auto overflow-y-auto rounded-lg border border-border bg-muted/30 p-3 text-note"
      >
        {filtered.length === 0 ? (
          <div className="h-full flex items-center justify-center text-muted-foreground text-xs">
            暂无符合条件的日志记录
          </div>
        ) : (
          <div className="w-max min-w-full space-y-1">
            {filtered.map((entry) => (
              <div
                key={entry.id}
                className="flex items-center gap-2 rounded px-1.5 py-0.5 hover:bg-muted/60 whitespace-nowrap"
              >
                <span className="text-muted-foreground shrink-0 select-none tabular-nums">
                  {new Date(entry.timestamp).toLocaleTimeString()}
                </span>
                <span
                  className={`rounded px-1.5 py-0 text-[0.6875rem]/4 font-semibold uppercase shrink-0 ${
                    LEVEL_STYLES[entry.level] ?? LEVEL_STYLES.info
                  }`}
                >
                  {entry.level}
                </span>
                <span className="text-muted-foreground shrink-0">[{entry.source}]</span>
                <span className="text-foreground whitespace-nowrap">{entry.message}</span>
              </div>
            ))}
          </div>
        )}
      </div>
    </Card>
  );
}
