function setExpanded(answer: Element, open: boolean) {
  // Browsers supporting beforematch can also reveal answers from native Ctrl+F.
  if (open) answer.removeAttribute("hidden");
  else answer.setAttribute("hidden", "until-found");
  answer.previousElementSibling?.querySelector(".ipgw-question")?.setAttribute("aria-expanded", String(open));
}

// Leave the original headings in place for Starlight, Pagefind and existing links.
function enableQuestions(body: HTMLElement) {
  for (const heading of body.querySelectorAll("h3[id]")) {
    const row = heading.closest(".sl-heading-wrapper")!;
    const answer = document.createElement("div");
    answer.className = "ipgw-answer";
    answer.id = "answer-" + heading.id;
    while (row.nextElementSibling && !row.nextElementSibling.matches(".sl-heading-wrapper")) {
      answer.append(row.nextElementSibling);
    }
    row.after(answer);
    const toggle = document.createElement("button");
    toggle.type = "button";
    toggle.className = "ipgw-question";
    toggle.setAttribute("aria-controls", answer.id);
    const label = document.createElement("span");
    label.append(...heading.childNodes);
    toggle.append(label);
    heading.append(toggle);
    toggle.addEventListener("click", () => setExpanded(answer, answer.hasAttribute("hidden")));
    answer.addEventListener("beforematch", () => setExpanded(answer, true));
    setExpanded(answer, false);
  }
}

function reveal(element: Element) {
  const answer = element.closest(".ipgw-answer") ?? element.closest("h3")?.parentElement?.nextElementSibling;
  if (answer?.matches(".ipgw-answer[hidden]")) setExpanded(answer, true);
}

function enableScreenshots(widget: HTMLElement, body: HTMLElement) {
  const images = body.querySelectorAll<HTMLImageElement>('img[src^="/screenshots/"]');
  if (!images.length) return;
  const dialog = widget.querySelector("dialog")!;
  const pane = dialog.querySelector<HTMLElement>(".ipgw-viewer-image")!;
  const caption = dialog.querySelector("#ipgw-viewer-caption")!;
  const zoom = dialog.querySelector<HTMLButtonElement>("[data-zoom]")!;
  const icon = widget.querySelector<HTMLTemplateElement>("[data-zoom-icon]")!;
  const sources = new Map<HTMLImageElement, string>();

  // The site can override the OS colour preference. Update the open preview
  // in place so a theme change preserves zoom, scroll position and focus.
  function syncTheme() {
    const dark = document.documentElement.dataset.theme === "dark";
    for (const [image, light] of sources) {
      const src = dark ? light.replace(/\.png$/, "-dark.png") : light;
      if (image.getAttribute("src") !== src) image.setAttribute("src", src);
    }
  }

  function setZoom(full: boolean) {
    dialog.toggleAttribute("data-full-size", full);
    zoom.title = full ? "适应窗口" : "查看原图";
    zoom.setAttribute("aria-label", zoom.title);
    pane.scrollTo(0, 0);
  }
  zoom.addEventListener("click", () => setZoom(!dialog.hasAttribute("data-full-size")));
  dialog.querySelector("[data-close]")!.addEventListener("click", () => dialog.close());
  dialog.addEventListener("click", (event) => {
    if (event.target instanceof HTMLImageElement) zoom.click();
    else if (event.target === pane || event.target === dialog) dialog.close();
  });
  const preview = new Image();
  dialog.addEventListener("close", () => {
    sources.delete(preview);
    preview.remove();
    preview.removeAttribute("src");
  });

  for (const image of images) {
    const light = image.getAttribute("src")!;
    sources.set(image, light);
    const trigger = document.createElement("button");
    trigger.type = "button";
    trigger.className = "ipgw-screenshot";
    trigger.setAttribute("aria-label", "放大截图，" + image.alt);
    trigger.setAttribute("aria-haspopup", "dialog");
    image.replaceWith(trigger);
    trigger.append(image, icon.content.cloneNode(true));
    trigger.addEventListener("click", () => {
      preview.alt = image.alt;
      sources.set(preview, light);
      syncTheme();
      caption.textContent = image.alt;
      pane.replaceChildren(preview);
      setZoom(false);
      trigger.focus({ preventScroll: true });
      dialog.showModal();
    });
  }
  syncTheme();
  new MutationObserver(syncTheme).observe(document.documentElement, { attributeFilter: ["data-theme"] });
}

