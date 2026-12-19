export function bindReadingNavigation() {
  const controls = document.querySelectorAll<HTMLButtonElement>('.reading-bar [aria-controls]');
  const sections = Array.from(document.querySelectorAll<HTMLAnchorElement>('#chapters a'), link =>
    ({ link, target: document.getElementById(decodeURIComponent(link.hash.slice(1))) }));
  let opened: HTMLButtonElement | undefined;
  let panel: HTMLElement | null = null;
  function dismiss(restore = false) {
    opened?.setAttribute('aria-expanded', 'false');
    if (restore) opened?.focus({ preventScroll: true });
    panel?.removeAttribute('data-visible');
    panel = null;
    opened = undefined;
  }
  controls.forEach(button => {
    button.addEventListener('click', () => {
      const wasOpen = opened === button;
      dismiss();
      if (wasOpen) return;
      window.dispatchEvent(new Event('ipgw:close-nav'));
      opened = button;
      button.setAttribute('aria-expanded', 'true');
      panel = document.getElementById(button.getAttribute('aria-controls')!);
      panel?.setAttribute('data-visible', '');
      panel?.querySelector<HTMLElement>('a[aria-current],a')?.focus({ preventScroll: true });
      const current = panel?.querySelector<HTMLElement>('a[aria-current]');
      if (panel && current) panel.scrollTop = current.offsetTop - panel.clientHeight / 2;
    });
  });
  document.querySelectorAll('[data-find]').forEach(trigger => {
    trigger.addEventListener('click', () => {
      dismiss();
      window.dispatchEvent(new CustomEvent('ipgw:find', { detail: { trigger } }));
    });
  });
  document.addEventListener('keydown', e => {
    if (opened && e.key === 'Escape' && !e.defaultPrevented) { e.preventDefault(); dismiss(true); }
  });
  for (const type of ['click','focusin']) document.addEventListener(type, e => {
    if (!opened || !(e.target instanceof Element) || opened.contains(e.target)) return;
    if (!panel?.contains(e.target)) dismiss();
    else if (type === 'click' && e.target.closest('a')) dismiss(true);
  });
  window.addEventListener('ipgw:close-nav', () => dismiss());
  window.addEventListener('resize', () => { if (opened && !opened.offsetWidth) dismiss(); });
  // Read headings at scroll time so expanded FAQ answers and late images are accounted for.
  const bar = document.querySelector<HTMLElement>('.reading-bar')!;
  const header = document.querySelector<HTMLElement>('.page > header')!;
  let pending = false;
  function sync() {
    pending = false;
    const edge = header.offsetHeight + bar.offsetHeight + 48;
    let selected = sections[0];
    for (const section of sections) {
      if (!section.target?.getClientRects().length) continue;
      if (section.target.getBoundingClientRect().top > edge) break;
      selected = section;
    }
    if (!selected || selected.link.hasAttribute('aria-current')) return;
    for (const { link } of sections) link.removeAttribute('aria-current');
    selected.link.setAttribute('aria-current', 'location');
    const nav = selected.link.parentElement!;
    if (nav.offsetWidth && !opened) {
      const y = selected.link.offsetTop - nav.scrollTop;
      if (y < 0 || y > nav.clientHeight - selected.link.offsetHeight)
        nav.scrollTop = selected.link.offsetTop - nav.clientHeight / 2;
    }
  }
  function schedule() {
    if (!pending) { pending = true; requestAnimationFrame(sync); }
  }
  window.addEventListener('scroll', schedule, { passive: true });
  window.addEventListener('pageshow', schedule);
  new ResizeObserver(schedule).observe(document.querySelector('.reading-body')!);
}
