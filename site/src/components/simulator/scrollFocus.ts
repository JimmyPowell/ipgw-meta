// Keep the first tap available to the actual control inside each same-origin frame.
export function routePreviewScroll(frame: HTMLIFrameElement | HTMLDivElement, beginSwipe?: () => (delta: number) => void) {
  const target = frame instanceof HTMLIFrameElement ? frame.contentWindow : frame;
  if (!target) return;
  const controller = new AbortController();
  const options = { capture: true, passive: false, signal: controller.signal };
  const feature = frame.parentElement?.dataset.feature;

  function inDialog(event: Event) {
    // A rule editor also owns the backdrop and any unused space in its iframe.
    if (feature === "network" && frame.hasAttribute("data-rule-dialog")) return true;
    const panel = (event.target as Element | null)?.closest?.<HTMLElement>('.safe-bottom-sheet, [role="listbox"]');
    return panel && (panel.getAttribute("role") === "listbox" || panel.scrollHeight > panel.clientHeight);
  }

  if (feature && frame instanceof HTMLIFrameElement) {
    // Inline feature cards are part of the page. Only a horizontal gesture on
    // the calendar (including Shift + a vertical wheel) stays in its frame.
    frame.contentWindow?.addEventListener("wheel", event => {
      if (event.ctrlKey || inDialog(event)) return;
      const horizontal = event.shiftKey || Math.abs(event.deltaX) > Math.abs(event.deltaY);
      const calendar = horizontal && feature === "heatmap"
        ? frame.contentDocument?.querySelector<HTMLElement>(".calendar-scroll") : null;
      if (horizontal && !calendar) return;
      event.preventDefault();
      const unit = event.deltaMode === 1 ? 16 : event.deltaMode === 2
        ? calendar?.clientWidth ?? innerHeight : 1;
      if (calendar) calendar.scrollLeft += (event.deltaX || event.deltaY) * unit;
      else window.scrollBy({ top: event.deltaY * unit, behavior: "instant" });
    }, options);
  } else if (frame instanceof HTMLDivElement) {
    // xterm handles scrolling first. Contain any remainder (including an empty
    // buffer or the terminal chrome) without cancelling xterm's own listener.
    frame.addEventListener("wheel", event => {
      if (event.ctrlKey) event.stopPropagation();
    }, { ...options, passive: true });
    frame.addEventListener("wheel", event => {
      if (!event.ctrlKey) event.preventDefault();
    }, { ...options, capture: false });
  }
  // Desktop and mobile use native scrolling with overscroll containment in
  // the application. Only an unengaged touch swipe needs to move the parent.
  let last: Touch | undefined;
  let swipe: ((delta: number) => void) | undefined;
  function start(event: TouchEvent) {
    const active = frame.closest('[data-expanded="true"], [data-engaged="true"]');
    swipe = active && event.touches.length === 1 ? beginSwipe?.() : undefined;
    last = event.touches.length === 1 && (!active || swipe) && !inDialog(event) ? event.touches[0] : undefined;
  }
  function move(event: TouchEvent) {
    if (!last || event.touches.length !== 1) return;
    const next = event.touches[0];
    const delta = last.screenY - next.screenY;
    if (Math.abs(delta) <= Math.abs(next.screenX - last.screenX)) return;
    last = next;
    event.preventDefault();
    event.stopPropagation();
    if (swipe) swipe(delta);
    else window.scrollBy({ top: delta, behavior: "instant" });
  }
  target.addEventListener("touchstart", start as EventListener, { ...options, passive: true });
  target.addEventListener("touchmove", move as EventListener, options);
  return () => controller.abort();
}