// One logical hit can cross inline code, links or syntax-highlighting spans.
// Keep those nodes intact and only replace text inside them with our own marks.
function highlight(roots: Element[], query: string, firstOnly = false) {
  const hits: HTMLElement[][] = [];
  if (!query) return hits;
  const pattern = new RegExp(query.replace(/[.*+?^$()|[\]{}\\]/g, "\\$&"), "giu");
  const blocks = new Map<Element, Text[]>();
  for (const root of roots) {
    const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
    for (let node = walker.nextNode(); node; node = walker.nextNode()) {
      const parent = node.parentElement!;
      if (parent.closest('.sl-anchor-link, .sr-only, .copy, svg, script, style, [aria-hidden="true"]:not(.starlight-aside__title), [hidden]:not(.ipgw-answer)')) continue;
      const block = parent.closest("h1,h2,h3,h4,h5,h6,p,li,th,td,.ec-line .code");
      if (!block) continue;
      if (!blocks.has(block)) blocks.set(block, []);
      blocks.get(block)!.push(node as Text);
    }
  }
  for (const nodes of blocks.values()) {
    const text = nodes.map((node) => node.data).join("");
    const ranges = Array.from(text.matchAll(pattern), (match) => ({
      start: match.index!, end: match.index! + match[0].length, marks: [] as HTMLElement[],
    }));
    if (!ranges.length) continue;
    if (firstOnly) ranges.length = 1;
    let offset = 0;
    for (const node of nodes) {
      const pieces = document.createDocumentFragment();
      let cursor = 0;
      for (const range of ranges) {
        const start = Math.max(0, range.start - offset);
        const end = Math.min(node.length, range.end - offset);
        if (start >= end) continue;
        const mark = document.createElement("mark");
        mark.className = "ipgw-hit";
        mark.textContent = node.data.slice(start, end);
        if (start > cursor) pieces.append(node.data.slice(cursor, start));
        pieces.append(mark);
        range.marks.push(mark);
        cursor = end;
      }
      if (cursor) {
        if (cursor < node.length) pieces.append(node.data.slice(cursor));
        node.replaceWith(pieces);
      }
      offset += node.length;
    }
    hits.push(...ranges.map((range) => range.marks));
    if (firstOnly) break;
  }
  return hits;
}

function clearHighlights(hits: HTMLElement[][]) {
  const parents = new Set<Node>();
  for (const marks of hits) {
    for (const mark of marks) {
      if (mark.parentNode) parents.add(mark.parentNode);
      mark.replaceWith(...mark.childNodes);
    }
  }
  for (const parent of parents) parent.normalize();
}

function section(heading: Element) {
  const elements = [heading];
  const row = heading.closest(".sl-heading-wrapper");
  for (let node = row?.nextElementSibling; node; node = node.nextElementSibling) {
    const next = node.querySelector(":scope > :is(h2,h3,h4,h5,h6)");
    if (next && next.tagName <= heading.tagName) break;
    elements.push(node);
  }
  return elements;
}

