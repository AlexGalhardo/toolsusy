import { expect, test } from "bun:test";

import { formulaCells, fromCSV, fromXML, fromYaml, parseAs, toCSV, toXML, toYaml, writeAs } from "./convert";
import { formatJSON, parseJSON } from "./json";

const sample = {
  name: "vukem",
  count: 3,
  ok: true,
  none: null,
  tags: ["a", "b c", "true"],
  nested: { list: [{ id: 1, label: "x: y" }, { id: 2, label: "" }], empty: [] as unknown[] },
};

test("YAML round-trips the JSON shapes config files use", () => {
  expect(fromYaml(toYaml(sample))).toEqual(sample);
});

test("YAML reads comments, quotes, flow values and a sequence at its key's indent", () => {
  const text = `# top
name: demo  # trailing
items:
- 1
- "two"
flow: [1, 2]
obj: {"a": 1}
`;
  expect(fromYaml(text)).toEqual({ name: "demo", items: [1, "two"], flow: [1, 2], obj: { a: 1 } });
});

test("YAML refuses what it cannot read faithfully", () => {
  expect(() => fromYaml("a: &x 1\nb: *x")).toThrow();
  expect(() => fromYaml("a: |\n  text")).toThrow();
});

test("CSV quotes commas, quotes and newlines and reads them back", () => {
  const rows = [
    { a: "x,y", b: 'say "hi"', c: "line\nbreak" },
    { a: "1", b: "", c: "z" },
  ];
  expect(fromCSV(toCSV(rows))).toEqual(rows);
});

test("CSV reports an unclosed quote", () => {
  expect(() => fromCSV('a,b\n"1,2')).toThrow("never closed");
});

test("XML round-trips attributes, text and repeated siblings", () => {
  const value = { "@id": "7", item: [{ "#text": "one", "@k": "a" }, "two"], other: "x & y" };
  expect(fromXML(toXML(value, "root"))).toEqual(value);
});

test("XML refuses a DOCTYPE and mismatched tags", () => {
  expect(() => fromXML('<!DOCTYPE a [<!ENTITY x "y">]><a/>')).toThrow();
  expect(() => fromXML("<a><b></a></b>")).toThrow();
});

test("JSON errors carry a line and column", () => {
  const r = parseJSON('{\n  "a": 1,\n  "b": }');
  expect(r.ok).toBe(false);
  if (!r.ok) expect(r.line).toBe(3);
});

test("JSON minifies and indents", () => {
  expect(formatJSON('{ "a": [1, 2] }', 0)).toMatchObject({ ok: true, text: '{"a":[1,2]}' });
  expect(formatJSON('{"a":1}', 2)).toMatchObject({ text: '{\n  "a": 1\n}' });
});

test("XML from a top-level array has one root element holding the items", () => {
  const xml = toXML([1, 2]);
  expect(xml).toBe('<?xml version="1.0" encoding="UTF-8"?>\n<root>\n  <item>1</item>\n  <item>2</item>\n</root>\n');
  expect(fromXML(xml)).toEqual({ item: ["1", "2"] });
});

// The same document as TestSpreadsheetFormulasAreReportedAndPrefixedOnlyOnRequest in internal/desktopui.
const formulas = `[{"=h":"=1+1","plus":"+SUM(A1)","minus":"-2+3","at":"@x","tab":"\\tx","num":"-5","dec":"+3.5"}]`;

test("CSV counts formula cells and leaves them as written by default", () => {
  const value = parseAs("json", formulas);
  expect(formulaCells(value)).toBe(6);
  expect(toCSV(value)).not.toContain("'");
});

test("CSV prefixes formula cells with an apostrophe only on request", () => {
  expect(writeAs("csv", parseAs("json", formulas), true)).toBe(
    "'=h,plus,minus,at,tab,num,dec\n'=1+1,'+SUM(A1),'-2+3,'@x,'\tx,-5,+3.5",
  );
  expect(toCSV([{ a: "\rx" }], ",", true)).toBe(`a\n"'\rx"`);
});

test("CSV never touches a plain number", () => {
  const rows = parseAs("json", `[{"a":-12.50,"b":"-1e-3","c":"+.5","d":-12345678901234567890,"e":"-7."}]`);
  expect(formulaCells(rows)).toBe(0);
  expect(toCSV(rows, ",", true)).toBe("a,b,c,d,e\n-12.50,-1e-3,+.5,-12345678901234567890,-7.");
});

