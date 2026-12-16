"use strict";
// harness-inputs: extracted
// harness-set: production
// sprite import path guard.
// Harness: asserts patched bundle shape in the verification output.
// Run after building the candidate (crafttool build); see asar/README.md.
const fs = require("fs"),
  path = require("path"),
  assert = require("node:assert/strict");
const file = require("../../specs/sprite-import.spec.json").files[0];
const { readExtracted, cut } = require("./_lib");
let js = readExtracted(file);
for (const p of file.replacements) {
  if (!js.includes(p.replace)) {
    assert.equal(js.split(p.find).length, 2);
    js = js.replace(p.find, () => p.replace);
  }
}
const extract = (a, b) => cut(js, a, b);
const methods =
  extract("async __fcImportSprite(", "importSingleSync(e,t)") +
  extract("async importSingle(e,t){t?.__fcSpriteTrace", "pushCombineEntityData(e){");
async function test(mode) {
  const files = new Map([["/src/a.png", "png"]]),
    logs = [],
    created = [],
    children = [];
  const disk = { existsSync: (p) => files.has(p) };
  require("../../../asar/runtime/modules/freeze-guard.js")({ ctx: "renderer", fs: disk });
  let saves = 0,
    released = 0,
    registered;
  const io = {
    StatSync: (p) =>
      disk.existsSync(p)
        ? { size: files.get(p).length, isFile: () => true, isDirectory: () => false }
        : null,
    ExistsSync: (p) => disk.existsSync(p),
    CopyFileAsync: async (a, b) => {
      if (mode === "fail") return Error("copy");
      files.set(b, files.get(a));
    },
    ChmodSync() {},
  };
  const Meta = {
    Create(p) {
      return {
        fileId: files.get(p + ".meta") || "",
        Save(dest) {
          saves++;
          if (mode !== "retry" || saves > 1) {
            files.set(dest + ".meta", this.fileId);
            if (mode === "source") this.fileId = "source";
          }
        },
      };
    },
  };
  // OB56 module locals: n/o/s/h/d/_.X/g/T; Meta is _.X, GetDesc is h.A,
  // and _importSingle reads preparedImports/fe/U/$t/W from its module scope.
  const Project = new Function(
    "n",
    "o",
    "s",
    "Ee",
    "h",
    "_",
    "d",
    "g",
    "T",
    "l",
    "U",
    "fe",
    "W",
    "Ce",
    "R",
    "f",
    "i",
    "require",
    "console",
    "return class Project{" + methods + "}",
  )(
    { V: { Get: () => io } },
    {},
    () => path.posix,
    /^(.+) [(](\\d+)[)]$/,
    {
      A: {
        AllExts: ["png"],
        GetGFileTypeFromExt: () => 1,
        GetDesc: () => ({
          onImport: async (rel, meta) => ({
            fileId: meta.fileId,
            fileType: 1,
            path: rel,
            treeViewData: {},
            IsDirty: () => false,
          }),
        }),
      },
    },
    { X: Meta },
    { $5: -1, yO: { BAD: 99 } },
    { g: () => "fresh" },
    { Dq: { CREATE: "create" } },
    {},
    { $t: () => "import-error" },
    { v: () => "fp" },
    { A: { show() {} } },
    {},
    {},
    { Ay: { ERR_OK: 0 } },
    {},
    (k) =>
      k === "fs"
        ? { appendFile: (p, row) => logs.push(JSON.parse(row).phase) }
        : k === "path"
          ? path.posix
          : k === "os"
            ? { tmpdir: () => "/tmp" }
            : require(k),
    { error() {}, warn() {} },
  );
  Project.prototype.preparedImports = new Map();
  Project.prototype.combineEntityDatas = [];
  const project = new Project();
  if (mode === "stale") registered = { fileId: "old", IsDirty: () => false };
  if (mode === "source") files.set("/src/a.png.meta", "source");
  if (mode === "orphan") files.set("D:/PVZ/Assets/Art/a.png.meta", "keep");
  Object.assign(project, {
    assertProjectOpened() {},
    GetGFileFullPath: () => "D:/PVZ/Assets/Art",
    ConverToAssetPath: (p) => p,
    FindGFileByPath: () => registered,
    FindGFile: (id) => (registered?.fileId === id ? registered : null),
    _importSingleMutex: { acquire: async () => () => released++ },
    addGfileInternal: (v) => (registered = v),
    removeGFileAndChildren: () => (registered = null),
    async import(p, o) {
      return this.importSingle(p, o);
    },
    onEvtProjectGFileChanged: { Fire: (v) => created.push(v) },
  });
  const target = {
    IsFolder: () => true,
    AddChild: (v) => children.push(v),
    treeViewData: { _children: [] },
  };
  const v = await project.ImportSourceFile("/src/a.png", target, {});
  if (mode === "fail") {
    assert.equal(v, null);
    assert.equal(created.length, 0);
    return;
  }
  assert.equal(v.fileId, mode === "source" ? "source" : mode === "stale" ? "old" : "fresh");
  if (mode === "orphan") assert.equal(files.get("D:/PVZ/Assets/Art/a.png.meta"), "keep");
  assert.equal(files.get(v.path + ".meta"), v.fileId);
  assert.deepEqual(created, [v]);
  assert.deepEqual(children, [v]);
  assert.equal(released, mode === "retry" ? 2 : 1);
  assert(logs.includes("verified"));
  assert.equal(logs.at(-1), "create");
}
(async () => {
  for (const m of ["plain", "stale", "source", "orphan", "retry", "fail"]) await test(m);
})().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});
