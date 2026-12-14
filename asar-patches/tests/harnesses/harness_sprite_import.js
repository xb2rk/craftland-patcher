"use strict";
// sprite import path guard.
// Harness: asserts patched bundle shape in asar-patches/out-spec2/extracted.
// Run after building the candidate (scripts/build_all.py); see asar-patches/README.md.
const fs = require("fs"),
  path = require("path"),
  assert = require("node:assert/strict");
const file = require("../../specs/sprite-import.spec.json").files[0];
let js = fs.readFileSync(path.resolve(__dirname, "../../out-spec2/extracted", file.path), "utf8");
for (const p of file.replacements) {
  if (!js.includes(p.replace)) {
    assert.equal(js.split(p.find).length, 2);
    js = js.replace(p.find, () => p.replace);
  }
}
function extract(a, b) {
  const start = js.indexOf(a),
    end = js.indexOf(b, start + 1);
  assert(start >= 0 && end > start, a);
  return js.slice(start, end);
}
const methods =
  extract("async __fcImportSprite(", "importSingleSync(e,t)") +
  extract("async importSingle(e,t){t?.__fcSpriteTrace", "pushCombineEntityData(e){");
async function test(mode) {
  const files = new Map([["/src/a.png", "png"]]),
    logs = [],
    created = [],
    children = [];
  const disk = { existsSync: (p) => files.has(p) };
  require("../../../asar-loader/modules/freeze-guard.js")({ ctx: "renderer", fs: disk });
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
          if (mode !== "retry" || saves > 1) files.set(dest + ".meta", this.fileId);
        },
      };
    },
  };
  const Project = new Function(
    "i",
    "o",
    "s",
    "ye",
    "p",
    "u",
    "c",
    "_",
    "A",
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
    (k) => (k === "fs" ? { appendFile: (p, row) => logs.push(JSON.parse(row).phase) } : require(k)),
    { error() {}, warn() {} },
  );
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
