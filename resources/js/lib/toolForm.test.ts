import { expect, test } from "bun:test";

import { forms, optionsFrom } from "./toolForm";

test("the forms tool's lines become name/value pairs, split at the first =", () => {
  const form = forms["pdf-forms"]!;
  const options = optionsFrom(form, { action: "fill", values: "full_name = Ana Souza\n\nnote=a=b\nflag" });

  expect(options).toEqual({
    action: "fill",
    values: [
      { name: "full_name", value: "Ana Souza" },
      { name: "note", value: "a=b" },
      { name: "flag", value: "" },
    ],
  });
});

test("the OCR language choice becomes the list the API takes", () => {
  expect(optionsFrom(forms["pdf-ocr"]!, { languages: "eng+por", deskew: true })).toEqual({
    languages: ["eng", "por"],
    deskew: true,
  });
});

test("every Office converter's picker names the types the server reads", () => {
  for (const tool of ["word-to-pdf", "powerpoint-to-pdf", "excel-to-pdf"]) {
    expect(forms[tool]!.accept).toHaveLength(3);
  }
});

test("a transcription format becomes a list, and leaving it alone asks for all", () => {
  const form = forms["transcribe"]!;

  expect(optionsFrom(form, { formats: "srt", model: "", language: "pt" })).toEqual({
    formats: ["srt"],
    language: "pt",
  });
  expect(optionsFrom(form, { formats: "" })).toEqual({});
});

test("pdf-split serialises ranges into a list when mode is ranges and omits them otherwise", () => {
  const form = forms["pdf-split"]!;

  expect(optionsFrom(form, { mode: "ranges", ranges: "1-3\n 4-6 , 7-z \n\n" })).toEqual({
    mode: "ranges",
    ranges: ["1-3", "4-6", "7-z"],
  });
  expect(optionsFrom(form, { mode: "every", every: "2", ranges: "1-3\n4-6" })).toEqual({
    mode: "every",
    every: 2,
  });
});
