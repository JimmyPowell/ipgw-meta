import { clsx, type ClassValue } from "clsx";
import { twMerge } from "tailwind-merge";

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs));
}

// Network traffic uses decimal units, consistent with the CLI and dashboard.
export function formatBytes(bytes?: number): string {
  return formatSize(bytes, 1000);
}

export function formatFileSize(bytes?: number): string {
  return formatSize(bytes, 1024);
}

function formatSize(bytes: number | undefined, base: number): string {
  if (bytes === undefined || bytes === null || Number.isNaN(bytes)) return "--";
  if (bytes < base) return `${bytes} B`;
  const units = ["KB", "MB", "GB", "TB"];
  let value = bytes / base;
  let idx = 0;
  while (value >= base && idx < units.length - 1) {
    value /= base;
    idx++;
  }
  return `${value.toFixed(value >= 100 ? 1 : 2)} ${units[idx]}`;
}

export function formatDuration(seconds?: number): string {
  if (seconds === undefined || seconds === null || seconds < 0) return "--";
  const h = Math.floor(seconds / 3600);
  const m = Math.floor((seconds % 3600) / 60);
  const s = Math.floor(seconds % 60);
  if (h > 0) return `${h}h ${m}m`;
  if (m > 0) return `${m}m ${s}s`;
  return `${s}s`;
}

export function formatMoney(money?: { currency: string; minor_units: number } | null): string {
  if (!money) return "--";
  const amount = (money.minor_units / 100).toFixed(2);
  if (money.currency === "CNY" || !money.currency) return `¥${amount}`;
  return `${amount} ${money.currency}`;
}
