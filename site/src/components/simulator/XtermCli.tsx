import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { Eraser } from "lucide-react";
import stringWidth from "string-width";
import "@xterm/xterm/css/xterm.css";
import type { Question } from "../../../../web/src/demo/cli";
import { exampleRun } from "./cliParser";
import { routePreviewScroll } from "./scrollFocus";
import { logoRows, randomStyle, parseCommand, previewInput, prompt, renderCommand, shortcuts, TAB_COMPLETIONS, VERSION, type DisplayLine, type Parsed, type Reply } from "./cliEngine";

interface Props {
  ready: boolean;
  paused: boolean;
  selected: boolean;
  request(parsed: Parsed): Promise<Reply>;
}
const eraseScreen = "\x1b[2J\x1b[H\x1b[3J";
const eraseLine = "\r\x1b[2K";
const credentialChoices = ["keyring", "prompt", "env:IPGW_PASSWORD", "file:/demo/campus"];
type Activity = "confirm" | "credentials" | { ip: string; interval: number };
const darkTheme = {
  background: "#111113", foreground: "#e4e4e7", cursor: "#a7f3d0", selectionBackground: "#344456",
  black: "#18181b", red: "#f87171", green: "#6ee7b7", yellow: "#fcd34d", blue: "#93c5fd",
  magenta: "#c4b5fd", cyan: "#67e8f9", white: "#d4d4d8", brightBlack: "#989ba5",
  brightRed: "#fda4af", brightGreen: "#a7f3d0", brightYellow: "#fde68a", brightBlue: "#bfdbfe",
  brightMagenta: "#ddd6fe", brightCyan: "#a5f3fc", brightWhite: "#fafafa",
};
const lightTheme = {
  background: "#ffffff", foreground: "#172034", cursor: "#047857", selectionBackground: "#dbeafe",
  black: "#111827", red: "#be123c", green: "#047857", yellow: "#92400e", blue: "#1d4ed8",
  magenta: "#7e22ce", cyan: "#0e7490", white: "#e2e8f0", brightBlack: "#536174",
  brightRed: "#dc2626", brightGreen: "#15803d", brightYellow: "#a16207", brightBlue: "#2563eb",
  brightMagenta: "#9333ea", brightCyan: "#0369a1", brightWhite: "#ffffff",
};
const currentTheme = () => document.documentElement.dataset.theme === "dark" ? darkTheme : lightTheme;
export function XtermCli({ ready, paused, selected, request }: Props) {
  const host = useRef<HTMLDivElement>(null);
  const shell = useRef<HTMLDivElement>(null);
  const [activity, setActivity] = useState<Activity>();
  const controls = useRef<{ focus(): void; run(command: string): void; cancel(): void; disconnect(): void } | null>(null);
  const [json, setJson] = useState(false);
  const jsonRef = useRef(false);
  const [loaded, setLoaded] = useState(false);
  const [failed, setFailed] = useState(false);
  const suspended = useRef(paused);
  const syncView = useRef<() => void>(undefined);

  // Do not recreate xterm when closing a document demo. Its history, input and
  // virtual files stay in the current article, and a late reply sees this flag.
  useLayoutEffect(() => {
    suspended.current = paused;
    syncView.current?.();
  }, [paused, selected]);

  useEffect(() => {
    if (!ready) return;
    let disposed = false;
    let cleanup: (() => void) | undefined;
    async function init() {
      const [{ Terminal }, { FitAddon }] = await Promise.all([import("@xterm/xterm"), import("@xterm/addon-fit")]);
      if (disposed || !host.current || !shell.current) return;
      const hadFocus = document.activeElement === host.current;
      const term = new Terminal({ theme: currentTheme(), fontFamily: "JetBrains Mono, Cascadia Code, Consolas, ui-monospace, monospace",
        fontSize: 13, lineHeight: 1, cursorBlink: true, cursorStyle: "bar", convertEol: true, screenReaderMode: true });
      const fit = new FitAddon();
      term.loadAddon(fit);
      term.open(host.current);
      // Recolour the existing buffer without recreating the terminal or losing its draft.
      const themeObserver = new MutationObserver(() => { term.options.theme = currentTheme(); });
      themeObserver.observe(document.documentElement, { attributes: true, attributeFilter: ["data-theme"] });
      term.textarea?.setAttribute("aria-label", "IPGW-Meta CLI 命令行");
      // Size the overview like a real wide terminal. Fit the terminal grid
      // before writing any ANSI cells, otherwise the banner wraps on load.
      const canvas = host.current;
      const box = canvas.parentElement!;
      const wide = matchMedia("(min-width: 1024px)");
      let started = false;
      function fitTerminal() {
        if (!box.clientWidth || !box.clientHeight) return;
        canvas.style.removeProperty("--scale");
        // If xterm opened in a closed document dialog, ask it to remeasure its cells.
        if (!started) term.resize(term.cols, term.rows);
        const available = fit.proposeDimensions()?.cols;
        if (!available) return;
        if (wide.matches && available < 96) canvas.style.setProperty("--scale", String(available / 96));
        fit.fit();
        if (!started) {
          started = true;
          enqueue(() => run("ipgw-meta logo --style " + randomStyle()));
          enqueue(() => run("ipgw-meta status"));
          setLoaded(true);
        }
      }
      // xterm reflows cells, not ANSI artwork. Retain only committed display
      // lines and references to generated banners, never drafts or requests.
      const lines: DisplayLine[] = [];
      let cols = term.cols;
      function display(entries: DisplayLine[]) {
        return entries.map(line => typeof line === "string" ? line : logoRows(line, cols).join("\n")).join("\n");
      }
      function print(output: string | DisplayLine[]) {
        const entries = typeof output === "string" ? [output] : output;
        const added = entries.flatMap<DisplayLine>(line => typeof line === "string" ? line.split("\n") : [line]);
        lines.push(...added);
        const limit = (term.options.scrollback ?? 0) + term.rows;
        if (lines.length > limit) lines.splice(0, lines.length - limit);
        term.writeln(typeof output === "string" ? output : display(output));
      }
      function commit(text: string) {
        term.write(eraseLine);
        print(prompt + text);
      }
      function clearScreen() {
        lines.length = 0;
        term.write(eraseScreen);
      }
      function reflow() {
        const previous = cols;
        cols = term.cols;
        if (previous !== cols && lines.some(line => typeof line !== "string" && logoRows(line, previous) !== logoRows(line, cols))) {
          term.writeln(eraseScreen + display(lines));
        }
        redraw(caret);
      }
      // xterm owns wheel scrolling, but its viewport isn't a native touch
      // scroller. Translate an engaged swipe using the displayed row height.
      const detachScroll = routePreviewScroll(shell.current, () => {
        const height = Math.max(1, canvas.getBoundingClientRect().height / term.rows);
        let remainder = 0;
        return (delta: number) => {
          remainder += delta;
          const lines = Math.trunc(remainder / height);
          if (lines) term.scrollLines(lines);
          remainder -= lines * height;
        };
      });
      let input = "";
      let caret = 0;
      let draft = "";
      const history: string[] = [];
      let index = 0;
      let queue = Promise.resolve();
      let waiting: { parsed: Parsed; question: Question } | undefined;
      let running: Parsed | undefined;
      let timer: number | undefined;
      let remaining: number | undefined;
      let due = 0;
      function scheduleCheck() {
        if (suspended.current) {
          if (timer !== undefined) {
            window.clearTimeout(timer);
            timer = undefined;
            remaining = Math.max(0, due - performance.now());
          }
          return;
        }
        if (!running || timer !== undefined || remaining === undefined) return;
        due = performance.now() + remaining;
        timer = window.setTimeout(() => {
          timer = remaining = undefined;
          enqueue(() => {
            if (!running) return;
            if (suspended.current) { remaining = 0; return; }
            return execute(running);
          });
        }, remaining);
      }
      syncView.current = () => {
        scheduleCheck();
        if (!suspended.current) fitTerminal();
      };
      function enqueue(action: () => void | Promise<void>) {
        queue = queue.then(() => { if (!disposed) return action(); });
      }
      function preview() {
        if (!waiting) return previewInput(input);
        const choices = waiting.question.field === "credentials" ? credentialChoices : ["yes", "no", "y", "n"];
        return choices.some(c => c.toLowerCase().startsWith(input.toLowerCase())) ? input : "•".repeat(Array.from(input).length);
      }
      // Keep an editable prompt on one physical row even after a narrow resize.
      function redraw(at = Array.from(input).length) {
        if (running) return;
        const cells = Math.max(1, term.cols - 4);
        const chars = Array.from(input);
        caret = Math.min(Math.max(0, at), chars.length);
        let start = Math.max(0, caret - cells);
        while (stringWidth(chars.slice(start, caret).join("")) > cells) start++;
        let end = Math.min(chars.length, start + cells);
        while (stringWidth(chars.slice(start, end).join("")) > cells) end--;
        const back = stringWidth(chars.slice(caret, end).join(""));
        term.write(eraseLine + prompt + (start ? "…" : "") + chars.slice(start, end).join("")
          + (back ? "\x1b[" + back + "D" : ""));
      }
      function edit(start: number, remove: number, text = "") {
        const chars = Array.from(input);
        const inserted = Array.from(text);
        if (chars.length + inserted.length > 1024) return;
        chars.splice(start, remove, ...inserted);
        input = chars.join("");
        input = preview();
        redraw(start + inserted.length);
      }
      function clearLine() {
        input = draft = "";
        caret = 0;
        index = history.length;
      }
      function finish() {
        window.clearTimeout(timer);
        timer = remaining = undefined;
        waiting = running = undefined;
        setActivity(undefined);
        clearLine();
        term.write(prompt);
      }
      function cancel() {
        const active = running ?? waiting?.parsed;
        if (!active?.json) {
          if (running) print("^C");
          else commit("^C");
        }
        if (active) {
          const reason = running ? "保活已停止，未执行注销。" : "已取消。";
          print(renderCommand({ ...active, code: "network", error: reason + " (130)" }));
        }
        finish();
      }
      async function execute(parsed: Parsed) {
        let reply: Reply | undefined;
        let error: string | undefined;
        if (parsed.command === "clear") clearScreen();
        if (parsed.request) {
          try { reply = await request(parsed); }
          catch { error = "演示请求未完成，请重试。"; }
        }
        if (disposed) return;
        if (reply && "question" in reply) {
          const { question } = reply;
          waiting = { parsed, question };
          setActivity(question.field === "credentials" ? "credentials" : "confirm");
          print(question.message + (question.field === "credentials" ? "\n" + credentialChoices.join(" / ") : " [y/N]"));
          term.write(prompt);
          return;
        }
        if (reply && !("fault" in reply) && reply.command === "keepalive run") {
          const { profile, ip, interval_seconds, outcome } = reply.data;
          if (!running) {
            running = { ...parsed, request: { ...parsed.request, profile, phase: "tick" } };
            setActivity({ ip, interval: interval_seconds });
            if (!parsed.json) print("保活已启动，按 Ctrl+C 停止。");
          }
          if (!parsed.json && (outcome !== "already_online" || !parsed.request?.phase))
            print(renderCommand(parsed, reply));
          // A deliberate disconnect does not postpone the next scheduled check.
          if (parsed.request?.phase !== "disconnect") {
            remaining = interval_seconds * 1000;
            scheduleCheck();
          }
          return;
        }
        const output = renderCommand(parsed, reply, error);
        if (output) print(output);
        finish();
      }
      async function answer(value: string) {
        if (!waiting) return;
        const { parsed, question } = waiting;
        const accepted = question.field === "credentials" ? credentialChoices.find(c => c === value) :
          /^y(es)?$/i.test(value) ? "y" : undefined;
        if (!accepted) return cancel();
        commit(accepted);
        const options = { ...parsed.request };
        if (question.field === "credentials") options.credentials = ["demo-9=" + accepted];
        else {
          options[question.field] = true;
          if (question.profile) options.profile = question.profile;
        }
        waiting = undefined;
        clearLine();
        await execute({ ...parsed, request: options });
      }
      async function run(line: string) {
        if (running) return;
        if (waiting) return answer(line.trim());
        const parsed = parseCommand(line, jsonRef.current);
        commit(parsed.command === "unknown" ? "" : line);
        if (line.trim() && parsed.command !== "unknown" && history.at(-1) !== line) history.push(line);
        clearLine();
        if (!line.trim()) return finish();
        await execute(parsed);
      }
      function complete() {
        if ("ipgw-meta ".startsWith(input) && input) { input = "ipgw-meta "; redraw(); return; }
        const prefix = input.match(/^ipgw(?:-meta)? /)?.[0] ?? "";
        const partial = input.slice(prefix.length);
        const matches = TAB_COMPLETIONS.filter(c => c.startsWith(partial));
        if (!matches.length) return;
        let common = matches[0];
        while (!matches.every(c => c.startsWith(common))) common = common.slice(0, -1);
        if (common === partial && matches.length > 1) {
          commit(prefix + common);
          print(matches.join("  "));
        }
        input = prefix + common;
        redraw();
      }
      const observer = new ResizeObserver(fitTerminal);
      observer.observe(box);
      wide.addEventListener("change", fitTerminal);
      const resize = term.onResize(() => enqueue(reflow));
      const keyboard = term.onData(data => enqueue(async () => {
        for (const key of data.match(/\x1b\[[0-?]*[ -/]*[@-~]|\x1bO.|\r\n|[^\p{Cc}\p{Cf}]+|[\s\S]/gu) ?? []) {
          if (disposed) break;
          if (key === "\x03") { cancel(); continue; }
          if (running) continue;
          switch (key) {
            case "\r\n": case "\r": case "\n": await run(input); break;
            case "\x7f": case "\b": if (caret) edit(caret - 1, 1); break;
            case "\x1b[3~": edit(caret, 1); break;
            case "\x1b[D": redraw(caret - 1); break;
            case "\x1b[C": redraw(caret + 1); break;
            case "\x1b[H": case "\x01": redraw(0); break;
            case "\x1b[F": case "\x05": redraw(); break;
            case "\x15": edit(0, caret); break;
            case "\x0b": edit(caret, input.length); break;
            case "\x1b[A": case "\x1b[B":
              if (waiting) break;
              if (index === history.length) draft = previewInput(input) === input ? input : "";
              index = Math.max(0, Math.min(history.length, index + (key.endsWith("A") ? -1 : 1)));
              input = history[index] ?? draft;
              redraw();
              break;
            case "\t": if (!waiting) complete(); break;
            case "\x0c": clearScreen(); redraw(caret); break;
            default:
              if (!/[\p{Cc}\p{Cf}]/u.test(key)) edit(caret, 0, key);
          }
        }
      }));
      // Suppress the terminal's native multi-command paste behavior.
      function paste(event: ClipboardEvent) {
        event.preventDefault();
        event.stopImmediatePropagation();
        const value = event.clipboardData?.getData("text/plain") ?? "";
        if (running || /[\p{Cc}\p{Cf}]/u.test(value) || value.length > 1024) return;
        edit(caret, 0, value);
      }
      canvas.addEventListener("paste", paste, true);
      controls.current = {
        focus: () => term.focus(),
        run: cmd => { term.focus(); enqueue(() => run(cmd)); },
        cancel: () => { term.focus(); enqueue(cancel); },
        disconnect: () => {
          term.focus();
          enqueue(() => {
            if (running) return execute({ ...running, request: { ...running.request, phase: "disconnect" } });
          });
        },
      };
      cleanup = () => {
        syncView.current = undefined;
        controls.current = null;
        detachScroll?.();
        canvas.removeEventListener("paste", paste, true);
        window.clearTimeout(timer);
        themeObserver.disconnect();
        observer.disconnect();
        wide.removeEventListener("change", fitTerminal);
        resize.dispose();
        keyboard.dispose();
        term.dispose();
      };
      fitTerminal();
      if (hadFocus) term.focus();
    }
    void init().catch(() => { if (!disposed) setFailed(true); });
    return () => { disposed = true; cleanup?.(); };
  }, [ready, request]);

  const chip = "cursor-pointer rounded-full border border-solid bg-transparent px-2 py-1 text-xs disabled:opacity-50";
  return <div ref={shell} className="flex h-full min-w-0 flex-col font-mono">
    <header className="flex flex-wrap items-center gap-2 border-0 border-b border-solid px-3 py-2 text-xs">
      <span aria-hidden="true" className="flex gap-1"><i className="size-2 rounded-full bg-rose-400/75"/><i className="size-2 rounded-full bg-amber-300/75"/><i className="size-2 rounded-full bg-emerald-400/75"/></span>
      <span className="mr-auto">IPGW-Meta CLI 模拟 <span className="hidden sm:inline">{VERSION}</span></span>
      <button type="button" className={chip} disabled={!loaded || !!activity} onClick={() => controls.current?.run("help")}>help</button>
      <button type="button" className={chip} aria-pressed={json} disabled={!!activity}
        onClick={() => { jsonRef.current = !jsonRef.current; setJson(jsonRef.current); controls.current?.focus(); }}>--json</button>
      <button type="button" title="清屏" aria-label="清屏" className={chip} disabled={!loaded || !!activity} onClick={() => controls.current?.run("clear")}><Eraser size={14}/></button>
    </header>
    {failed && <p role="alert">终端加载失败，请刷新页面。</p>}
    <div className="terminal-body"><div ref={host} tabIndex={-1}/></div>
    <div role="group" aria-label="终端快捷命令" className="flex flex-wrap gap-1 border-0 border-t border-solid px-3 py-2">
      {typeof activity === "object" ? <>
        <span className="mr-auto self-center text-xs" role="status">保活中 · {activity.ip} · {activity.interval}s</span>
        <button type="button" className={chip} onClick={() => controls.current?.disconnect()}>模拟断线</button>
        <button type="button" className={chip} onClick={() => controls.current?.cancel()}>停止保活</button>
      </> : activity ? <>
        {activity === "confirm"
          ? <button type="button" className={chip} onClick={() => controls.current?.run("y")}>确认</button>
          : credentialChoices.map(choice => <button type="button" key={choice} className={chip}
              onClick={() => controls.current?.run(choice)}>{choice}</button>)}
        <button type="button" className={chip} onClick={() => controls.current?.cancel()}>取消</button>
      </> : <>{shortcuts.map(cmd => <button key={cmd} type="button" className={chip} data-shortcut={cmd} disabled={!loaded || !!activity}
        onClick={() => controls.current?.run("ipgw-meta " + cmd + (jsonRef.current ? " --json" : ""))}>{cmd}</button>)}
        <button type="button" className={chip} data-shortcut="keepalive" disabled={!loaded}
          title={exampleRun} onClick={() => controls.current?.run("ipgw-meta " + exampleRun + (jsonRef.current ? " --json" : ""))}>保活演示</button>
      </>}
    </div>
  </div>;
}
