export const CACHE_MS = 3 * 60 * 1000;

export function profileKey(name: string, username: string) {
  return JSON.stringify([name, username]);
}

// Campus days are UTC+8 regardless of the browser and server time zones.
function campusParts(input: string | Date) {
  if (!input) return "";
  if (typeof input === "string") {
    const date = input.slice(0, 10);
    if (!/^\d{4}-\d{2}-\d{2}$/.test(date) || date < "0002-01-01") return "";
    const midnight = Date.parse(date);
    if (!Number.isFinite(midnight) || new Date(midnight).toISOString().slice(0, 10) !== date) return "";
    if (input.length > 10 && !/(Z|[+-]\d{2}:\d{2})$/.test(input)) input += "+08:00";
  }
  const time = typeof input === "string" ? Date.parse(input) : input.getTime();
  if (!Number.isFinite(time)) return "";
  return new Date(time + 8 * 3600000).toISOString();
}

export function campusDay(input: string | Date) {
  return campusParts(input).slice(0, 10);
}

export function campusTime(input: string | Date) {
  return campusParts(input).slice(0, 19).replace("T", " ") || "--";
}

export function chartScale(points: readonly {traffic_bytes: number}[]) {
  const max = points.reduce((peak, p) => Math.max(peak, p.traffic_bytes), 0);
  const unit = max >= 1e12 ? 1e12 : max >= 1e9 ? 1e9 : max >= 1e6 ? 1e6 : max >= 1e3 ? 1e3 : 1;
  const label = unit === 1e12 ? "TB" : unit === 1e9 ? "GB" : unit === 1e6 ? "MB" : unit === 1e3 ? "KB" : "B";
  const step = Math.max(max / unit / 4, unit === 1 ? 1 : 0.01);
  const power = 10 ** Math.floor(Math.log10(step));
  const tick = ([1, 2, 2.5, 5, 10].find((x) => x * power >= step) ?? 10) * power;
  return { unit, label, tick, top: tick * 4 * unit };
}
