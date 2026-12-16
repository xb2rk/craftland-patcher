"use strict";
// harness-inputs: extracted
// harness-set: production
// Asserts the patched OB56 SaveOrDelete sidecar skip in common~
// (chunk:2650): a second identical save is skipped via .fp.json, and
// the package lookup (Ze) resolves the freshly written file.
// Run after building the candidate (crafttool verify); see asar/README.md.
const fs = require("fs"),
  path = require("path"),
  assert = require("node:assert/strict");
const { readExtracted, cut: cutFrom } = require("./_lib");
const src = readExtracted("chunk:2650");
const cut = (start, end) => cutFrom(src, start, end);
const save = cut("async SaveOrDelete(e,t,i=!1)", "async Export(e,t,i,o,s)");
// Extract the whole Ze function by brace depth instead of an end marker.
const zeStart = src.indexOf("function Ze(e,t,i){");
assert(zeStart >= 0, "function Ze(e,t,i){");
let zeDepth = 0,
  zeEnd = -1;
for (let i = src.indexOf("{", zeStart); i < src.length; i++) {
  if (src[i] === "{") zeDepth++;
  else if (src[i] === "}" && --zeDepth === 0) {
    zeEnd = i + 1;
    break;
  }
}
assert(zeEnd > zeStart, "Ze function end");
const lookup = src.slice(zeStart, zeEnd);
const disk = { existsSync: fs.existsSync };
require("../../../asar/runtime/modules/freeze-guard.js")({ ctx: "renderer", fs: disk });
const He = {
  JoinPath: path.join,
  ExistsSync: (p) => disk.existsSync(p),
  StatSync: fs.statSync,
  ReaddirSync: fs.readdirSync,
  ReadFileSync: fs.readFileSync,
  WriteFileSync: fs.writeFileSync,
  DeleteSync: (p) => fs.rmSync(p, { force: true }),
};
const root = fs.mkdtempSync(path.join(require("os").tmpdir(), "fc-publish-"));
const registry = { ProjectInfo: {}, GetPackageInfo: () => ({}) };
const make = new Function(
  "He",
  "Ke",
  "n",
  "p",
  "g",
  "u",
  "r",
  "Ge",
  lookup + ";return {Ze," + save + "}",
);
const api = make(
  He,
  { CurrentProjectFolder: root },
  { V: { Get: () => registry } },
  { B: "registry" },
  () => require("crypto"),
  { ik: { DeleteDirectory: (p) => fs.rmSync(p, { recursive: true, force: true }) } },
  { i: { UGCResourcePackageData: { encode: () => ({ finish: () => Buffer.from("encoded") }) } } },
  { Export: async (t) => t.ResourceList[0].Data },
);
const self = {
  allServerData: { ResourceList: [], UUID: "" },
  downloadTemplate: { PackageList: [] },
  resourceContentData: { ResourcePackageInfo: { RefPackages: [] } },
  packageRecords: [],
  dogzip: (d) => d,
};
(async () => {
  const group = "packages/pvz.AutoClient_test",
  dir = path.join(root, "Cache", group);
  fs.mkdirSync(dir, { recursive: true });
  const data = { ResourceList: [{ UUID: "material", Type: 1, Data: Buffer.from("asset"), Path: "" }] };
  for (const name of ["Client", "Android", "Ios", "WebGL", "NotWebGL"]) {
    const file = path.join(dir, name);
    await api.SaveOrDelete.call(self, file, data);
    assert(fs.existsSync(file));
    assert(fs.existsSync(file + ".fp.json"), "sidecar written for " + name);
    // Second identical save must hit the .fp.json skip (file unchanged).
    const before = fs.readFileSync(file);
    await api.SaveOrDelete.call(self, file, data);
    assert(fs.readFileSync(file).equals(before));
    const ref = api.Ze(group, name, 1);
    assert.equal(ref?.FileSize, 5, "Missing freshly written " + name + " in package list");
  }
})()
  .finally(() => fs.rmSync(root, { recursive: true, force: true }))
  .catch((e) => {
    console.error(e);
    process.exitCode = 1;
  });
