import { expect, test } from "bun:test";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";

import { Button, buttonVariants } from "./button";

test("the default shadcn button uses the app signal colour", () => {
  const classes = buttonVariants();

  expect(classes).toContain("bg-signal");
  expect(classes).toContain("text-raised");
  expect(classes).toContain("rounded-field");
});

test("the ghost shadcn button stays quiet", () => {
  expect(buttonVariants({ variant: "ghost", size: "icon" })).toContain("text-ink-faint");
});

test("Button renders a native button element with default type=button", () => {
  const html = renderToStaticMarkup(createElement(Button, null, "Save"));

  expect(html).toStartWith("<button");
  expect(html).toContain('type="button"');
  expect(html).toContain("Save");
});
