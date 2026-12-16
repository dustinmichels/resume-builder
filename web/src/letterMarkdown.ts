// A letter's blocks as the Markdown body the editor shows: the same syntax as
// the body of its file (encodeLetter and decodeLetterFile in server/letters.go,
// which this mirrors): paragraphs separated by blank lines, `## ` subheadings,
// `- ` bullets, and a `\` before a line that would otherwise read as structure.
import { newLetterBlock } from "./factory";
import type { LetterBlock } from "./types";

// Go's \s is [\t\n\f\r ]; JS's is wider.
const ESCAPABLE = /^(#|>|=|\\|[-+*]([\t\n\f\r ]|$)|\d+[.)]([\t\n\f\r ]|$))/;
export const HEADING = /^#{1,6}(?:[\t\n\f\r ]+(.*?))?[\t\n\f\r ]*$/;
export const BULLET = /^[-+*][\t\n\f\r ]+(.*)$/;

const escapeLines = (s: string, indent: string) =>
  s
    .split("\n")
    .map((line, i) => (i ? indent : "") + (ESCAPABLE.test(line) ? `\\${line}` : line))
    .join("\n");

const unescapeLine = (s: string) =>
  s.startsWith("\\") && ESCAPABLE.test(s.slice(1)) ? s.slice(1) : s;

/** The body Markdown of `blocks`. Empty blocks are left out, as in the file. */
export function blocksToMarkdown(blocks: readonly LetterBlock[]): string {
  const out: string[] = [];
  for (const b of blocks) {
    if (b.kind === "heading") {
      if (b.text.trim()) out.push(`## ${b.text.trim().split(/\s+/).join(" ")}`);
    } else if (b.kind === "bullets") {
      const items = b.items.filter((it) => it.trim()).map((it) => `- ${escapeLines(it, "  ")}`);
      if (items.length) out.push(items.join("\n"));
    } else if (b.text.trim()) out.push(escapeLines(b.text, ""));
  }
  return out.join("\n\n");
}

/**
 * Parses body Markdown into blocks, with the offset each block starts at.
 * Blocks keep the ids of `prev` by position, so editors keyed on them stay put.
 */
export function markdownToBlocks(md: string, prev: readonly LetterBlock[] = []) {
  const blocks: LetterBlock[] = [];
  const starts: number[] = [];
  let cur: LetterBlock | null = null;
  const start = <T extends LetterBlock>(b: T, at: number) => {
    b.id = prev[blocks.length]?.id ?? newLetterBlock(b.kind).id;
    blocks.push(b);
    starts.push(at);
    return b;
  };
  let pos = 0;
  for (const line of md.split("\n")) {
    const at = pos;
    pos += line.length + 1;
    let m: RegExpExecArray | null;
    if (!line.trim()) cur = null;
    else if ((m = HEADING.exec(line))) {
      cur = null;
      start({ id: "", kind: "heading", text: m[1] ?? "" }, at);
    } else if ((m = BULLET.exec(line))) {
      if (cur?.kind !== "bullets") cur = start({ id: "", kind: "bullets", items: [] }, at);
      cur.items.push(unescapeLine(m[1]!));
    } else if (cur?.kind === "bullets" && line.startsWith("  ")) {
      cur.items[cur.items.length - 1] += `\n${unescapeLine(line.replace(/^ +/, ""))}`;
    } else if (cur?.kind === "paragraph") cur.text += `\n${unescapeLine(line)}`;
    else cur = start({ id: "", kind: "paragraph", text: unescapeLine(line) }, at);
  }
  return { blocks, starts };
}
