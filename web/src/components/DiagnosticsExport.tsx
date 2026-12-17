import { useEffect, useRef, useState } from "react";
import { Copy } from "lucide-react";
import { api } from "../lib/api";
import { copyDiagnostics } from "../lib/clipboard";
import { Button } from "./ui";

type DiagnosticsState =
  | { status: "idle" | "copying" }
  | { status: "available" | "viewing"; text: string };

export function DiagnosticsExport({
  notify,
}: {
  notify: (tone: "info" | "error", text: string) => void;
}) {
  const [diagnostics, setDiagnostics] = useState<DiagnosticsState>({ status: "idle" });
  const requestRef = useRef<ReturnType<typeof copyDiagnostics> | null>(null);
  const copyButtonRef = useRef<HTMLButtonElement>(null);
  const dialogRef = useRef<HTMLDialogElement>(null);
  const textRef = useRef<HTMLTextAreaElement>(null);

  useEffect(() => {
    return () => {
      requestRef.current = null;
    };
  }, []);

  useEffect(() => {
    if (diagnostics.status !== "viewing") return;
    const dialog = dialogRef.current;
    if (dialog && !dialog.open) dialog.showModal();
    textRef.current?.focus();
    textRef.current?.select();
  }, [diagnostics.status]);

  const handleCopy = async () => {
    if (requestRef.current) return;
    setDiagnostics({ status: "copying" });
    const request = copyDiagnostics(api.getDiagnostics);
    requestRef.current = request;
    try {
      const result = await request;
      if (requestRef.current !== request) return;
      if (result.copied) {
        setDiagnostics({ status: "idle" });
        notify("info", "已复制脱敏诊断信息");
      } else {
        setDiagnostics({ status: "available", text: result.text });
        notify("error", "无法写入剪贴板，可查看诊断信息并手动复制");
      }
    } catch {
      if (requestRef.current !== request) return;
      setDiagnostics({ status: "idle" });
      notify("error", "获取脱敏诊断信息失败，请重试");
    } finally {
      if (requestRef.current === request) requestRef.current = null;
    }
  };

  const copying = diagnostics.status === "copying";

  return (
    <div className="flex flex-wrap items-center justify-between gap-2 px-5 py-3.5">
      <div>
        <div className="font-medium">导出脱敏诊断信息</div>
        <div className="text-meta text-muted-foreground">
          一键复制版本、运行环境、自动重连状态与最近 30 条脱敏日志用于反馈问题
        </div>
      </div>
      <div className="flex flex-wrap gap-2">
        <Button
          ref={copyButtonRef}
          size="sm"
          variant="outline"
          disabled={copying}
          onClick={() => void handleCopy()}
        >
          <Copy className="h-3.5 w-3.5" />
          {copying ? "复制中…" : "复制诊断信息"}
        </Button>
        {diagnostics.status === "available" && (
          <Button
            size="sm"
            variant="outline"
            onClick={() => setDiagnostics({ status: "viewing", text: diagnostics.text })}
          >
            查看诊断信息
          </Button>
        )}
      </div>
      {diagnostics.status === "viewing" && (
        <dialog
          ref={dialogRef}
          aria-labelledby="diagnostics-preview-title"
          aria-describedby="diagnostics-preview-instructions"
          className="m-auto w-[calc(100%-2rem)] max-w-lg rounded-xl border border-border bg-card p-5 text-card-foreground shadow-lg backdrop:bg-black/50"
          onClose={() => {
            setDiagnostics({ status: "idle" });
            copyButtonRef.current?.focus();
          }}
        >
          <div className="space-y-3">
            <h3 id="diagnostics-preview-title" className="text-sm font-semibold">脱敏诊断信息</h3>
            <p id="diagnostics-preview-instructions" className="text-xs text-muted-foreground">
              按 ⌘C / Ctrl+C 复制，或长按文本后选择复制。
            </p>
            <textarea
              ref={textRef}
              aria-labelledby="diagnostics-preview-title"
              readOnly
              value={diagnostics.text}
              className="h-52 max-h-[50dvh] w-full resize-y rounded-lg border border-border bg-background p-2 font-mono text-xs"
            />
            <div className="flex justify-end">
              <Button size="sm" variant="outline" onClick={() => dialogRef.current?.close()}>
                关闭
              </Button>
            </div>
          </div>
        </dialog>
      )}
    </div>
  );
}
