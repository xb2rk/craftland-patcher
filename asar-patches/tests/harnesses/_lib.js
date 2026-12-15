"use strict";
// Shared helpers for the asar-patches harnesses.
//
// Harnesses in this directory fall into two groups:
//   - extracted readers: they cut functions out of the patched chunks
//     in the verification output (produced by
//     `crafttool asar build`, production or trial-extended) and
//     execute them against stubs. Those use readExtracted/cut here.
//   - embedded guards: they embed a copy of a patched function and
//     exercise it against fake host objects. They do not read the
//     extracted tree (their header comment mentioning extracted/ is
//     boilerplate from when they were generated) and intentionally
//     stay self-contained so a failure localizes to the copy.
//     Known drift risk: if the spec patch changes, the embedded copy
//     must be refreshed by hand.
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");

// readExtracted reads a patched leaf from the verification output.
// Accepts a spec file entry ({path}) or a plain relative path string.
function readExtracted(fileOrPath) {
  const rel = typeof fileOrPath === "string" ? fileOrPath : fileOrPath.path;
  return fs.readFileSync(
    path.resolve(
      process.env.CRAFT_VERIFY_DIR || path.resolve(__dirname, "../../../out/asar"),
      "extracted",
      rel,
    ),
    "utf8",
  );
}

// cut extracts text[start..end) with the semantics the harnesses
// originally implemented locally: end is searched from the end of
// the start marker, and a missing marker is an assertion failure
// naming the start marker.
function cut(text, start, end) {
  const a = text.indexOf(start);
  const b = a >= 0 ? text.indexOf(end, a + start.length) : -1;
  assert(a >= 0 && b > a, start);
  return text.slice(a, b);
}

module.exports = { readExtracted, cut };
