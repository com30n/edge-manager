import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import test from "node:test";

const appSource = await readFile(new URL("./static/app.js", import.meta.url), "utf8");

test("read-only namespaces render routes with the table component contract", () => {
  assert.match(appSource, /readonly-table-wrap/);
  assert.match(appSource, /readonly-route-col/);
  assert.match(appSource, /readonly-kube-col/);
  assert.match(appSource, /readonly-status-col/);
  assert.doesNotMatch(appSource, /className = "readonly-list"/);
  assert.doesNotMatch(appSource, /className = "readonly-route"/);
});
