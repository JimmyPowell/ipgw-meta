import React, { useEffect } from "react";
import { api, statusWindow, type LogEntry, type SelfUpdateStatus } from "../lib/api";
import { type Core } from "../app/useCore";

export function useServiceSession(core: Core) {
  const {
    auth,
    setAuth,
    tokenInput,
    setTokenInput,
    setAuthError,
    setStatus,
    probeStatus,
    setStatusError,
    setKeepAlive,
    setActivities,
    setAutostart,
    setPrefs,
    prefsEventRevision,
    setLogs,
    setSelfUpdate,
    setSessions,
    keepAliveEvents,
    setQrProvider,
    setQrStatus,
    setQrPrompt,
    setSmsStatus,
    setSmsCaptcha,
    loadCoreData,
    setAccount,
    activeUser,
  } = core;
  // Initial auth check
  useEffect(() => {
    api
      .authStatus()
      .then((res) => setAuth(res))
      .catch(() => setAuthError("无法连接到 ipgw-web 服务"));
  }, []);

  // Load data & open SSE once authenticated
  useEffect(() => {
    if (!auth?.authenticated) return;
    void loadCoreData();
    void probeStatus("startup");

    const es = new EventSource("/api/v1/events");
    es.addEventListener("status", (ev) => {
      try {
        const parsed = JSON.parse((ev as MessageEvent).data);
        if (parsed?.data && parsed.data.probe_window !== statusWindow) {
          setStatus(parsed.data);
          setStatusError("");
        }
      } catch {}
    });
    es.addEventListener("autostart", (ev) => {
      try {
        const parsed = JSON.parse((ev as MessageEvent).data);
        if (parsed?.data && typeof parsed.data.enabled === "boolean") {
          setAutostart({
            available: Boolean(parsed.data.available ?? true),
            enabled: parsed.data.enabled,
          });
        }
      } catch {}
    });
    es.addEventListener("preferences", (ev) => {
      try {
        const parsed = JSON.parse((ev as MessageEvent).data);
        if (parsed?.data) {
          prefsEventRevision.current++;
          setPrefs(parsed.data);
          if (parsed.data.default_qr_provider) {
            setQrProvider(parsed.data.default_qr_provider);
          }
        }
      } catch {}
    });
    es.addEventListener("keepalive", (ev) => {
      try {
        const parsed = JSON.parse((ev as MessageEvent).data);
        if (parsed?.data) {
          keepAliveEvents.current++;
          setKeepAlive(parsed.data);
        }
      } catch {}
    });
    es.addEventListener("qr_prompt", (ev) => {
      try {
        const parsed = JSON.parse((ev as MessageEvent).data);
        if (parsed?.data) setQrPrompt(parsed.data);
      } catch {}
    });
    es.addEventListener("qr_status", (ev) => {
      try {
        const parsed = JSON.parse((ev as MessageEvent).data);
        if (parsed?.data) setQrStatus(parsed.data);
      } catch {}
    });
    es.addEventListener("sms_captcha", (ev) => {
      try {
        const parsed = JSON.parse((ev as MessageEvent).data);
        if (parsed?.data) setSmsCaptcha(parsed.data);
      } catch {}
    });
    es.addEventListener("sms_status", (ev) => {
      try {
        const parsed = JSON.parse((ev as MessageEvent).data);
        if (parsed?.data) setSmsStatus(parsed.data);
      } catch {}
    });
    es.addEventListener("history_changed", (event) => {
      window.dispatchEvent(new Event("history-local"));
      try {
        const { data } = JSON.parse((event as MessageEvent).data);
        if (data?.profiles) void loadCoreData();
      } catch {
        /* A later snapshot will refresh the profile list. */
      }
    });
    es.addEventListener("history_sync", () => window.dispatchEvent(new Event("history-progress")));
    es.addEventListener("dashboard_data", (ev) => {
      try {
        const parsed = JSON.parse((ev as MessageEvent).data);
        if (
          !parsed?.data?.summary ||
          (activeUser.current && parsed.data.summary.identity?.username !== activeUser.current)
        )
          return;
        setAccount(parsed.data.summary);
        window.dispatchEvent(new Event("history-local"));
        if (Array.isArray(parsed?.data?.sessions)) setSessions(parsed.data.sessions);
      } catch {}
    });
    es.addEventListener("activity", (ev) => {
      try {
        const parsed = JSON.parse((ev as MessageEvent).data);
        if (parsed?.data) {
          setActivities((prev) => [parsed.data, ...prev].slice(0, 50));
        }
      } catch {}
    });
    es.addEventListener("log", (ev) => {
      try {
        const parsed = JSON.parse((ev as MessageEvent).data);
        const entry = parsed?.data as LogEntry | undefined;
        if (entry && typeof entry.id === "number") {
          setLogs((prev) =>
            prev
              ? { ...prev, entries: [...prev.entries, entry].slice(-500) }
              : {
                  recording: false,
                  level: "info",
                  log_dir: "",
                  log_file: "",
                  file_size_bytes: 0,
                  entries: [entry],
                },
          );
        }
      } catch {}
    });
    es.addEventListener("update_progress", (ev) => {
      try {
        const parsed = JSON.parse((ev as MessageEvent).data);
        if (parsed?.data) setSelfUpdate(parsed.data as SelfUpdateStatus);
      } catch {}
    });
    return () => es.close();
  }, [auth?.authenticated, loadCoreData, probeStatus]);

  const handleAuthSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setAuthError("");
    try {
      await api.loginSession(tokenInput);
      setTokenInput("");
      const st = await api.authStatus();
      setAuth(st);
    } catch (err) {
      setAuthError(err instanceof Error ? err.message : "Token 验证失败");
    }
  };

  return { handleAuthSubmit };
}
