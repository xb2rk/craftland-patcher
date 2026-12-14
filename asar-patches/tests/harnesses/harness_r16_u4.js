"use strict";
// trial-r16 + ui-zz-wasm: auto-compile deferral and U4 LoadUI timing counters.
// Harness: asserts patched bundle shape in asar-patches/out-spec2/extracted.
// Run after building the candidate (scripts/build_all.py); see asar-patches/README.md.
const assert = require("node:assert/strict"),
  fs = require("node:fs"),
  path = require("node:path");
const auto = require("../../specs/trials/trial-r16.spec.json");
const wasm = require("../../specs/trials/ui-zz-wasm.spec.json");
const { timedBody, cat, sized, targets } = require("../../tools/profile_editor_wasm");
const read = (file) =>
  fs.readFileSync(path.resolve(__dirname, "../../out-spec2/extracted", file.path), "utf8");
function cut(sourceText, startMarker, endMarker) {
  const startIdx = sourceText.indexOf(startMarker),
    end = sourceText.indexOf(endMarker, startIdx + startMarker.length);
  assert(startIdx >= 0 && end > startIdx, startMarker);
  return sourceText.slice(startIdx, end);
}
async function checkAuto() {
  const code = cut(read(auto.files[0]), "async __fcAuto(", "GetCompilerPath(){");
  const env = {},
    logs = [];
  const Host = new Function("process", "globalThis", "Ha", "co", "return class {" + code + "}")(
    { env },
    { __fcTrialTime: (p, t, ok, d) => logs.push([p, d]) },
    { o6: "busy" },
    { P2: {} },
  );
  const host = new Host(),
    runs = [];
  let finished = 0,
    refreshed = 0,
    release;
  host.onEvtCompileFinished = {
    Fire() {
      finished++;
    },
  };
  host.refreshFcProjFile = () => refreshed++;
  const items = Array(42).fill({});
  const helper = (host.ResourceRegisterationHelper = {
    uiData: { scriptName: "UI", id: 7 },
    IsAnyDataRegistered: () => true,
    Setting: { GetResource: () => ({ children: items }) },
    __fcHasContext: () => false,
  });
  host.CompileInternal = async (flag) => {
    runs.push(flag);
    return "compiled";
  };
  for (const source of ["open", "save"]) {
    await host.__fcAuto(source);
    assert.deepEqual(logs.at(-1), ["defer." + source, { reason: "empty-hud", count: 42 }]);
  }
  assert.deepEqual([runs.length, finished, refreshed], [0, 0, 2]);
  assert.equal(await host.Compile(true), "compiled");
  env.FCC_AUTO_HUD_GUARD = "0";
  await host.__fcAuto("save");
  delete env.FCC_AUTO_HUD_GUARD;
  helper.__fcHasContext = () => true;
  await host.__fcAuto("open");
  helper.__fcHasContext = () => false;
  items.length = 0;
  await host.__fcAuto("open");
  helper.__fcHasContext = () => {
    throw Error("not ready");
  };
  await host.__fcAuto("save");
  assert.deepEqual(runs, [true, false, false, false, false]);
  assert.equal(finished, 5);
  host.CompileInternal = async (flag) => {
    runs.push(flag);
    if (!flag)
      await new Promise((resolve) => {
        release = resolve;
      });
    return flag ? "fresh" : "auto";
  };
  const task = host.__fcAuto("open");
  await host.__fcAuto("save");
  const build = host.Compile(true);
  assert.equal(runs.length, 6);
  release();
  assert.equal(await task, "auto");
  assert.equal(await build, "fresh");
  assert.equal(host.isCompiling, false);
  assert(logs.some(([p]) => p === "wait.auto"));
}
function checkCounters() {
  // Execute a tiny integer-returning equivalent, never the real Unity app.
  const sec = (id, data) => cat([id], sized(data));
  const bytes = cat(
    [0, 97, 115, 109, 1, 0, 0, 0],
    sec(1, [2, 96, 0, 1, 124, 96, 1, 127, 1, 127]),
    sec(2, [1, 1, 101, 1, 116, 0, 0]),
    sec(3, [2, 1, 1]),
    sec(6, [3, 124, 1, 68, 0, 0, 0, 0, 0, 0, 0, 0, 11, 127, 1, 65, 0, 11, 127, 1, 65, 0, 11]),
    sec(7, [4, 1, 102, 0, 1, 1, 109, 3, 0, 1, 110, 3, 1, 1, 97, 3, 2]),
    sec(10, cat([2], sized(timedBody(2, 1, 0, 0, 1, 2)), sized([0, 32, 0, 65, 1, 106, 11]))),
  );
  let t = 0;
  const out = new WebAssembly.Instance(new WebAssembly.Module(bytes), {
    e: { t: () => (t += 1.25) },
  }).exports;
  assert.equal(out.f(5), 6);
  assert.equal(out.n.value, 0);
  out.a.value = 1;
  assert.equal(out.f(21), 22);
  assert.equal(out.f(10), 11);
  assert.equal(out.m.value, 2.5);
  assert.equal(out.n.value, 2);
}
function checkTrace() {
  const box = {},
    frames = [],
    result = {},
    asm = { fc_active: { value: 0 } };
  for (const k of Object.values(targets)) {
    asm["fc_n_" + k] = { value: 0 };
    asm["fc_ms_" + k] = { value: 0 };
  }
  const source = cut(read(wasm.files[0]), "globalThis.__fcU4=", "function Oi(e){");
  new Function("globalThis", "requestAnimationFrame", "process", "require", source)(
    box,
    (fn) => frames.push(fn),
    { env: {} },
    () => {
      throw Error("no files");
    },
  );
  assert.equal(box.__fcU4.url("/EditorApp.wasm"), "/EditorApp.wasm");
  const trace = { info: (v) => Object.assign(result, v) };
  assert.equal(box.__fcU4.wrap({}, trace), trace);
  assert.equal(result.wasmProfile, false);
  const wrapped = box.__fcU4.wrap({ Module: { asm } }, trace);
  asm.fc_n_load.value = 1;
  asm.fc_ms_load.value = 42;
  wrapped.info({ nativeMs: 44 });
  assert.deepEqual(result.wasm.load, { calls: 1, ms: 42 });
  asm.fc_n_layout.value = 1;
  asm.fc_ms_layout.value = 2;
  frames.shift()();
  assert.equal(asm.fc_active.value, 0);
  assert.deepEqual(result.wasmToFrame.layout, { calls: 1, ms: 2 });
}
for (const file of [...auto.files, ...wasm.files]) {
  const code = read(file);
  for (const p of file.replacements) {
    const runtime = require("../../specs/trials/zz-runtime-hud.spec.json");
    const final = runtime.files[0].replacements.reduce(
      (s, r) => s.replace(r.find, r.replace),
      p.replace,
    );
    assert(code.includes(final), p.find);
  }
}
checkCounters();
checkTrace();
checkAuto().catch((err) => {
  console.error(err);
  process.exitCode = 1;
});
