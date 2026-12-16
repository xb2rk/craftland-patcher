"use strict";
// harness-inputs: extracted
// harness-set: trial
// trial-warm spec: Unity merge/fuse traversal profiling and cache validation.
// Harness: asserts patched bundle shape in the verification output.
// Run after building the candidate (crafttool build); see asar/README.md.
const assert = require("node:assert/strict");
const fs = require("node:fs"),
  path = require("node:path"),
  os = require("node:os");
const spec = require("../../specs/trials/trial-warm.spec.json");
const { readExtracted: read, cut } = require("./_lib");
const src = read(spec.files[0]);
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
  const mergeStart = src.includes("async MergeModel(e){")
    ? "async MergeModel(e){"
    : "MergeModel(e){";
  const code = cut(src, mergeStart, "CanSelectedAddEmptyParent()");
  const rows = [],
    logs = [],
    requests = [];
  class Entity {
    constructor(id, allowStatic, children = []) {
      Object.assign(this, { _entityId: id, allowStatic, children });
    }
  }
  // OB56 MergeModel is a pure local traversal (no Unity request, no
  // scene switch): nN.z matrix helpers, hg.S entity class, oN.u identity.
  const matrix = { multiply: () => ({}) };
  const env = {
    hg: { S: Entity },
    f: { V: { Get: () => ({ FindGFileByRef: () => null }) } },
    V: {},
    nN: {
      z: {
        GetWorldToLocalMatrix: () => matrix,
        GetWorldMatrix: () => matrix,
        DecomposeTRS: () => ({
          position: {},
          rotation: { ToPlainObject: () => ({}) },
          scale: {},
        }),
      },
    },
    oN: { u: { identity: () => matrix } },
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
  // OB56 result shape: {objects, blacks:[{entityId, entity, ...}]}.
  // The fused printWarningECA/collectModelMergeList traversal feeds
  // fc.black/fc.ids, so assert those counters instead of a request body.
  for (let run = 0; run < 2; run++) {
    const result = await host.MergeModel(e);
    if (run === 0) {
      // static children (a, c) collected; b blacklisted.
      assert.equal(result.blacks.length, 1);
      assert.equal(result.blacks[0].entity, black);
      assert.equal(result.objects.length, 2);
      assert.equal(logs[run].detail.entities, 2);
      assert.equal(logs[run].detail.black, 1);
    } else {
      // a was mutated to non-static: a,b blacklisted; only c collected.
      assert.equal(result.blacks.length, 2);
      assert.equal(result.objects.length, 1);
      assert.equal(logs[run].detail.entities, 1);
      assert.equal(logs[run].detail.black, 2);
    }
    assert.equal(logs[run].ok, true);
    e.children[0].allowStatic = false;
  }
  // A throwing entity getter must still close the try/finally with ok=false.
  const bad = new Entity("bad", true);
  Object.defineProperty(bad, "children", {
    get() {
      throw Error("failed");
    },
  });
  assert.throws(() => host.MergeModel(bad), /failed/);
  assert.equal(logs.at(-1).ok, false);
}
async function texture(dir) {
  const warm = cache();
  assert.ok(warm, "__fcWarm must be installed");
  const platform = path.join(dir, "Android");
  fs.mkdirSync(platform, { recursive: true });
  const info = platform + ".info";
  const metaFile = path.join(platform, "imageInfo.json");

  // metadata() must cache by file stamp and report hits/misses.
  fs.writeFileSync(info, JSON.stringify({ files: ["a"] }));
  let reads = 0;
  const readInfo = () => {
    reads++;
    return JSON.parse(fs.readFileSync(info));
  };
  const m1 = warm.metadata(info, readInfo);
  const m2 = warm.metadata(info, readInfo);
  assert.deepEqual(m1, { files: ["a"] });
  assert.deepEqual(m2, { files: ["a"] });
  assert.equal(reads, 1);

  // Changing file invalidates cache.
  fs.writeFileSync(info, JSON.stringify({ files: ["a", "b"] }));
  const m3 = warm.metadata(info, readInfo);
  assert.deepEqual(m3, { files: ["a", "b"] });
  assert.equal(reads, 2);

  // Miss path delegates to read() (cache only stores when stamp+data valid).
  let missReads = 0;
  const miss = warm.metadata(path.join(platform, "nope.info"), () => { missReads++; return { nope: true }; });
  assert.deepEqual(miss, { nope: true });
  assert.equal(missReads, 1);

  // Stat/report surface exists (used by trial diagnostics).
  const stats = {};
  warm.report("texture.stats", stats);
  assert.equal(typeof stats, "object");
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
