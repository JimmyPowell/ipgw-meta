import { createRoot } from "react-dom/client";
import { SimulatorShowcase } from "./SimulatorShowcase";
import "./simulator.css";

export function mount(host: HTMLElement, dismiss: () => void) {
  const root = createRoot(host);
  // Keep one set of frames and one xterm instance for this article's lifetime.
  return (tab?: string) => root.render(<SimulatorShowcase documentTab={tab} dismiss={dismiss}/>);
}
