"use strict";
// harness-inputs: extracted
// harness-set: trial
// trial-resource spec: prefab/texture/collider profiling counters.
// Harness: asserts patched bundle shape in the verification output.
// Run after building the candidate (crafttool build); see asar/README.md.
const assert = require("node:assert/strict");
const path = require("node:path");
const fs = require("node:fs");
const spec = require("../../specs/trials/trial-resource.spec.json");
const { readExtracted: read, cut } = require("./_lib");
const src = read(spec.files[0]);
function part(from, to, s = src) {
  return cut(s, from, to);
}
function host(methods, env) {
  const Host = new Function(...Object.keys(env), "return class {" + methods + "}")(
    ...Object.values(env),
  );
  return new Host();
}
const delay = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

async function prefab() {
  class Entity {
    constructor(id, children = []) {
      Object.assign(this, { id, children });
    }
  }
  const h = host(part("async exportSceneEntity(", "TryExportNavmeshInfo("), {
    D: { S: Entity },
    E: { Zl: { MergeChildren: 1 } },
    v: { E: { RegsiterStreamingEntity() {} } },
    a: { isStatic: false },
  });
  let order = [];
  Object.assign(h, {
    checkCanCombineStatic: (e) => e.id === 3,
    exportEntityBasic(e) {
      order.push(e.id);
      return {};
    },
    ValidateAddableComponents() {},
    ValidateHasConflictComponents() {},
    IncEntity() {},
    ExportLocalTransform: (e) => e.id,
    async startMergeModel() {
      await delay(2);
      order.push("merge");
    },
    async startOfflineCombines(list) {
      await delay(1);
      order.push(list.map((x) => x.id));
    },
  });
  const tree = new Entity(0, [
    new Entity(1),
    Object.assign(new Entity(2), { modelOptimization: 1 }),
    new Entity(3),
    new Entity(4),
  ]);
  for (const fast of [false, true]) {
    const stats = { entities: 0, leaves: 0 },
      out = { ObjectHierachy: [] };
    if (fast) out.__fcPrefab = stats;
    order = [];
    await h.exportSceneEntity(tree, out, false);
    assert.deepEqual(order, [0, 1, 2, "merge", 4, [3]]);
    assert.deepEqual(out.ObjectHierachy, [0, 1, 2, 4]);
    if (fast) assert.deepEqual(stats, { entities: 4, leaves: 2 });
  }
  h.ValidateAddableComponents = (e) => {
    if (e.id === 1) throw Error("invalid");
  };
  await assert.rejects(
    h.exportSceneEntity(tree, { ObjectHierachy: [], __fcPrefab: {} }, false),
    /invalid/,
  );
}

async function textures(serial, fail) {
  const h = host(part("async pacPcklet(", "packageAssetBundle("), {
    l: { yO: { TEXTURE: 7 } },
    process: { env: { FCC_TEXTURE_BATCH: serial ? "1" : "3" } },
  });
  const platforms = ["Android", "IOS", "WebGL"];
  let active = 0,
    peak = 0;
  const probes = new Set();
  h.pacItem = async (file, p, q, probe) => {
    probes.add(probe);
    peak = Math.max(peak, ++active);
    await delay(7 - 2 * platforms.indexOf(p));
    active--;
    if (fail && p === "IOS") throw Error("pvr");
    return p;
  };
  const q = { texture: { parallel: 0, groups: 0, wallMs: 0 } };
  const result = h.pacPcklet({ platforms }, { fileType: 7, DynamicResource: true }, q);
  if (fail) await assert.rejects(result, /pvr/);
  else {
    const items = await result;
    assert.deepEqual(Object.keys(items), [...platforms, "dynamic"]);
    assert.deepEqual(Object.values(items), [...platforms, true]);
  }
  assert.equal(active, 0);
  assert.equal(peak, serial ? 1 : 3);
  assert.equal(probes.size, 1);
}

