"use strict";
// harness-inputs: embedded
// harness-set: production
// editorgen-trace spec: completed EditorGen writes + HUD trace on request.
// Harness: asserts patched bundle shape in the verification output.
// Run after building the candidate (crafttool build); see asar/README.md.
const assert = require("node:assert/strict");
const spec = require("../../specs/editorgen-trace.spec.json");
const { replace } = require("../../specs/editorgen-trace.spec.json").files[0].replacements[0];
const run = new Function("ga", "vi", "o", "f", "globalThis", "console", replace);
for (const fresh of [true, false]) {
  for (const enabled of [true, false]) {
    const rows = [{ Name: "EResUI", Items: [{ Value: fresh ? "" : "private" }] }];
    let calls = 0;
    class Exporter {
      GenerateSymbolTableResourceEnumInfo() {
        calls++;
        return rows;
      }
    }
    const active = Object.assign(new Exporter(), { exportContext: {} });
    const logs = [];
    const result = run(
      { oB: () => (fresh ? null : active) },
      { i: Exporter },
      { V: { Get() {} } },
      {},
      { FCC_TRACE_EDITORGEN: enabled },
      { info: (_, msg) => logs.push(JSON.parse(msg)) },
    );
    assert.equal(result, rows);
    assert.equal(calls, 1);
    assert.deepEqual(logs, enabled ? [{ fresh, context: !fresh, hud: 1, empty: +fresh }] : []);
  }
}

// The marker belongs to this spawn only. Renderer environments without
// Node's process object must retain the original cwd-only options.
const spawn = spec.files[1].replacements[0];
const options = new Function(
  "process",
  "fcMode",
  "fcTrace",
  "return " + spawn.replace.slice(2, spawn.replace.indexOf(",m=await")),
);
const project = { projectModule: { CurrentProjectFolder: "fixture" } };
const env = Object.freeze({ PATH: "example", FCC_STUB_SLIM: "0" });
for (const mode of ["publish", "build", "preview", "editor"])
  assert.deepEqual(options.call(project, { env }, mode, undefined), {
    cwd: "fixture",
    env: { ...env, FCC_EDITORGEN_READY: "1", FCC_BUILD_KIND: mode },
  });
assert.deepEqual(options.call(project, undefined, undefined, undefined), { cwd: "fixture" });
