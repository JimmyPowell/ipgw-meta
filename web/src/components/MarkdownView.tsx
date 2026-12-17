import React from "react";

function isSafeHttpUrl(raw: string): boolean {
  try {
    const u = new URL(raw);
    return u.protocol === "https:" || u.protocol === "http:";
  } catch {
    return false;
  }
}

/**
 * Renders inline Markdown safely into React nodes (no dangerouslySetInnerHTML).
 * Supports inline code, links, bare HTTPS URLs, bold, strikethrough, and italic.
 */
function renderInline(text: string, keyPrefix: string): React.ReactNode[] {
  const nodes: React.ReactNode[] = [];
  const tokenRe =
    /(`[^`]+`|\[[^\]]+\]\((https?:\/\/[^\s)]+)\)|https?:\/\/[^\s<>()]+|\*\*[^*]+\*\*|~~[^~]+~~|\*[^*\n]+\*)/g;

  let lastIndex = 0;
  let match: RegExpExecArray | null;
  let partIdx = 0;

  while ((match = tokenRe.exec(text)) !== null) {
    if (match.index > lastIndex) {
      nodes.push(text.slice(lastIndex, match.index));
    }
    const token = match[0];
    const key = `${keyPrefix}-${partIdx++}`;

    if (token.startsWith("`") && token.endsWith("`")) {
      nodes.push(
        <code
          key={key}
          className="rounded bg-muted/80 px-1 py-0.5 font-mono text-meta text-foreground break-all"
        >
          {token.slice(1, -1)}
        </code>
      );
    } else if (token.startsWith("[")) {
      const linkMatch = /^\[([^\]]+)\]\((https?:\/\/[^\s)]+)\)$/.exec(token);
      if (linkMatch && isSafeHttpUrl(linkMatch[2])) {
        nodes.push(
          <a
            key={key}
            href={linkMatch[2]}
            target="_blank"
            rel="noreferrer noopener"
            className="text-primary underline decoration-primary/40 underline-offset-2 hover:decoration-primary break-all"
          >
            {renderInline(linkMatch[1], `${key}-lbl`)}
          </a>
        );
      } else {
        nodes.push(token);
      }
    } else if (token.startsWith("http://") || token.startsWith("https://")) {
      const cleaned = token.replace(/[.,;:!?)]+$/, "");
      const trailing = token.slice(cleaned.length);
      if (isSafeHttpUrl(cleaned)) {
        nodes.push(
          <React.Fragment key={key}>
            <a
              href={cleaned}
              target="_blank"
              rel="noreferrer noopener"
              className="text-primary underline decoration-primary/40 underline-offset-2 hover:decoration-primary break-all"
            >
              {cleaned}
            </a>
            {trailing}
          </React.Fragment>
        );
      } else {
        nodes.push(token);
      }
    } else if (token.startsWith("**") && token.endsWith("**")) {
      nodes.push(
        <strong key={key} className="font-semibold text-foreground">
          {renderInline(token.slice(2, -2), `${key}-b`)}
        </strong>
      );
    } else if (token.startsWith("~~") && token.endsWith("~~")) {
      nodes.push(
        <del key={key} className="opacity-70">
          {renderInline(token.slice(2, -2), `${key}-d`)}
        </del>
      );
    } else if (token.startsWith("*") && token.endsWith("*")) {
      nodes.push(
        <em key={key} className="italic">
          {renderInline(token.slice(1, -1), `${key}-i`)}
        </em>
      );
    } else {
      nodes.push(token);
    }

    lastIndex = tokenRe.lastIndex;
  }

  if (lastIndex < text.length) {
    nodes.push(text.slice(lastIndex));
  }
  return nodes;
}

type AlertKind = "NOTE" | "TIP" | "IMPORTANT" | "WARNING" | "CAUTION";

const ALERT_STYLES: Record<AlertKind, { label: string; border: string; bg: string; title: string }> = {
  NOTE: {
    label: "提示",
    border: "border-sky-500/50",
    bg: "bg-sky-500/10",
    title: "text-sky-600 dark:text-sky-400",
  },
  TIP: {
    label: "建议",
    border: "border-emerald-500/50",
    bg: "bg-emerald-500/10",
    title: "text-emerald-600 dark:text-emerald-400",
  },
  IMPORTANT: {
    label: "重要",
    border: "border-violet-500/50",
    bg: "bg-violet-500/10",
    title: "text-violet-600 dark:text-violet-400",
  },
  WARNING: {
    label: "注意",
    border: "border-amber-500/50",
    bg: "bg-amber-500/10",
    title: "text-amber-600 dark:text-amber-400",
  },
  CAUTION: {
    label: "警告",
    border: "border-red-500/50",
    bg: "bg-red-500/10",
    title: "text-red-600 dark:text-red-400",
  },
};

function parseTableRow(line: string): string[] {
  const trimmed = line.trim().replace(/^\|/, "").replace(/\|$/, "");
  return trimmed.split("|").map((c) => c.trim());
}

function isTableSeparator(line: string): boolean {
  const t = line.trim();
  if (!t.includes("-")) return false;
  return /^\|?(\s*:?-{3,}:?\s*\|)+\s*:?-{3,}:?\s*\|?$/.test(t);
}

export function MarkdownView({
  content,
  className = "",
}: {
  content: string;
  className?: string;
}) {
  const lines = content.replace(/\r\n/g, "\n").replace(/\r/g, "\n").split("\n");
  const blocks: React.ReactNode[] = [];
  let i = 0;

  while (i < lines.length) {
    const rawLine = lines[i];
    const trimmed = rawLine.trim();

    if (!trimmed) {
      i++;
      continue;
    }

    // Fenced code block
    if (trimmed.startsWith("```") || trimmed.startsWith("~~~")) {
      const fence = trimmed.slice(0, 3);
      const lang = trimmed.slice(3).trim();
      const codeLines: string[] = [];
      i++;
      while (i < lines.length && !lines[i].trim().startsWith(fence)) {
        codeLines.push(lines[i]);
        i++;
      }
      if (i < lines.length) i++;
      blocks.push(
        <div
          key={`code-${i}`}
          className="rounded-md border border-border/80 bg-background/80 overflow-x-auto"
        >
          {lang && (
            <div className="border-b border-border/60 px-2.5 py-1 font-mono text-[0.6875rem]/4 uppercase tracking-wide text-muted-foreground">
              {lang}
            </div>
          )}
          <pre className="p-2.5 font-mono text-meta leading-relaxed text-foreground/90 whitespace-pre">
            {codeLines.join("\n")}
          </pre>
        </div>
      );
      continue;
    }

    // Horizontal rule
    if (/^(---|\*\*\*|___)\s*$/.test(trimmed)) {
      blocks.push(<hr key={`hr-${i}`} className="border-border/70 my-1.5" />);
      i++;
      continue;
    }

    // Headings (# .. ####)
    const headingMatch = /^(#{1,4})\s+(.+)$/.exec(trimmed);
    if (headingMatch) {
      const level = headingMatch[1].length;
      const title = headingMatch[2].trim();
      const headingClass =
        level <= 2
          ? "text-base font-semibold text-foreground pt-1"
          : "text-sm font-semibold text-foreground pt-0.5";
      blocks.push(
        <div key={`h-${i}`} className={headingClass}>
          {renderInline(title, `h-${i}`)}
        </div>
      );
      i++;
      continue;
    }

    // Blockquote / GitHub Alert
    if (trimmed.startsWith(">")) {
      const quoteLines: string[] = [];
      const startIdx = i;
      while (i < lines.length && lines[i].trim().startsWith(">")) {
        quoteLines.push(lines[i].trim().replace(/^>\s?/, ""));
        i++;
      }
      const alertMatch = /^\[!(NOTE|TIP|IMPORTANT|WARNING|CAUTION)\]\s*$/i.exec(
        quoteLines[0] || ""
      );
      if (alertMatch) {
        const kind = alertMatch[1].toUpperCase() as AlertKind;
        const style = ALERT_STYLES[kind];
        const bodyLines = quoteLines.slice(1).filter((l) => l.trim() !== "");
        blocks.push(
          <div
            key={`alert-${startIdx}`}
            className={`rounded-md border-l-2 ${style.border} ${style.bg} px-3 py-2 space-y-1`}
          >
            <div className={`text-meta font-semibold ${style.title}`}>{style.label}</div>
            {bodyLines.map((line, idx) => (
              <p key={idx} className="leading-relaxed text-muted-foreground">
                {renderInline(line, `alert-${startIdx}-${idx}`)}
              </p>
            ))}
          </div>
        );
      } else {
        blocks.push(
          <blockquote
            key={`bq-${startIdx}`}
            className="border-l-2 border-border pl-3 py-0.5 space-y-1 text-muted-foreground"
          >
            {quoteLines.map((line, idx) => (
              <p key={idx} className="leading-relaxed">
                {renderInline(line, `bq-${startIdx}-${idx}`)}
              </p>
            ))}
          </blockquote>
        );
      }
      continue;
    }

    // GFM Table
    if (
      trimmed.includes("|") &&
      i + 1 < lines.length &&
      isTableSeparator(lines[i + 1])
    ) {
      const startIdx = i;
      const headers = parseTableRow(lines[i]);
      i += 2;
      const rows: string[][] = [];
      while (i < lines.length && lines[i].trim().includes("|") && lines[i].trim() !== "") {
        rows.push(parseTableRow(lines[i]));
        i++;
      }
      blocks.push(
        <div
          key={`tbl-${startIdx}`}
          className="overflow-x-auto rounded-md border border-border/80"
        >
          <table className="w-full text-left border-collapse text-meta">
            <thead>
              <tr className="border-b border-border bg-muted/50">
                {headers.map((cell, ci) => (
                  <th key={ci} className="px-2.5 py-1.5 font-medium text-foreground whitespace-nowrap">
                    {renderInline(cell, `th-${startIdx}-${ci}`)}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody className="divide-y divide-border/60">
              {rows.map((row, ri) => (
                <tr key={ri}>
                  {headers.map((_, ci) => (
                    <td key={ci} className="px-2.5 py-1.5 text-muted-foreground">
                      {renderInline(row[ci] ?? "", `td-${startIdx}-${ri}-${ci}`)}
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      );
      continue;
    }

    // Unordered list
    if (/^[-*+]\s+/.test(trimmed)) {
      const startIdx = i;
      const items: { indent: number; text: string }[] = [];
      while (i < lines.length) {
        const m = /^(\s*)[-*+]\s+(.+)$/.exec(lines[i]);
        if (!m) break;
        items.push({ indent: Math.min(2, Math.floor(m[1].length / 2)), text: m[2] });
        i++;
      }
      blocks.push(
        <ul key={`ul-${startIdx}`} className="space-y-1.5">
          {items.map((item, idx) => {
            // Short release notes use a leading bold label. Older Markdown keeps its bullets.
            const change = /^\*\*(新增|改进|修复)\*\*\s+(.+)$/.exec(item.text);
            return (
              <li
                key={idx}
                style={item.indent > 0 ? { paddingLeft: `${item.indent * 12}px` } : undefined}
                className="flex items-start gap-2 leading-relaxed"
              >
                {change ? (
                  <span className={`mt-0.5 shrink-0 rounded-md px-1.5 text-xs font-medium leading-[1.125rem] ${
                    change[1] === "新增"
                      ? "bg-emerald-500/10 text-emerald-800 dark:text-emerald-300"
                      : change[1] === "改进"
                        ? "bg-sky-500/10 text-sky-800 dark:text-sky-300"
                        : "bg-muted text-muted-foreground"
                  }`}>
                    {change[1]}
                  </span>
                ) : (
                  <span className="mt-[7px] h-1 w-1 shrink-0 rounded-full bg-muted-foreground/70" />
                )}
                <span className={`min-w-0 flex-1 break-words ${change ? "text-foreground" : "text-muted-foreground"}`}>
                  {renderInline(change?.[2] ?? item.text, `ul-${startIdx}-${idx}`)}
                </span>
              </li>
            );
          })}
        </ul>
      );
      continue;
    }

    // Ordered list
    if (/^\d+\.\s+/.test(trimmed)) {
      const startIdx = i;
      const items: { num: string; text: string }[] = [];
      while (i < lines.length) {
        const m = /^\s*(\d+)\.\s+(.+)$/.exec(lines[i]);
        if (!m) break;
        items.push({ num: m[1], text: m[2] });
        i++;
      }
      blocks.push(
        <ol key={`ol-${startIdx}`} className="space-y-1">
          {items.map((item, idx) => (
            <li
              key={idx}
              className="flex items-start gap-1.5 leading-relaxed text-muted-foreground"
            >
              <span className="shrink-0 font-mono text-meta text-muted-foreground/80">
                {item.num}.
              </span>
              <span className="min-w-0 flex-1 break-words">
                {renderInline(item.text, `ol-${startIdx}-${idx}`)}
              </span>
            </li>
          ))}
        </ol>
      );
      continue;
    }

    // Regular paragraph (merge consecutive plain text lines)
    const startIdx = i;
    const paraLines: string[] = [];
    while (i < lines.length) {
      const t = lines[i].trim();
      if (
        !t ||
        t.startsWith("```") ||
        t.startsWith("~~~") ||
        t.startsWith(">") ||
        /^(#{1,4})\s+/.test(t) ||
        /^[-*+]\s+/.test(t) ||
        /^\d+\.\s+/.test(t) ||
        /^(---|\*\*\*|___)\s*$/.test(t)
      ) {
        break;
      }
      paraLines.push(t);
      i++;
    }
    blocks.push(
      <p key={`p-${startIdx}`} className="leading-relaxed text-muted-foreground break-words">
        {paraLines.map((line, idx) => (
          <React.Fragment key={idx}>
            {idx > 0 && <br />}
            {renderInline(line, `p-${startIdx}-${idx}`)}
          </React.Fragment>
        ))}
      </p>
    );
  }

  return <div className={`space-y-2 text-note ${className}`}>{blocks}</div>;
}
