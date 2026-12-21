import { useLayoutEffect, useRef } from "react";

// Keep positions in tab widths so resizing the phone preview needs no rebase.
// Pointer moves update the target only. React renders on selection changes.
export function useDockMotion(index: number) {
  const pill = useRef<HTMLDivElement>(null);
  const move = useRef((_target: number, _pressed: boolean) => {});

  useLayoutEffect(() => {
    const node = pill.current!;
    const reduced = window.matchMedia("(prefers-reduced-motion: reduce)");
    let x = index, target = index, velocity = 0;
    let pressed = false, frame = 0, last = 0;

    function draw() {
      const stretch = Math.min(0.12, Math.abs(velocity) / 130);
      node.style.translate = x * 100 + "%";
      node.style.transform = `scale(${1 + stretch},${1 - stretch * 0.6})`;
    }

    function tick(now: number) {
      frame = 0;
      const dt = Math.max(0, Math.min(32, now - last)) / 1000;
      last = now;
      // Short integration steps keep the spring stable across dropped frames.
      const steps = Math.max(1, Math.ceil(dt / 0.006));
      const h = dt / steps;
      for (let i = 0; i < steps; i++) {
        velocity += ((target - x) * (pressed ? 3100 : 670) - velocity * (pressed ? 98 : 40)) * h;
        x += velocity * h;
      }
      if (reduced.matches || (Math.abs(target - x) < 0.001 && Math.abs(velocity) < 0.01)) {
        x = target;
        velocity = 0;
      } else {
        frame = requestAnimationFrame(tick);
      }
      draw();
    }

    move.current = (next, down) => {
      target = next;
      pressed = down;
      if (!frame) {
        last = performance.now();
        frame = requestAnimationFrame(tick);
      }
    };
    draw();
    return () => cancelAnimationFrame(frame);
  }, []);

  return { pill, move };
}
