import { ExactNumber, exactOrNumber, parseJSONDigits, stringifyJSON } from "./json";

export type Format = "json" | "yaml" | "csv" | "xml";

type Obj = Record<string, unknown>;

/** container is an object or array a writer descends into; an ExactNumber is a scalar. */
const container = (v: unknown): v is object => typeof v === "object" && v !== null && !(v instanceof ExactNumber);

/* ---------- YAML ---------- */

const plain = /^[A-Za-z_][\w .\-/]*$/;
const reserved = /^(true|false|null|yes|no|on|off|~)$/i;

function yamlScalar(v: unknown): string {
  if (v === null || v === undefined) return "null";
  if (v instanceof ExactNumber) return v.raw;
  if (typeof v === "number" || typeof v === "boolean") return String(v);
  const s = String(v);
  if (s === "" || reserved.test(s) || !plain.test(s) || /^\s|\s$/.test(s) || !Number.isNaN(Number(s))) {
    return JSON.stringify(s);
  }

  return s;
}

/** toYaml writes a JSON-compatible value as block-style YAML. */
export function toYaml(value: unknown, depth = 0): string {
  const pad = "  ".repeat(depth);
  if (Array.isArray(value)) {
    if (value.length === 0) return `${pad}[]\n`;

    return value
      .map((item) => {
        if (container(item) && !(Array.isArray(item) && item.length === 0)) {
          const inner = toYaml(item, depth + 1);
          const trimmed = inner.slice(2 * (depth + 1));

          return `${pad}- ${trimmed}`;
        }

        return `${pad}- ${Array.isArray(item) ? "[]" : yamlScalar(item)}\n`;
      })
      .join("");
  }
  if (container(value)) {
    const entries = Object.entries(value as Obj);
    if (entries.length === 0) return `${pad}{}\n`;

    return entries
      .map(([k, v]) => {
        const key = yamlScalar(k);
        if (container(v) && !(Array.isArray(v) ? v.length === 0 : Object.keys(v).length === 0)) {
          return `${pad}${key}:\n${toYaml(v, depth + 1)}`;
        }
        if (Array.isArray(v)) return `${pad}${key}: []\n`;
        if (container(v)) return `${pad}${key}: {}\n`;

        return `${pad}${key}: ${yamlScalar(v)}\n`;
      })
      .join("");
  }

  return `${pad}${yamlScalar(value)}\n`;
}

function parseYamlScalar(raw: string): unknown {
  const s = raw.trim();
  if (s === "" || s === "~" || /^null$/i.test(s)) return null;
  if (/^(true|false)$/i.test(s)) return s.toLowerCase() === "true";
  if (/^[-+]?(\d+\.?\d*|\.\d+)([eE][-+]?\d+)?$/.test(s)) return exactOrNumber(s);
  if (s.startsWith('"') || s.startsWith("[") || s.startsWith("{")) {
    try {
      return JSON.parse(s) as unknown;
    } catch {
      throw new Error(`cannot read the value ${s}`);
    }
  }
  if (s.startsWith("'") && s.endsWith("'")) return s.slice(1, -1).replace(/''/g, "'");

  return s;
}

interface YLine {
  indent: number;
  text: string;
}

/** fromYaml reads the block-style YAML subset configuration files use:
 *  mappings, sequences, comments, and quoted, flow or plain scalars. Anchors,
 *  tags, multi-line scalars and multiple documents are refused. */
