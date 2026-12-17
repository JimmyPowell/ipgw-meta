import { useEffect, useState, type ComponentType } from "react";
import { Sheet } from "../components/Overlays";
import { Button, Card } from "../components/ui";

// Keep only code in this cache. User data stays in the window controllers.
// A failed promise must never poison subsequent visits or an explicit retry.
export function deferred<P extends object>(
  load: () => Promise<ComponentType<P>>,
  cancel?: (props: P) => void,
) {
  let ready: ComponentType<P> | undefined;
  let pending: Promise<ComponentType<P>> | undefined;
  return function Deferred(props: P) {
    const [attempt, retry] = useState(0);
    const [phase, setPhase] = useState<"ready" | "loading" | "failed">(ready ? "ready" : "loading");

    useEffect(() => {
      if (ready) {
        setPhase("ready");
        return;
      }
      let alive = true;
      pending ??= load()
        .then((component) => (ready = component))
        .finally(() => {
          pending = undefined;
        });
      pending.then(
        () => {
          if (alive) setPhase("ready");
        },
        () => {
          if (alive) setPhase("failed");
        },
      );
      return () => {
        alive = false;
      };
    }, [attempt]);

    const Content = ready;
    if (Content && phase === "ready") return <Content {...props} />;
    const failed = phase === "failed";
    const message = (
      <div className="space-y-3 text-sm" role={failed ? "alert" : "status"}>
        <p>{failed ? "此处的界面资源加载失败，请重试。" : "正在加载界面…"}</p>
        {failed && attempt > 0 && <p>重新加载应用将丢失未保存的输入。</p>}
        <div className="flex flex-wrap gap-2">
          {failed && (
            <Button
              type="button"
              onClick={() => {
                setPhase("loading");
                retry((n) => n + 1);
              }}
            >
              重试
            </Button>
          )}
          {failed && attempt > 0 && (
            <Button type="button" variant="outline" onClick={() => window.location.reload()}>
              重新加载应用
            </Button>
          )}
          {cancel && (
            <Button type="button" variant="ghost" onClick={() => cancel(props)}>
              取消
            </Button>
          )}
        </div>
      </div>
    );
    if (cancel)
      return (
        <Sheet title="加载窗口" close={() => cancel(props)}>
          {message}
        </Sheet>
      );
    return <Card className="min-h-[min(28rem,65dvh)] p-5">{message}</Card>;
  };
}