test("CSV refuses a row whose width differs from the header's", () => {
  expect(() => fromCSV("a,b\n1,2,3")).toThrow("Line 2, column 1: This row has 3 values and the header has 2.");
  expect(() => fromCSV('a,b\n"x\ny",2\n1')).toThrow("Line 4, column 1: This row has 1 values and the header has 2.");
  expect(() => fromCSV("a,b\n\n1,2")).toThrow("Line 2");
});

test("CSV refuses a column that appears twice", () => {
  expect(() => fromCSV("a,a\n1,2")).toThrow('The column "a" appears twice.');
});

test("CSV ignores blank lines after a table of several columns", () => {
  expect(fromCSV("a,b\r\n1,2\r\n\r\n\r\n")).toEqual([{ a: "1", b: "2" }]);
});

test("CSV keeps an empty value in a single column", () => {
  const rows = [{ a: "x" }, { a: "" }];
  expect(fromCSV(toCSV(rows))).toEqual(rows);
});

test("XML refuses a key that is not a name instead of renaming it", () => {
  for (const key of ["first name", "1st", "", "a<b", "a:b:c", "-x"]) {
    expect(() => toXML({ [key]: 1 })).toThrow(`${JSON.stringify(key)} cannot be an XML element name.`);
    expect(() => toXML([{ [key]: 1 }])).toThrow("cannot be an XML element name.");
  }
  expect(() => toXML({ "@a b": "1" })).toThrow('"a b" cannot be an XML attribute name.');
  expect(() => toXML({ "@": "1" })).toThrow('"" cannot be an XML attribute name.');
});

test("XML round-trips prefixed and non-ASCII names", () => {
  const value = { "@xmlns:a": "urn:x", "a:item": "1", "endereço": { "@número": "7", "país": "Brasil" } };
  expect(fromXML(toXML(value))).toEqual(value);
});

// The refusals of TestTransformDataErrors in internal/desktopui, so both
// converters decline the same documents.
test("XML refuses an attribute or text that is not a single value", () => {
  for (const [key, value] of [
    ["@x", {}],
    ["@x", [1]],
    ["#text", { a: 1 }],
    ["#text", ["a"]],
  ] as const) {
    expect(() => toXML({ a: { [key]: value } })).toThrow(
      `${JSON.stringify(key)} must be a single value to be written in XML.`,
    );
  }
});

test("XML writes a null attribute or text as empty, and keeps exact numbers", () => {
  const xml = toXML(parseAs("json", `{"@id":null,"n":{"@v":1.10,"#text":12345678901234567890},"t":{"#text":null}}`));
  expect(fromXML(xml)).toEqual({ "@id": "", n: { "@v": "1.10", "#text": "12345678901234567890" }, t: "" });
});

test("XML refuses a list inside a list instead of flattening it", () => {
  for (const value of [{ a: [[1], [2]] }, { a: [1, []] }, [[1]]]) {
    expect(() => toXML(value)).toThrow("XML cannot hold a list inside a list.");
  }
});

test("XML keeps the name of an empty list", () => {
  expect(fromXML(toXML({ n: 1, list: [] }))).toEqual({ n: "1", list: "" });
});

test("XML refuses a character XML 1.0 cannot hold, wherever it is", () => {
  for (const [char, code] of [
    ["\u0000", "U+0000"],
    ["\u000b", "U+000B"],
    ["\ud800", "U+D800"],
    ["\udc00", "U+DC00"],
    ["\ufffe", "U+FFFE"],
    ["\uffff", "U+FFFF"],
  ] as const) {
    const message = `XML cannot hold the character ${code}.`;
    expect(() => toXML({ a: `x${char}` })).toThrow(message);
    expect(() => toXML({ a: { "@k": char } })).toThrow(message);
    expect(() => toXML({ a: { "#text": char } })).toThrow(message);
    expect(() => toXML({ a: [char] })).toThrow(message);
  }
});

test("XML holds every character XML 1.0 allows", () => {
  const value = { a: "x\ty\nz \ud7ff\ue000\ufffd \u{1f600} \u{10ffff}" };
  expect(fromXML(toXML(value))).toEqual(value);
});
