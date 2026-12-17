"use strict";
// harness-inputs: extracted
// harness-set: trial
// Harness assertion.
// Harness: asserts patched bundle shape in the verification output.
// Run after building the candidate (crafttool build); see asar/README.md.
const assert = require("node:assert/strict"),
  fs = require("node:fs"),
  path = require("node:path");
const { readExtracted } = require("./_lib");
const rg = require("../../specs/zz-release-route.spec.json"),
  hud = require("../../specs/trials/zz-runtime-hud.spec.json");
for (const file of [...rg.files, ...hud.files]) {
  const src = readExtracted(file);
  for (const p of file.replacements) assert(src.includes(p.replace), p.find);
}
const [route, compile, resource] = rg.files[0].replacements;
const mode = route.replace.match(/fcBuildMode=([^;]+)/)[1];
const resourceGate = resource.replace.match(/,(fcBuildMode==="preview"&&!be)\)/)[1];
for (const [k, f, prebuild, want] of [
  [true, true, true, "publish"],
  [true, false, false, "publish"],
  [false, true, true, "publish"],
  [false, true, false, "publish"],
  [false, false, true, "build"],
  [false, false, false, "preview"],
]) {
  const call = new Function(
    "k", "f", "K", "n", "e", "_e", "be",
    "const fcBuildMode=" + mode + "; return [(" + compile.replace + ")()," + resourceGate + "];",
  );
  for (const be of [true, false]) {
    assert.deepEqual(
      call(k, f, prebuild ? "prebuild" : "FERuntime", f || prebuild, "scene", { Export: (...a) => a.slice(1) }, be),
      [[f || prebuild, want], want === "preview" && !be],
    );
  }
}
const code = hud.files[0].replacements[0].replace.split("window.UnityLoader={instantiate:(i,r,n)=>{")[0];
const box = {},
  frames = [],
  lines = [],
  win = { addEventListener: (k, fn) => (win[k] = fn) };
const proc = { env: {}, pid: 123 };
const mock = (id) =>
  id === "fs"
    ? { appendFile: (p, s) => lines.push(s) }
    : id === "os"
      ? { tmpdir: () => "tmp" }
      : require(id);
new Function(
  "globalThis",
  "process",
  "window",
  "document",
  "requestAnimationFrame",
  "require",
  code,
)(box, proc, win, { hidden: false }, (f) => frames.push(f), mock);
const api = box.__fcGameProfile;
assert.equal(api.url("/GameApp.wasm"), "/GameApp.wasm");
proc.env.FCC_GAME_PROFILE = "1";
assert.equal(api.url("/EditorApp.wasm"), "/EditorApp.wasm");
assert.equal(api.url("/GameApp.wasm"), "/GameApp.wasm");
(async () => {
  const asm = {
    fc_peak_createHud: { value: 14 },
    fc_first_createHud: { value: 7 },
    fc_last_createHud: { value: 21 },
    fc_active: { value: 0 },
    fc_n_createHud: { value: 0 },
    fc_ms_createHud: { value: 0 },
    fc_self_createHud: { value: 0 },
  };
  const p = Promise.resolve({ Module: { asm } });
  assert.equal(api.attach(p, "/GameApp.wasm"), p);
  await p;
  assert.equal(asm.fc_active.value, 0);
  assert.equal(api.attach(p, "/GameApp.fc-u11.wasm"), p);
  await p;
  assert.equal(asm.fc_active.value, 1);
  asm.fc_n_createHud.value++;
  asm.fc_ms_createHud.value += 14;
  asm.fc_self_createHud.value += 6;
  frames.shift()();
  win.pagehide();
  assert.equal(asm.fc_active.value, 0);
  assert.deepEqual(JSON.parse(lines[0]).metrics.createHud, [1, 14, 6, 14, 7, 21]);
})().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});
