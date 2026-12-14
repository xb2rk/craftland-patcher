"use strict";
// Harness assertion.
// Harness: asserts patched bundle shape in asar-patches/out-spec2/extracted.
// Run after building the candidate (scripts/build_all.py); see asar-patches/README.md.
const fs = require("fs"),
  path = require("path"),
  assert = require("node:assert/strict");
const src = fs.readFileSync(
  path.resolve(__dirname, "../../out-spec2/extracted/js/common~EGD.b50e4727.js"),
  "utf8",
);
function cut(start, end) {
  const a = src.indexOf(start),
    b = src.indexOf(end, a + 1);
  assert(a >= 0 && b > a, start);
  return src.slice(a, b);
}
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
