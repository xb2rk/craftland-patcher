"use strict";
// trial-warm spec: Unity merge/fuse traversal profiling and cache validation.
// Harness: asserts patched bundle shape in asar-patches/out-spec2/extracted.
// Run after building the candidate (scripts/build_all.py); see asar-patches/README.md.
const assert = require("node:assert/strict");
const fs = require("node:fs"),
  path = require("node:path"),
  os = require("node:os");
const spec = require("../../specs/trials/trial-warm.spec.json");
const read = (file) =>
  fs.readFileSync(path.resolve(__dirname, "../../out-spec2/extracted", file.path), "utf8");
const src = read(spec.files[0]);
function cut(sourceText, startMarker, endMarker) {
  const startIdx = sourceText.indexOf(startMarker),
    b = sourceText.indexOf(endMarker, startIdx + startMarker.length);
  assert(startIdx >= 0 && b > startIdx, startMarker);
  return sourceText.slice(startIdx, b);
}
function cache() {
  const box = {};
  new Function(
    "globalThis",
    "require",
    "process",
    cut(src, "globalThis.__fcWarm=", "globalThis.__fcTrialTime="),
  )(box, require, { env: {} });
  return box.__fcWarm;
}
async function merge() {
  const code = cut(src, "async MergeModel(e){", "CanSelectedAddEmptyParent()");
  const rows = [],
    logs = [],
    requests = [];
  class Entity {
    constructor(id, allowStatic, children = []) {
      Object.assign(this, { _entityId: id, allowStatic, children });
    }
  }
  const env = {
    Sw: { S: Entity },
    f: { V: { Get: () => ({ FindGFileByRef: () => null }) } },
    V: {},
    XF: { Reader: { create: (data) => ({ uint32() {}, string: () => data }) } },
    globalThis: { __fcTrialTime: (phase, time, ok, detail) => logs.push({ phase, ok, detail }) },
  };
  const Host = new Function(...Object.keys(env), "return class {" + code + "}")(
    ...Object.values(env),
  );
  const host = new Host(),
    file = { fileId: "garden" };
  const black = new Entity("b", false, [new Entity("c", true)]);
  const e = new Entity("root", true, [new Entity("a", true), black]);
  e.Root = { __gfile: file };
  host.loadScene = async (f) => {
    rows.push("load");
    host.CurrentScene = { __gfile: f };
  };
  host.unityModule = {
    async Request(method, body) {
      assert.equal(method, "RequestMergeModel");
      requests.push(JSON.parse(body));
      rows.push("request");
      return JSON.stringify({ objects: [], blacks: [{ entityId: "b" }] });
    },
  };
  for (let run = 0; run < 2; run++) {
    const result = await host.MergeModel(e);
    assert.equal(result.blacks[0].entity, black);
    const map = new Map(),
      items = [];
    for (const child of e.children) host.collectModelMergeList(child, map, items);
    assert.deepEqual(requests[run], {
      root: "root",
      parent: "root",
      entities: items.map((x) => x._entityId),
      blacklist: [...map.keys()],
    });
    assert.equal(logs[run].detail.switched, !run);
    assert.equal(logs[run].ok, true);
    e.children[0].allowStatic = false;
  }
  assert.deepEqual(rows, ["load", "request", "request"]);
  host.unityModule.Request = async () => {
    throw Error("failed");
  };
  await assert.rejects(host.MergeModel(e), /failed/);
  assert.equal(logs.at(-1).ok, false);
}
async function texture(dir) {
  const platform = path.join(dir, "Android");
  fs.mkdirSync(platform);
  const image = path.join(platform, "imageInfo.json");
  const pvr = path.join(platform, "x.pvr");
  const info = platform + ".info";
  fs.writeFileSync(info, '{"files":[]}');
  for (const [index, file] of spec.files.entries()) {
    const text = read(file);
    const body = cut(
      text.slice(text.indexOf("ot:()=>R")),
      "async function R(",
      index ? "const V=new Uint8Array(" : "const F=new Uint8Array(",
    );
    const c = cache();
    let conversions = 0,
      hash = "a";
    const settings = { infoMd5: "a", format: "rgba", readable: false };
    fs.writeFileSync(image, JSON.stringify(settings));
    fs.writeFileSync(pvr, "test");
    const io = { JoinPath: path.join, ReadFileSync: fs.readFileSync, ExistsSync: fs.existsSync };
    const util = {
      BC: (key) => JSON.parse(fs.readFileSync(key + ".info")),
      zZ: (meta) => meta.files.length !== 0,
    };
    const env = {
      globalThis: { __fcWarm: c },
      r: { V: { Get: () => io } },
      L: (fmt) => fmt,
      h: { v: () => hash },
      l: {
        ik: {
          EnsureDir() {
            conversions++;
            throw Error("conversion");
          },
        },
      },
      console: { error: (err) => assert.equal(err.message, "conversion") },
      [index ? "A" : "g"]: util,
      [index ? "U" : "x"]: { Android: "rgba" },
    };
    const prepare = new Function(...Object.keys(env), body + ";return R")(...Object.values(env));
    const run = () => prepare(dir, "Android", "x.pvr", "test.png");
    assert.equal(await run(), true);
    assert.equal(await run(), true);
    const stats = {};
    c.report("texture.stats", stats);
    assert.equal(stats.metadataHits, 2);
    hash = "b";
    assert.equal(await run(), false);
    hash = "a";
    fs.writeFileSync(image, JSON.stringify({ ...settings, readable: true }));
    assert.equal(await run(), false);
    fs.writeFileSync(image, JSON.stringify(settings));
    fs.unlinkSync(pvr);
    assert.equal(await run(), false);
    assert.equal(conversions, 3);
  }
}
async function invalidation(dir) {
  const c = cache(),
    meta = path.join(dir, "imageInfo.json");
  let reads = 0;
  const get = () =>
    c.metadata(meta, () => {
      reads++;
      return JSON.parse(fs.readFileSync(meta));
    });
  fs.writeFileSync(meta, '{"x":1}');
  assert.equal(get().x, 1);
  assert.equal(get().x, 1);
  assert.equal(reads, 1);
  fs.writeFileSync(meta, '{"x":2}');
  fs.utimesSync(meta, 100, 100);
  assert.equal(get().x, 2);
  fs.unlinkSync(meta);
  assert.throws(get, /ENOENT/);
  const tool = path.join(dir, "tool"),
    source = path.join(dir, "st-mesh-a+b"),
    out = source + "-mc";
  fs.writeFileSync(tool, "x");
  fs.writeFileSync(source, "a");
  let runs = 0;
  const serve = () =>
    c.collider(tool, source, out, async () => {
      fs.writeFileSync(out, String(++runs));
      fs.utimesSync(out, runs, runs);
      return true;
    });
  await serve();
  await serve();
  assert.equal(runs, 1);
  fs.writeFileSync(source, "b");
  await serve();
  assert.equal(runs, 2);
  fs.writeFileSync(tool, "y");
  await serve();
  assert.equal(runs, 3);
  fs.writeFileSync(out, "!");
  await serve();
  assert.equal(runs, 4);
  fs.unlinkSync(out);
  await serve();
  assert.equal(runs, 5);
  fs.writeFileSync(source, "c");
  await c.collider(tool, source, out, async () => false);
  await serve();
  assert.equal(runs, 6);
  fs.writeFileSync(source, "d");
  await assert.rejects(
    c.collider(tool, source, out, async () => {
      throw Error("bad");
    }),
    /bad/,
  );
  await serve();
  assert.equal(runs, 7);
  fs.writeFileSync(source, "e");
  await c.collider(tool, source, out, async () => true);
  await serve();
  assert.equal(runs, 8);
  const stats = {};
  c.report("mesh.stats", stats);
  assert.equal(stats.colliderHits, 1);
}
(async () => {
  for (const f of spec.files) {
    const code = read(f);
    for (const r of f.replacements) assert(code.includes(r.replace), r.find);
  }
  await merge();
  const root = fs.mkdtempSync(path.join(os.tmpdir(), "warm-"));
  try {
    fs.mkdirSync(path.join(root, "statics"));
    await texture(root);
    await invalidation(path.join(root, "statics"));
  } finally {
    fs.rmSync(root, { recursive: true, force: true });
  }
})().catch((err) => {
  console.error(err);
  process.exitCode = 1;
});
