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

function extractedRoot() {
  return path.resolve(
    process.env.CRAFT_VERIFY_DIR || path.resolve(__dirname, "../../../out/asar"),
    "extracted",
  );
}

function listExtractedFiles() {
  const root = extractedRoot();
  const out = [];
  const walk = (dir) => {
    for (const e of fs.readdirSync(dir, { withFileTypes: true })) {
      const full = path.join(dir, e.name);
      if (e.isDirectory()) walk(full);
      else out.push(path.relative(root, full).split(path.sep).join("/"));
    }
  };
  walk(root);
  return out.sort();
}

let chunkMapCache = null;
// chunkMap mirrors internal/specs.ChunkMap: merge the webpack runtime
// maps (.u=e=>"js/"+(names[e]||e)+"."+hashes[e]+".js") embedded in
// entry leaves into chunkID -> leaf path.
function chunkMap() {
  if (chunkMapCache) return chunkMapCache;
  const names = {},
    hashes = {};
  const runtimeRe =
    /\.u=e=>"js\/"\+\((\{[^{}]*\})\[[^\]]*\]\|\|e\)\+"\."\+\{([^{}]*)\}\[[^\]]*\]\+"\.js"/g;
  const pairRe = /(\d+):"([^"]*)"/g;
  const root = extractedRoot();
  for (const rel of listExtractedFiles()) {
    if (!rel.endsWith(".js")) continue;
    const text = fs.readFileSync(path.join(root, rel), "utf8");
    for (const m of text.matchAll(runtimeRe)) {
      for (const [, id, name] of m[1].matchAll(pairRe)) names[id] = name;
      for (const [, id, hash] of m[2].matchAll(pairRe)) hashes[id] = hash;
    }
  }
  const out = {};
  for (const [id, hash] of Object.entries(hashes)) {
    out[id] = "js/" + (names[id] || id) + "." + hash + ".js";
  }
  chunkMapCache = out;
  return out;
}

// resolveExtractedPath mirrors internal/specs resolveSpecPath:
// "chunk:<id>" via the runtime map, "name:<prefix>" via the unique
// js/<prefix>.<hash>.js leaf, anything else is a literal stock path.
function resolveExtractedPath(rel) {
  if (rel.startsWith("chunk:")) {
    const id = rel.slice("chunk:".length);
    const resolved = chunkMap()[id];
    assert(resolved, "unknown chunk id " + id);
    return resolved;
  }
  if (rel.startsWith("name:")) {
    const prefix = "js/" + rel.slice("name:".length) + ".";
    const matches = listExtractedFiles().filter((p) => p.startsWith(prefix) && p.endsWith(".js"));
    assert.strictEqual(matches.length, 1, rel + " resolves to " + matches.length + " leaves");
    return matches[0];
  }
  return rel;
}

// readExtracted reads a patched leaf from the verification output.
// Accepts a spec file entry ({path}) or a plain relative path string.
function readExtracted(fileOrPath) {
  const rel = typeof fileOrPath === "string" ? fileOrPath : fileOrPath.path;
  return fs.readFileSync(path.join(extractedRoot(), resolveExtractedPath(rel)), "utf8");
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

module.exports = { readExtracted, cut, resolveExtractedPath, chunkMap };
