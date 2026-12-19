// Wheel events don't cross an iframe boundary. The page, xterm and both
// clients need to agree on when the gesture that brought the demo here ends.
const gestureGap = 180;
const tolerance = 1;

export function bindDemoWheel(demo: HTMLElement) {
  const landing = demo.parentElement!;
  const controller = new AbortController();
  const options = { capture: true, passive: false, signal: controller.signal };
  const reduced = matchMedia("(prefers-reduced-motion: reduce)");
  let direction = 0;
  let lastHandled = 0;
  let animation = 0;

  function cancel() {
    cancelAnimationFrame(animation);
    animation = direction = 0;
  }

  function align(distance: number) {
    const start = performance.now();
    const from = scrollY;
    let previous = from;
    function step(now: number) {
      // Leave keyboard, scrollbar and link navigation in charge if they move the page.
      if (Math.abs(scrollY - previous) > tolerance) return cancel();
      const progress = reduced.matches || document.documentElement.hasAttribute("data-motion-off")
        ? 1 : Math.min(1, Math.max(0, now - start) / 240);
      window.scrollTo({ top: from + distance * (1 - (1 - progress) ** 3), behavior: "instant" });
      previous = scrollY;
      animation = progress < 1 ? requestAnimationFrame(step) : 0;
    }
    step(start);
  }

  function wheel(event: WheelEvent) {
    if (!event.cancelable || event.defaultPrevented || event.ctrlKey || event.metaKey || event.shiftKey
      || !event.deltaY || Math.abs(event.deltaX) > Math.abs(event.deltaY)) return;
    const scope = event.currentTarget === landing ? window : event.currentTarget as Window;
    if (scope !== window && scope.document.querySelector('dialog[open], [role="dialog"], .safe-bottom-sheet, [role="listbox"], .ip-menu')) return;
    const preview = scope !== window || (event.target as Element).closest(".demo-window > div");
    const delta = event.deltaY * (event.deltaMode === 1 ? 16 : event.deltaMode === 2 ? innerHeight : 1);
    // A new gesture needs an idle gap between handling the previous wheel
    // and receiving the next input, excluding time spent in the render queue.
    const now = scope.performance.timeOrigin + event.timeStamp;
    const continuing = direction !== 0 && (animation !== 0 || now - lastHandled < gestureGap);
    lastHandled = performance.timeOrigin + performance.now();
    if (continuing && Math.sign(delta) === direction) {
      // Keep the inertia of this gesture out of the newly hovered window.
      event.preventDefault();
      event.stopPropagation();
      return;
    }
    cancel();

    const { top, height } = demo.getBoundingClientRect();
    const header = parseFloat(getComputedStyle(document.documentElement).scrollPaddingTop);
    const available = innerHeight - header;
    const distance = top - header;
    const fits = height <= available + tolerance;
    // Once aligned, restore the original native client and xterm handlers,
    // including their containment at both edges. A reversal can still leave.
    if (!continuing && fits && Math.abs(distance) <= tolerance) return;
    // Start the glide only when the section is entering, with about 3/5
    // of the available height revealed by this wheel step.
    const entering = fits && distance * delta > 0 && Math.abs(distance) <= available + tolerance
      && Math.abs(distance) - Math.abs(delta) <= available * .38;
    if (!entering && !preview) return;
    event.preventDefault();
    event.stopPropagation();
    if (entering) {
      direction = Math.sign(delta);
      align(distance);
    } else {
      // A preview can pass beneath the pointer long before alignment, or
      // while leaving. Short viewports also need to scroll right through it.
      window.scrollBy({ top: delta, behavior: "instant" });
    }
  }

  landing.addEventListener("wheel", wheel, options);
  window.addEventListener("resize", cancel, options);
  function interruptOnInput(scope: Window) {
    scope.addEventListener("pointerdown", cancel, options);
    scope.addEventListener("keydown", cancel, options);
  }
  interruptOnInput(window);
  for (const frame of demo.querySelectorAll<HTMLIFrameElement>(".demo-window iframe")) {
    const listen = () => {
      if (!frame.contentWindow) return;
      interruptOnInput(frame.contentWindow);
      frame.contentWindow.addEventListener("wheel", wheel, options);
    };
    listen();
    frame.addEventListener("load", listen, { signal: controller.signal });
  }
  return () => { cancel(); controller.abort(); };
}
