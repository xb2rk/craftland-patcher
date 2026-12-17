"use strict";
// harness-inputs: extracted
// harness-set: trial
const assert = require("node:assert/strict");
const { readExtracted, cut } = require("./_lib");
const { files } = require("../../specs/trials/trial-atlas-sub.spec.json");

async function run(copy, enabled, repack) {
  const events = [];
  const saved = [];
  const converted = [];
  const reads = { JoinPath: (...parts) => parts.join("/"), ExistsSync: () => true };
  const project = { CurrentProjectFolder: "test-project" };
  const resolve = { Get(key) { return key === "project" ? project : reads; } };
  const fs = { BC: () => ({}), zZ: () => false, Cd() {} };
  const pvr = { async H0(_, platform) { converted.push(platform); } };
  const format = { Android: 1, WebGL: 2, IOS: 3 };
  const dep = {
    globalThis: {
      process: { env: enabled ? { FCC_ATLAS_PROFILE: "1" } : {} },
      __fcTrialTime: (...args) => events.push(args),
    },
    n: { V: resolve }, l: { V: resolve }, p: { B: "project" }, u: { Ol: "io" }, v: { Ol: "io" },
    P: { ...fs, i: { EUGCFilePlatformRequire: {} } }, N: fs,
    T: pvr, F: pvr, b: { v: () => "same" }, x: { v: () => "same" },
    Je: () => format, ve: () => format, Ze: () => null, be: () => null,
    r: { i: { EUGCFilePlatformRequire: {} } },
  };
  const method = cut(readExtracted(files[copy]), "async packageAtlas(e){", copy ? "async buildAtlasEntity(e){" : "async pacItem(");
  const Host = new Function(...Object.keys(dep), "return class {" + method + "}")(...Object.values(dep));
  const host = new Host();
  host.pm = project;
  host.SaveOrDelete = (file, data) => saved.push([file.split("/").at(-1), data]);
  await host.packageAtlas({ textureFileInfo: repack ? "changed" : "same", resourceId: "sample", spriteInfos: [{}, {}] });
  assert.deepEqual(saved, [["Android.pck", 1], ["Ios.pck", 3], ["WebGL.pck", 2]]);
  assert.deepEqual(converted, repack ? ["Android", "WebGL", "Ios"] : []);
  if (!enabled) {
    assert.deepEqual(events, []);
    return;
  }
  const label = copy ? "atlas2." : "atlas.";
  assert.deepEqual(events.map(([phase]) => phase), ["hash", "pvr", "pack", "save"].map((phase) => label + phase));
  assert.equal(events[0][3].sprites, 2);
  assert.equal(events[1][3].converted, repack ? 3 : 0);
}

(async () => {
  for (const copy of [0, 1]) for (const enabled of [false, true]) for (const repack of [false, true]) {
    await run(copy, enabled, repack);
  }
})().catch((error) => {
  console.error(error);
  process.exitCode = 1;
});
