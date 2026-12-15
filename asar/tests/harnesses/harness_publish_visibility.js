"use strict";
// harness-inputs: extracted
// harness-set: production
// Harness assertion.
// Harness: asserts patched bundle shape in the verification output.
// Run after building the candidate (crafttool build); see asar-patches/README.md.
const fs = require("fs"),
  path = require("path"),
  assert = require("node:assert/strict");
const { readExtracted, cut: cutFrom } = require("./_lib");
const src = readExtracted("js/common~EGD.b50e4727.js");
const cut = (start, end) => cutFrom(src, start, end);
const save = cut("async SaveOrDelete(e,t,i=!1)", "async Export(e,t,i,s,a)");
const lookup = cut("function Ye(e,t,i){let n=Be.JoinPath", "const ze=");
const disk = { existsSync: fs.existsSync };
require("../../../asar-loader/modules/freeze-guard.js")({ ctx: "renderer", fs: disk });
const Be = {
  JoinPath: path.join,
  ExistsSync: (p) => disk.existsSync(p),
  StatSync: fs.statSync,
  ReadFileSync: fs.readFileSync,
  WriteFileSync: fs.writeFileSync,
};
const root = fs.mkdtempSync(path.join(require("os").tmpdir(), "fc-publish-"));
const make = new Function("Be", "Ve", "n", "u", "Ie", "y", lookup + ";return {Ye," + save + "}");
const api = make(
  Be,
  { CurrentProjectFolder: root },
  { V: { Get: () => ({ ProjectInfo: {} }) } },
  {},
  { Export: async (t) => t.ResourceList[0].Data },
  () => require("crypto"),
);
(async () => {
  const group = "packages/pvz.AutoClient_test",
    dir = path.join(root, "Cache", group);
  fs.mkdirSync(dir, { recursive: true });
  for (const name of ["Client", "Android", "Ios", "WebGL", "NotWebGL"]) {
    const file = path.join(dir, name);
    await api.SaveOrDelete(file, {
      ResourceList: [{ UUID: "material", Type: 1, Data: Buffer.from("asset") }],
    });
    assert(fs.existsSync(file));
    const ref = api.Ye(group, name, 1);
    assert.equal(ref?.FileSize, 5, "Missing freshly written " + name + " in package list");
  }
})()
  .finally(() => fs.rmSync(root, { recursive: true, force: true }))
  .catch((e) => {
    console.error(e);
    process.exitCode = 1;
  });
