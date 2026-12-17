import { useCallback, useEffect } from "react";
import { api } from "../lib/api";
import { type Core } from "../app/useCore";

export function useNetworkActions(core: Core) {
  const {
    tab,
    status,
    setStatus,
    setStatusError,
    selectedProfile,
    setInterfaces,
    setScanResults,
    setNetworkLoading,
    networkAutoScannedRef,
    setLoggingOutBindIP,
    notify,
  } = core;
  const handleNetworkLogout = async (bindIP: string) => {
    setLoggingOutBindIP(bindIP);
    try {
      const res = await api.logout(selectedProfile || undefined, bindIP);
      setScanResults((prev) =>
        prev.map((item) =>
          item.interface.ip === bindIP ? { ...item, status: res.status, error: undefined } : item,
        ),
      );
      if (status?.online_ip === bindIP) {
        setStatus(res.status);
        setStatusError("");
      }
      notify("info", `网卡 ${bindIP} 已下线 (${res.outcome})`);
    } catch (e) {
      notify("error", e instanceof Error ? e.message : `网卡 ${bindIP} 下线失败`);
    } finally {
      setLoggingOutBindIP(null);
    }
  };

  const loadNetworkInterfaces = async () => {
    setNetworkLoading(true);
    try {
      const res = await api.listInterfaces();
      setInterfaces(res.interfaces ?? []);
    } catch (err) {
      notify("error", err instanceof Error ? err.message : "获取网卡列表失败");
    } finally {
      setNetworkLoading(false);
    }
  };

  const handleScanNetwork = useCallback(
    async (silent = false) => {
      setNetworkLoading(true);
      try {
        const res = await api.scanNetwork("all");
        setScanResults(res.results ?? []);
        setInterfaces((res.results ?? []).map((r) => r.interface));
        if (!silent) {
          notify("info", `已扫描 ${(res.results ?? []).length} 张本地网卡`);
        }
      } catch (err) {
        if (!silent) {
          notify("error", err instanceof Error ? err.message : "网卡扫描失败");
        }
      } finally {
        setNetworkLoading(false);
      }
    },
    [notify],
  );

  useEffect(() => {
    if (tab === "network" && !networkAutoScannedRef.current) {
      networkAutoScannedRef.current = true;
      void handleScanNetwork(true);
    }
  }, [tab, handleScanNetwork]);

  return { handleNetworkLogout, loadNetworkInterfaces, handleScanNetwork };
}
