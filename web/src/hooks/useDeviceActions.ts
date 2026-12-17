import { canAutoQuery } from "../lib/credentials";
import { useCallback, useEffect } from "react";
import { api, ApiError } from "../lib/api";
import { type Core } from "../app/useCore";

export function useDeviceActions(core: Core) {
  const {
    tab,
    selectedProfile,
    setSessions,
    setSessionsLoading,
    sessionsAutoLoadedRef,
    setPendingConfirm,
    currentProfile,
    notify,
    runWithPromptIfNeeded,
    history,
    deviceRequest,
    probeStatus,
  } = core;
  const executeLoadSessions = useCallback(
    async (password?: string, silent = false) => {
      const request = ++deviceRequest.current;
      setSessionsLoading(true);
      try {
        const res = await api.listSessions(selectedProfile || undefined, password, silent);
        if (deviceRequest.current !== request) return;
        setSessions(res.sessions ?? []);
        if (!silent) {
          notify("info", `已拉取 ${(res.sessions ?? []).length} 台在线设备`);
        }
      } catch (err) {
        if (deviceRequest.current === request && !silent) {
          notify("error", err instanceof Error ? err.message : "加载在线设备失败");
        }
      } finally {
        if (deviceRequest.current === request) setSessionsLoading(false);
      }
    },
    [selectedProfile, notify],
  );

  useEffect(() => {
    if (tab === "sessions" && !sessionsAutoLoadedRef.current && currentProfile && canAutoQuery(currentProfile)) {
      sessionsAutoLoadedRef.current = true;
      void executeLoadSessions(undefined, true);
    }
  }, [tab, currentProfile, executeLoadSessions]);

  const handleLoadSessionsClick = () => {
    sessionsAutoLoadedRef.current = true;
    runWithPromptIfNeeded("查询在线设备", executeLoadSessions);
  };

  const executeKick = async (ids?: string[], all = false, password?: string) => {
    const request = ++deviceRequest.current;
    setSessionsLoading(true);
    try {
      const res = await api.kickSessions({
        profile: selectedProfile || undefined,
        ids,
        all,
        confirm: all,
        password,
      });
      if (deviceRequest.current !== request) return;
      // Probe independently: reading back the list may fail or take longer than the gateway.
      if (res.succeeded > 0) void probeStatus("kick", selectedProfile);
      notify("info", `下线完成：成功 ${res.succeeded}，失败 ${res.failed}`);
      await executeLoadSessions(password);
    } catch (err) {
      if (deviceRequest.current !== request) return;
      if (err instanceof ApiError && err.succeeded > 0) {
        void probeStatus("kick", selectedProfile);
        // Do not automatically repeat a failed self-service authentication.
        setSessions([]);
        notify("error", `已下线 ${err.succeeded} 台设备，操作未全部完成。请重新查询设备列表。`);
      } else {
        notify("error", err instanceof Error ? err.message : "踢下线失败");
      }
    } finally {
      if (deviceRequest.current === request) setSessionsLoading(false);
    }
  };

  const handleKickClick = (ids?: string[], all = false) => {
    const startKick = () =>
      runWithPromptIfNeeded(all ? "全部设备下线" : "下线指定设备", (pw) => executeKick(ids, all, pw));

    if (all) {
      setPendingConfirm({
        title: "确认全部下线？",
        description: "将向校园网自助服务发送指令，强制下线当前账号下的全部在线终端。",
        confirmLabel: "确认全部下线",
        destructive: true,
        run: async () => startKick(),
      });
      return;
    }
    startKick();
  };

  const handleLoadAccountClick = (force = true) =>
    runWithPromptIfNeeded("查询账户套餐与余额", (pw) => history.summary(pw, force));

  return { handleLoadSessionsClick, handleKickClick, handleLoadAccountClick };
}
