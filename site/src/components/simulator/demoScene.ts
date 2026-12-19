const tabs = {
  desktop: "overview", cli: "cli", mobile: "mobile", tray: "tray",
  heatmap: "account", devices: "sessions", reconnect: "reconnect",
} as const;

export type DemoScene = keyof typeof tabs;

export function requestedTab(event: Event) {
  const scene = (event as CustomEvent<DemoScene>).detail;
  if (typeof scene === "string" && Object.hasOwn(tabs, scene)) return tabs[scene];
}
