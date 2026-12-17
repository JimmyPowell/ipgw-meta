import { LogsView } from "../components/LogsView";
import { type AppView } from "../app/useApplication";

export function LogsPage({ app }: { app: AppView }) {
  const { systemInfo, logs, handleOpenPath, handleToggleLogRecording, handleChangeLogLevel, handleClearLogs } =
    app;

  return (
    <LogsView
      snapshot={logs}
      canOpenPaths={Boolean(systemInfo?.can_open_paths)}
      onToggleRecording={(enabled) => void handleToggleLogRecording(enabled)}
      onChangeLevel={(level) => void handleChangeLogLevel(level)}
      onClear={() => void handleClearLogs()}
      onOpenLogDir={() => void handleOpenPath("log_dir")}
    />
  );
}
