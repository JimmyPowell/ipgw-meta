export function bindReadingNavigation() {
  const controls = document.querySelectorAll<HTMLButtonElement>('.reading-bar [aria-controls]');
  const sections = Array.from(document.querySelectorAll<HTMLAnchorElement>('#chapters a'), link =>
    ({ link, target: document.getElementById(decodeURIComponent(link.hash.slice(1))) }));
  const categories = document.querySelectorAll<HTMLAnchorElement>('#library [data-category]');
  function selectGroup(id: string) {
    for (const link of categories) {
      if (link.dataset.category === id) link.setAttribute('aria-current', 'location');
      else link.removeAttribute('aria-current');
    }
    for (const {link} of sections) link.hidden = link.dataset.group !== id;
  }
  // Keep the selected page visible without moving the document or stealing focus.
  const library = document.getElementById('library')!;
  function revealPage() {
    const page = library.querySelector<HTMLElement>('a[aria-current="page"]');
    if (!page || !library.clientHeight) return;
    const item = page.getBoundingClientRect();
    const viewport = library.getBoundingClientRect();
    if (item.bottom > viewport.bottom || item.top < viewport.top)
      library.scrollTop += item.top - viewport.top - (viewport.height - item.height) / 2;
  }
  new ResizeObserver(revealPage).observe(library);
  revealPage();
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
      const current = panel?.querySelector<HTMLElement>('a[aria-current]');
      (current ?? panel?.querySelector('a'))?.focus({ preventScroll: true });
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
    if (!selected) return;
    if (categories.length) {
      // The last category may be shorter than the viewport.
      const anchor = sections.find(s => s.link.hash === location.hash);
      if (anchor?.target && innerHeight + scrollY >= document.documentElement.scrollHeight - 2 &&
          anchor.target.getBoundingClientRect().top >= edge - 48) selected = anchor;
      const id = selected.link.dataset.group || (selected.target?.tagName === "H2" ? selected.target.id : categories[0].dataset.category!);
      selectGroup(id);
      if (selected.link.hidden) selected = sections.find(s => !s.link.hidden) ?? selected;
    }
    if (selected.link.hasAttribute('aria-current')) return;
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
  sync();
  window.addEventListener('scroll', schedule, { passive: true });
  window.addEventListener('pageshow', schedule);
  window.addEventListener('hashchange', schedule);
  new ResizeObserver(schedule).observe(document.querySelector('.reading-body')!);
}