async function textureReads() {
  const payload = Buffer.from([0x50, 0x56, 0x52, 0x00, 0xff]);
  let synchronous = 0;
  let asynchronous = 0;
  let failRead = false;
  const h = host(
    part("async pacTexture(e,t,fc,probe)", "async pacAudio(") +
      part("loadPacItemInternal(e,t,i,a,fcBytes)", "Prepare(e,t,i,a)"),
    {
      He: {
        JoinPath: (...args) => args.join("/"),
        ExistsSync: () => true,
        ReadFileSync() { synchronous++; return payload; },
      },
      Ke: { CurrentProjectFolder: "project", GetFullPath: (p) => p },
      T: { ot: async () => true },
      r: { i: { EUGCResourceType: { Texture2D: 3 }, UGCResourcePackageItem: class {} } },
      require: () => ({ promises: { async readFile() {
        asynchronous++;
        if (failRead) throw new Error("read");
        return payload;
      } } }),
    },
  );
  h.addCustomRsource = () => {};
  h.readableTexture = new Set();
  const tex = { fileId: "a", nsResourceId: "p:a", path: "a.png" };
  const previewStats = { platforms: 0, pvrMs: 0, readMs: 0, failures: 0 };
  h.__fcPreviewResource = false;
  const published = await h.pacTexture(tex, "Android");
  assert.equal(synchronous, 1);
  assert.equal(asynchronous, 0);
  h.__fcPreviewResource = true;
  const preview = await h.pacTexture(tex, "Android", previewStats);
  assert.deepEqual(preview, published);
  assert.equal(asynchronous, 1);
  assert.equal(synchronous, 1);
  assert.equal(previewStats.asyncReads, 1);
  failRead = true;
  assert.deepEqual(await h.pacTexture(tex, "Android"), published);
  assert.equal(asynchronous, 2);
  assert.equal(synchronous, 2);
}

// OB56 dropped the editorview/GD G-probe entries (G writes a unique
// tmp suffix per call and already Ensures the cache dir), so there is
// no fcProbe path-suffix mechanism left to exercise here.

async function meshes(serial, duplicate, fail) {
  const items = Array.from({ length: 7 }, (_, i) => ({
    Key: "st-mesh-A+b_" + (duplicate ? 0 : i),
    Value: { isfile: true },
  }));
  const commits = [],
    finished = new Set();
  let active = 0,
    peak = 0,
    stats,
    success;
  const api = {
    CurrentProjectFolder: "project",
    JoinPath: (...args) => args.join("/"),
    ExistsSync: () => true,
    Request: async () => items,
  };
  const h = host(part("async buildMeshCombinedResources(", "async buildAtlas("), {
    n: { V: { Get: () => api } },
    p: { B: "project" },
    u: { Ol: "io" },
    R: { j: "unity" },
    pjs: undefined,
    ve: { g: { AddLog() {} } },
    Xe: {},
    globalThis: {
      __fcTrialTime: (p, t, ok, s) => {
        success = ok;
        stats = s;
      },
    },
    process: { env: { FCC_COLLIDER_BATCH: serial ? "1" : "4" } },
    v: { Reader: { create: (rows) => ({ uint32() {}, string: () => JSON.stringify(rows) }) } },
    M: {
      async mK(input, output) {
        assert.equal(output, input + "-mc");
        peak = Math.max(peak, ++active);
        await delay(10 - Number(input.slice(-1)));
        active--;
        if (fail && input.endsWith("1")) throw Error("tool");
        finished.add(output);
      },
    },
    r: {
      i: {
        EUGCResourceType: {},
        EUGCColliderType: {},
        UGCResourcePackageItem: class {},
        UGCResourceColliderData: class {
          constructor() {
            this.ColliderList = [];
          }
          static encode() {
            return { finish: () => [] };
          }
        },
      },
    },
  });
  Object.assign(h, {
    reportProgress() {},
    m_visitedCount: 0,
    pushPckLet() {},
    loadPacItemInternal(file) {
      if (file.endsWith("-mc")) assert(finished.has(file));
      return {};
    },
    m_ResourceCollector: { setNecessary: (id) => commits.push(id) },
  });
  if (fail) await assert.rejects(h.buildMeshCombinedResources(), /tool/);
  else {
    await h.buildMeshCombinedResources();
    assert.deepEqual(
      commits,
      items.map((x) => x.Key),
    );
    assert.equal(stats.colliders, 7);
  }
  assert.equal(success, !fail);
  assert.equal(active, 0);
  assert.equal(peak, serial || duplicate ? 1 : 4);
}
(async () => {
  for (const f of spec.files) {
    const s = read(f);
    // trial-zmerge-cache (applied after trial-resource) rewrites the
    // MergeModel call site to its cache-aware helper; normalize it back
    // so this harness keeps asserting the trial-resource patch shapes.
    const sNorm = s.replaceAll("await globalThis.__fcMergeCall(s,e)", "await s.MergeModel(e)");
    for (const patch of f.replacements)
      assert(s.includes(patch.replace) || sNorm.includes(patch.replace), patch.find);
  }
  await prefab();
  await textureReads();
  for (const serial of [true, false]) {
    await textures(serial, false);
    await textures(serial, true);
    await meshes(serial, false, false);
  }
  await meshes(false, true, false);
  await meshes(false, false, true);
})().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});