export function enhanceArticle(widget: HTMLElement, body: HTMLElement, title: HTMLElement) {
  for (const table of body.querySelectorAll("table")) {
    const wrapper = document.createElement("div");
    wrapper.className = "ipgw-table";
    table.replaceWith(wrapper);
    wrapper.append(table);
  }
  for (const button of body.querySelectorAll<HTMLButtonElement>(".expressive-code .copy button")) {
    const frame = button.closest("figure")!;
    const language = frame.querySelector("pre")?.dataset.language ?? "";
    const heading = frame.querySelector("figcaption.header");
    const label = frame.querySelector(".title") ?? heading?.appendChild(document.createElement("span"));
    label?.classList.add("title");
    if (label && !label.textContent) label.textContent = ({
      powershell: "PowerShell", bash: "Bash", json: "JSON", go: "Go", text: "文本", yaml: "YAML",
    } as Record<string,string>)[language] ?? (language || "代码");
    button.title = "复制代码";
    button.setAttribute("aria-label", "复制代码");
    const feedback = document.createElement("span");
    feedback.setAttribute("aria-live", "polite");
    feedback.textContent = "复制";
    button.replaceChildren(feedback);
    let timer = 0;
    button.addEventListener("click", async event => {
      // Expressive Code stores original newlines as DEL. Copy the source, never find marks.
      event.stopImmediatePropagation();
      clearTimeout(timer);
      try {
        await navigator.clipboard.writeText((button.dataset.code ?? "").replaceAll("\x7f", "\n"));
        feedback.textContent = "已复制";
        button.dataset.success = "true";
      } catch {
        feedback.textContent = "请手动复制";
      }
      timer = window.setTimeout(() => {
        feedback.textContent = "复制";
        delete button.dataset.success;
      }, 2000);
    }, {capture:true});
  }
  if (widget.dataset.kind === "faq") enableQuestions(body);
  enableScreenshots(widget, body);

  const bar = widget.querySelector<HTMLElement>(".ipgw-find")!;
  const field = bar.querySelector("input")!;
  const counter = bar.querySelector("output")!;
  const next = bar.querySelector<HTMLButtonElement>("[data-next]")!;
  const previous = bar.querySelector<HTMLButtonElement>("[data-previous]")!;
  let opener: HTMLElement | null = null;
  let hits: HTMLElement[][] = [];
  let current = -1;
  let flashTimer = 0;
  let located: Element | null = null;

  function clear() {
    clearTimeout(flashTimer);
    located?.removeAttribute("data-ipgw-located");
    located = null;
    clearHighlights(hits);
    hits = [];
    current = -1;
  }

  function select(index: number) {
    if (!hits.length) return;
    hits[current]?.forEach((mark) => mark.removeAttribute("data-current"));
    current = (index + hits.length) % hits.length;
    const marks = hits[current];
    marks.forEach((mark) => mark.setAttribute("data-current", ""));
    if (!bar.hidden) counter.value = (current + 1) + " / " + hits.length;
    reveal(marks[0]);
    // Scroll the inner code block/table as well as the document.
    marks[0].scrollIntoView({ block: "center", inline: "center", behavior: "instant" });
    fitAboveKeyboard();
  }

  function fitAboveKeyboard() {
    const viewport = window.visualViewport;
    const mark = hits[current]?.[0];
    if (!viewport || !mark || bar.hidden || !bar.contains(document.activeElement)) return;
    const top = Math.max(bar.getBoundingClientRect().bottom, viewport.offsetTop);
    const bottom = viewport.offsetTop + viewport.height;
    const rect = mark.getBoundingClientRect();
    if ((rect.top < top || rect.bottom > bottom) && bottom - top > rect.height) {
      window.scrollBy({ top: (rect.top + rect.bottom - top - bottom) / 2, behavior: "instant" });
    }
  }
  window.visualViewport?.addEventListener("resize", fitAboveKeyboard);

  function update() {
    clear();
    const query = field.value.trim();
    hits = highlight([title, body], query);
    next.disabled = previous.disabled = !hits.length;
    counter.value = query ? "无结果" : "";
    select(0);
  }

  function close(restoreFocus = true) {
    clear();
    bar.hidden = true;
    field.value = counter.value = "";
    next.disabled = previous.disabled = true;
    if (restoreFocus) opener?.focus({ preventScroll: true });
    opener = null;
  }

  window.addEventListener("ipgw:find", (event) => {
    if (bar.hidden) {
      clear();
      opener = (event as CustomEvent).detail?.trigger ?? document.activeElement;
      bar.hidden = false;
    }
    field.focus({ preventScroll: true });
    field.select();
  });
  field.addEventListener("input", (event) => {
    if (!(event as InputEvent).isComposing) update();
  });
  field.addEventListener("compositionend", update);
  bar.addEventListener("keydown", (event) => {
    if (event.isComposing || event.keyCode === 229) return;
    if (event.key === "Escape") {
      event.preventDefault();
      event.stopPropagation();
      close();
    } else if (event.key === "Enter" && event.target === field) {
      event.preventDefault();
      select(current + (event.shiftKey ? -1 : 1));
    }
  });
  bar.querySelector("[data-close]")!.addEventListener("click", () => close());
  next.addEventListener("click", () => select(current + 1));
  previous.addEventListener("click", () => select(current - 1));

  function target(hash: string) {
    let id = hash.replace(/^#/, "");
    try { id = decodeURIComponent(id); } catch { return null; }
    const element = document.getElementById(id || title.id);
    return element === title || (element?.matches("h2,h3,h4,h5,h6") && body.contains(element)) ? element : null;
  }

  function jump(hash: string) {
    const heading = target(hash);
    if (!heading) return;
    reveal(heading);
    heading.scrollIntoView({ block: "start", behavior: "instant" });
  }

  // Hash links to an already selected question do not emit hashchange.
  if (widget.dataset.kind === "faq") {
    document.addEventListener("click", (event) => {
      if (!(event.target instanceof Element) || event.ctrlKey || event.metaKey || event.altKey || event.shiftKey) return;
      const link = event.target.closest<HTMLAnchorElement>("a[href]");
      if (!link?.hash || link.origin !== location.origin || link.pathname !== location.pathname) return;
      const heading = target(link.hash);
      if (heading) reveal(heading);
    }, true);
  }
  if (location.hash) {
    const navigation = performance.getEntriesByType("navigation")[0] as PerformanceNavigationTiming;
    if (navigation?.type === "back_forward") {
      const heading = target(location.hash);
      if (heading) reveal(heading);
    } else jump(location.hash);
  }
  window.addEventListener("hashchange", () => {
    if (location.hash) jump(location.hash);
  });
  window.addEventListener("ipgw:locate", (event) => {
    const { hash, query } = (event as CustomEvent<{ hash: string; query: string }>).detail;
    const heading = target(hash) ?? title;
    close(false);
    reveal(heading);
    hits = highlight(heading === title ? [title, body] : section(heading), query.trim(), true);
    if (hits.length) select(0);
    else {
      located = heading;
      heading.setAttribute("data-ipgw-located", "");
      heading.scrollIntoView({ block: "start", behavior: "instant" });
    }
    flashTimer = window.setTimeout(clear, 2000);
  });
}
