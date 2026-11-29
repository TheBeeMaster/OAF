import assert from "node:assert/strict";
import { test } from "node:test";

import { slug } from "./slug.ts";

test("slug lowercases and joins words with hyphens", () => {
  assert.equal(slug("Hello, World!"), "hello-world");
});

test("slug trims leading and trailing separators", () => {
  assert.equal(slug("  --Open Agent Framework--  "), "open-agent-framework");
});
