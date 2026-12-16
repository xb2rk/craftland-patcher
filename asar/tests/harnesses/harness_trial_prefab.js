"use strict";
// harness-inputs: extracted
// harness-set: trial
// trial-prefab spec: bounded concurrent prefab bounding requests.
// Harness: asserts patched bundle shape in the verification output.
// Run after building the candidate (crafttool build); see asar/README.md.
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const spec = require("../../specs/trials/trial-prefab.spec.json").files[0];
const { readExtracted, cut } = require("./_lib");
const src = readExtracted(spec);
const section = (from, to) => cut(src, from, to);
const methods =
  section("async visitResources(e,t){let limit", "async __fcVisit") +
  "async __fcVisit(items,t,q){for(const item of items)await this.pacItem(item,'Dummy',q)}" +
  "async pacItem(e,t,fcQ){" +
  section("if(e.fileType===l.yO.PREFAB){const fcStats", "if(e.fileType===l.yO.SCENE)") +
  "}";
class Prefab {
  constructor(id) {
    this.id = id;
    this.children = [{}];
    this.IsUIPrefabAsset = id === 0;
  }
  CloneVariant() {
    return { SetPosition() {}, SetRotation() {}, ToProtoData: () => this.id };
  }
}
async function run(limit, abort = false) {
  let active = 0,
    peak = 0,
    errors = 0,
    stats;
  const order = [];
  const service = {
    async Request(method, payload) {
      assert.equal(method, "RequestBoundingBox");
      const id = JSON.parse(JSON.parse(payload).data);
      peak = Math.max(peak, ++active);
      await new Promise((resolve) => setTimeout(resolve, 10 - id));
      active--;
      if (id === 3) throw Error("mock");
      return { center: { id }, extents: {} };
    },
    AddLog() {
      errors++;
    },
  };
  const env = {
    process: { env: { FCC_PREFAB_BATCH: String(limit) } },
    globalThis: {
      __fcTrialTime: (p, t, ok, s) => {
        stats = s;
      },
    },
    l: { yO: { PREFAB: 1 } },
    Ke: { LoadGFile: (e) => e.asset },
    C: { tX: Prefab },
    ue: { S: Object },
    Fe: { FY: {}, nh: {} },
    n: { V: { Get: () => service } },
    R: { j: "unity" },
    pe: { H: { U2V_BoundingInfo: { decode: (o) => o } } },
    ve: { g: { AddLog: () => { errors++; } } },
    Ae: { FY: {}, nh: {} },
    console: { error() {} },
    ce: { H: { U2V_BoundingInfo: { decode: (o) => o } } },
  };
  const Host = new Function(...Object.keys(env), "return class {" + methods + "}")(
    ...Object.values(env),
  );
  const host = new Host();
  Object.assign(host, {
    buildBoundingBox: true,
    addCustomRsource() {},
    async CollectRelyOns(fn, id) {
      order.push(id);
      if (abort && id === 2) throw Error("stop");
      await fn();
    },
  });
  const rows = Array.from({ length: 8 }, (_, id) => ({
    fileType: 1,
    nsResourceId: id,
    asset: new Prefab(id),
  }));
  if (abort) await assert.rejects(host.visitResources(rows), /stop/);
  else await host.visitResources(rows);
  assert.equal(active, 0);
  assert.equal(rows[1].asset.__BoundingBox.center.id, 1);
  if (abort) return;
  assert.equal(peak, limit);
  assert.equal(errors, 1);
  assert.equal(stats.requests, 7);
  assert.equal(stats.ui, 1);
  assert.deepEqual(order, [0, 1, 2, 3, 4, 5, 6, 7]);
  for (const { asset } of rows)
    assert.equal(asset.__BoundingBox?.center.id, [0, 3].includes(asset.id) ? undefined : asset.id);
}
(async () => {
  await run(1);
  await run(4);
  await run(4, true);
})().catch((err) => {
  console.error(err);
  process.exitCode = 1;
});