export function fromYaml(text: string): unknown {
  const lines: YLine[] = [];
  for (const rawLine of text.replace(/\r\n/g, "\n").split("\n")) {
    if (/^\s*(#.*)?$/.test(rawLine) || rawLine.trim() === "---") continue;
    if (/[|>][+-]?\s*$/.test(rawLine) || /(^|\s)[&*!]\w/.test(rawLine.replace(/"[^"]*"/g, ""))) {
      throw new Error("anchors, tags and multi-line scalars are not supported");
    }
    const stripped = rawLine.replace(/\s+#.*$/, (m, off: number) => (rawLine.slice(0, off).includes('"') ? m : ""));
    lines.push({ indent: stripped.length - stripped.trimStart().length, text: stripped.trim() });
  }
  if (lines.length === 0) return null;

  let i = 0;
  const block = (indent: number): unknown => {
    if (lines[i]!.text.startsWith("- ") || lines[i]!.text === "-") return seq(indent);
    if (/^("[^"]*"|[^:]+?):(\s|$)/.test(lines[i]!.text)) return map(indent);

    return parseYamlScalar(lines[i++]!.text);
  };
  const child = (parent: number): unknown => {
    const next = lines[i];
    if (!next || next.indent <= parent) return null;

    return block(next.indent);
  };
  const seq = (indent: number): unknown[] => {
    const out: unknown[] = [];
    while (i < lines.length && lines[i]!.indent === indent && lines[i]!.text.startsWith("-")) {
      const rest = lines[i]!.text.slice(1).trim();
      if (rest === "") {
        i++;
        out.push(child(indent));
      } else if (/^("[^"]*"|[^:{["]+?):(\s|$)/.test(rest)) {
        lines[i] = { indent: indent + 2, text: rest };
        out.push(map(indent + 2));
      } else {
        i++;
        out.push(parseYamlScalar(rest));
      }
    }

    return out;
  };
  const map = (indent: number): Obj => {
    const out: Obj = {};
    while (i < lines.length && lines[i]!.indent === indent) {
      const m = /^("[^"]*"|[^:]+?):(?:\s+(.*))?$/.exec(lines[i]!.text);
      if (!m) throw new Error(`cannot read the line "${lines[i]!.text}"`);
      const key = m[1]!.startsWith('"') ? (JSON.parse(m[1]!) as string) : m[1]!;
      const rest = m[2];
      i++;
      if (rest === undefined || rest === "") {
        const next = lines[i];
        // A sequence may sit at the same indent as its key.
        if (next && next.indent === indent && next.text.startsWith("-")) out[key] = seq(indent);
        else out[key] = child(indent);
      } else {
        out[key] = parseYamlScalar(rest);
      }
    }

    return out;
  };

  const value = block(lines[0]!.indent);
  if (i < lines.length) throw new Error(`unexpected indentation near "${lines[i]!.text}"`);

  return value;
}

/* ---------- CSV ---------- */

interface CsvRecord {
  /** line is where the record starts, counted from 1. */
  line: number;
  fields: string[];
}

function readCSV(text: string, delimiter: string): CsvRecord[] {
  const rows: CsvRecord[] = [];
  let line = 1;
  let start = 1;
  let row: string[] = [];
  let field = "";
  let quoted = false;
  // pending marks a last record without a newline, even when it is only "".
  let pending = false;
  const src = text.replace(/^﻿/, "");
  for (let i = 0; i < src.length; i++) {
    const c = src[i]!;
    pending = c !== "\n" && c !== "\r";
    if (quoted) {
      if (c === '"' && src[i + 1] === '"') {
        field += '"';
        i++;
      } else if (c === '"') {
        quoted = false;
      } else {
        if (c === "\n") line++;
        field += c;
      }
    } else if (c === '"') {
      quoted = true;
    } else if (c === delimiter) {
      row.push(field);
      field = "";
    } else if (c === "\n" || c === "\r") {
      if (c === "\r" && src[i + 1] === "\n") i++;
      row.push(field);
      rows.push({ line: start, fields: row });
      start = ++line;
      row = [];
      field = "";
    } else {
      field += c;
    }
  }
  if (quoted) throw new Error("a quoted field is never closed");
  if (pending) {
    row.push(field);
    rows.push({ line: start, fields: row });
  }

  return rows;
}

/** parseCSV reads RFC 4180 CSV into rows; delimiter is one character. */
export function parseCSV(text: string, delimiter = ","): string[][] {
  return readCSV(text, delimiter).map((r) => r.fields);
}

function cellText(v: unknown): string {
  if (v === null || v === undefined) return "";
  if (v instanceof ExactNumber) return v.raw;

  return typeof v === "object" ? stringifyJSON(v) : String(v);
}

const plainNumber = /^[+-]?(\d+(\.\d*)?|\.\d+)([eE][+-]?\d+)?$/;

/** isFormula reports a cell that Excel or LibreOffice would run. */
const isFormula = (cell: string): boolean => /^[=+\-@\t\r]/.test(cell) && !plainNumber.test(cell);

/** csvTable is the header, the union of the keys, followed by the rows. */
function csvTable(value: unknown): string[][] {
  const rows = Array.isArray(value) ? value : [value];
  const header: string[] = [];
  for (const r of rows) {
    if (!container(r) || Array.isArray(r)) throw new Error("CSV needs an array of objects");
    for (const k of Object.keys(r)) if (!header.includes(k)) header.push(k);
  }

  return [header, ...rows.map((r) => header.map((k) => cellText((r as Obj)[k])))];
}

/** formulaCells counts the cells of the CSV of value that a spreadsheet would run. */
export function formulaCells(value: unknown): number {
  return csvTable(value).flat().filter(isFormula).length;
}

/** toCSV writes an array of objects as CSV, with the union of keys as header.
 *  safe prefixes formula-like cells with an apostrophe, which changes them, so
 *  it is only done when asked for. */
export function toCSV(value: unknown, delimiter = ",", safe = false): string {
  const table = csvTable(value);
  const cell = (raw: string): string => {
    const s = safe && isFormula(raw) ? `'${raw}` : raw;
    // An empty cell alone on its line would read as a blank line.
    const quote =
      s.includes('"') || s.includes("\n") || s.includes("\r") || s.includes(delimiter) || (s === "" && table[0]!.length === 1);

    return quote ? `"${s.replace(/"/g, '""')}"` : s;
  };

  return table.map((r) => r.map(cell).join(delimiter)).join("\n");
}

/** fromCSV reads CSV with a header row into an array of objects. It refuses what
 *  would lose a value: a column named twice, or a row whose width is not the
 *  header's. */
export function fromCSV(text: string, delimiter = ","): Obj[] {
  const [first, ...rows] = readCSV(text, delimiter);
  if (!first) return [];
  const header = first.fields;
  const twice = header.find((h, i) => header.indexOf(h) !== i);
  if (twice !== undefined) throw new Error(`Line 1, column 1: The column ${JSON.stringify(twice)} appears twice.`);
  // Blank lines at the end of a table of several columns are not rows.
  while (header.length > 1 && rows.at(-1)?.fields.length === 1 && rows.at(-1)!.fields[0] === "") rows.pop();

  return rows.map(({ line, fields }) => {
    if (fields.length !== header.length) {
      throw new Error(`Line ${line}, column 1: This row has ${fields.length} values and the header has ${header.length}.`);
    }

    return Object.fromEntries(header.map((h, i) => [h, fields[i]!]));
  });
}

/* ---------- XML ---------- */

const esc = (s: string): string =>
  s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");

const xmlName = /^[\p{L}_][\p{L}\p{N}_.-]*(:[\p{L}_][\p{L}\p{N}_.-]*)?$/u;

/** checkName refuses a key XML cannot spell: renaming it would lose it. */
function checkName(name: string, kind: "element" | "attribute"): string {
  if (!xmlName.test(name)) throw new Error(`${JSON.stringify(name)} cannot be an XML ${kind} name.`);

  return name;
}

// Anything outside the Char production of XML 1.0, a lone surrogate included.
const illegalXml = /[^\t\n\r\u0020-\uD7FF\uE000-\uFFFD\u{10000}-\u{10FFFF}]/u;

/** xmlText escapes a single value; null is empty. No escape can spell a character
 *  XML lacks, so one is refused. */
function xmlText(v: unknown): string {
  const s = v === null || v === undefined ? "" : String(v);
  const bad = illegalXml.exec(s);
  if (bad) {
    const code = bad[0].codePointAt(0)!.toString(16).toUpperCase().padStart(4, "0");
    throw new Error(`XML cannot hold the character U+${code}.`);
  }

  return esc(s);
}

/** singleText is xmlText for an attribute or "#text", which hold one value. */
function singleText(key: string, v: unknown): string {
  if (container(v)) throw new Error(`${JSON.stringify(key)} must be a single value to be written in XML.`);

  return xmlText(v);
}

function xmlNode(name: string, v: unknown, depth: number): string {
  const pad = "  ".repeat(depth);
  const n = checkName(name, "element");
  if (Array.isArray(v)) {
    // Repeating the name is how XML spells a list, which leaves no spelling for
    // a list inside one.
    if (v.some(Array.isArray)) throw new Error("XML cannot hold a list inside a list.");
    // An empty list keeps its name, as an empty element.
    if (v.length === 0) return xmlNode(name, "", depth);

    return v.map((x) => xmlNode(name, x, depth)).join("");
  }
  if (container(v)) {
    const o = v as Obj;
    const attrs = Object.entries(o)
      .filter(([k]) => k.startsWith("@"))
      .map(([k, x]) => ` ${checkName(k.slice(1), "attribute")}="${singleText(k, x)}"`)
      .join("");
    const kids = Object.entries(o).filter(([k]) => !k.startsWith("@") && k !== "#text");
    const text = singleText("#text", o["#text"]);
    if (kids.length === 0) return `${pad}<${n}${attrs}>${text}</${n}>\n`;

    return `${pad}<${n}${attrs}>${text}\n${kids.map(([k, x]) => xmlNode(k, x, depth + 1)).join("")}${pad}</${n}>\n`;
  }

  return `${pad}<${n}>${xmlText(v)}</${n}>\n`;
}

/** toXML writes a value as XML. Keys starting with "@" become attributes and
 *  "#text" is the element's text, the convention fromXML reads back. */
export function toXML(value: unknown, root = "root"): string {
  // A document has one root element, so a top-level array goes inside it.
  const body = Array.isArray(value) ? { item: value } : value;

  return `<?xml version="1.0" encoding="UTF-8"?>\n${xmlNode(root, body, 0)}`;
}

const unesc = (s: string): string =>
  s.replace(/&lt;/g, "<").replace(/&gt;/g, ">").replace(/&quot;/g, '"').replace(/&apos;/g, "'").replace(/&amp;/g, "&");

/** fromXML reads XML into a value: repeated siblings become an array,
 *  attributes get an "@" prefix and mixed text is "#text". DTDs are refused. */
export function fromXML(text: string): unknown {
  if (/<!DOCTYPE|<!ENTITY/i.test(text)) throw new Error("DOCTYPE and entity declarations are not supported");
  const src = text.replace(/<\?[\s\S]*?\?>/g, "").replace(/<!--[\s\S]*?-->/g, "");
  const re = /<(\/?)([\p{L}_][\p{L}\p{N}_.:-]*)([^>]*?)(\/?)>|([^<]+)/gu;
  const root: Obj = {};
  const stack: { name: string; node: Obj; text: string }[] = [{ name: "", node: root, text: "" }];
  let m: RegExpExecArray | null;
  while ((m = re.exec(src))) {
    const top = stack[stack.length - 1]!;
    if (m[5] !== undefined) {
      top.text += m[5];
      continue;
    }
    const [, closing, name, attrText, selfClosing] = m as unknown as [string, string, string, string, string];
    if (closing) {
      if (name !== top.name) throw new Error(`</${name}> does not close <${top.name}>`);
      stack.pop();
      const t = unesc(top.text.trim());
      const keys = Object.keys(top.node);
      const value: unknown = keys.length === 0 ? t : t ? { ...top.node, "#text": t } : top.node;
      attach(stack[stack.length - 1]!.node, name, value);
      continue;
    }
    const node: Obj = {};
    for (const a of attrText.matchAll(/([\p{L}\p{N}_:.-]+)\s*=\s*("([^"]*)"|'([^']*)')/gu)) {
      node[`@${a[1]}`] = unesc(a[3] ?? a[4] ?? "");
    }
    if (selfClosing) {
      attach(top.node, name, Object.keys(node).length ? node : "");
    } else {
      stack.push({ name, node, text: "" });
    }
  }
  if (stack.length !== 1) throw new Error(`<${stack[stack.length - 1]!.name}> is never closed`);

  const keys = Object.keys(root);
  if (keys.length !== 1) throw new Error("an XML document needs exactly one root element");

  return root[keys[0]!];
}

function attach(parent: Obj, name: string, value: unknown): void {
  if (!Object.hasOwn(parent, name)) parent[name] = value;
  else if (Array.isArray(parent[name])) (parent[name] as unknown[]).push(value);
  else parent[name] = [parent[name], value];
}

/* ---------- entry points ---------- */

/** parseAs reads text in a format into a JSON-compatible value. */
export function parseAs(format: Format, text: string): unknown {
  switch (format) {
    case "json": {
      const r = parseJSONDigits(text);
      if (!r.ok) throw new Error(`Line ${r.line}, column ${r.column}: ${r.message}`);

      return r.value;
    }
    case "yaml":
      return fromYaml(text);
    case "csv":
      return fromCSV(text);
    case "xml":
      return fromXML(text);
  }
}

/** writeAs serialises a value in a format; safeCSV only applies to CSV, see toCSV. */
export function writeAs(format: Format, value: unknown, safeCSV = false): string {
  switch (format) {
    case "json":
      return stringifyJSON(value, 2);
    case "yaml":
      return toYaml(value);
    case "csv":
      return toCSV(value, ",", safeCSV);
    case "xml":
      return toXML(value);
  }
}
