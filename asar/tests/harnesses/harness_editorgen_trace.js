"use strict";
// harness-inputs: embedded
// harness-set: production
// editorgen-trace spec: completed EditorGen writes + HUD trace on request.
// Harness: asserts patched bundle shape in the verification output.
// Run after building the candidate (crafttool build); see asar/README.md.
const assert = require("node:assert/strict");
const spec = require("../../specs/editorgen-trace.spec.json");
const { replace } = require("../../specs/editorgen-trace.spec.json").files[0].replacements[0];
const run = new Function("ga", "vi", "o", "f", "globalThis", "console", "fcStatic", replace.split("fcStatic=>{")[1]);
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
    const staticRows = [];
    const result = run(
      { oB: () => (fresh ? null : active) },
      { i: Exporter },
      { V: { Get() {} } },
      {},
      { FCC_TRACE_EDITORGEN: enabled },
      { info: (_, msg) => logs.push(JSON.parse(msg)) },
      staticRows,
    );
    assert.equal(result, rows);
    assert.deepEqual(staticRows, rows);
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

const stablePatch = spec.files[1].replacements.find(({ replace }) =>
  replace.includes("__fcStableResourceIDs(document,resources)"),
);
const method = stablePatch.replace.slice(
  stablePatch.replace.indexOf("\n__fcStableResourceIDs"),
  stablePatch.replace.indexOf("\nGetTypeIdToEditorIdMap"),
);
const allocator = new Function("require", "return new class {" + method + "}")(require);
function allocate(ids, items = [{ Name: "World", Value: "asset-id" }], reserved = []) {
  const rows = [
    { ID: ids[0], Name: "ResourceOne", Items: items },
    { ID: ids[1], Name: "ResourceKeyTwo", Items: [] },
  ];
  const symbol = {
    NameSpace: { Name: "Namespace", UIDSeed: 100413 },
    FileSpaces: [{ Symbol: { Enums: rows, Components: reserved } }],
  };
  allocator.__fcStableResourceIDs(symbol, { static: [rows[0]], keys: [rows[1]] });
  return symbol;
}
const stable = allocate([-300, 200]);
assert.deepEqual(allocate([-41, 19]), stable);
assert.deepEqual(allocate([0, 0]), stable);
assert.notDeepEqual(allocate([-41, 19], [{ Name: "World", Value: "new-asset" }]), stable);
const blocked = stable.FileSpaces[0].Symbol.Enums.map(({ ID }) => ID);
assert(blocked[0] < 0 && blocked[1] > 0);
const paired = allocate([-71, 33], undefined, blocked.map((ID) => ({ ID, Name: "Reserved" })));
assert(!paired.FileSpaces[0].Symbol.Enums.some(({ ID }) => blocked.includes(ID)));

const [merge, collect] = spec.files[2].replacements;
const bridge = new Function("return class {" + merge.replace.split("GenerateGraphMapEnumSymbol(fcKeys){")[0] + "}")();
const bridgeHost = new bridge();
bridgeHost.IsAnyDataRegistered = () => true;
bridgeHost.__cb_genStaticEnumSymbol = (group) => {
  const row = { Name: "Static", ID: -5 };
  group?.push(row);
  return [row];
};
bridgeHost.GenerateGraphMapEnumSymbol = new Function(
  "fcKeys",
  "const e=[],t=()=>5,n=[];const i=[{scriptName:'Key'}];" + collect.replace.slice(0,-1),
);
bridgeHost.GenerateResourceGraphEnumName = (name) => name;
const groups = { static: [], keys: [] };
assert.deepEqual(bridgeHost.GenerateSymbolTableEnumInfo(groups), [...groups.static, ...groups.keys]);
assert.deepEqual(bridgeHost.GenerateSymbolTableEnumInfo(), [...groups.static, ...groups.keys]);
assert.deepEqual([groups.static[0].ID, groups.keys[0].ID], [-5, 5]);

const modePatch = spec.files[1].replacements.find(({ replace }) => replace.includes("const fcStable=fcMode"));
const stableMode = new Function("fcMode", "process", "return " + modePatch.replace.split("const fcStable=")[1].split(";")[0]);
const trial = { projectModule: { CurrentProjectFolder: "D:\\Craftland Projects\\DigAPet" } };
const enabled = { env: { FCC_PHASE310_ONLY: "1" } };
assert.equal(stableMode.call(trial, "preview", enabled), true);
assert.equal(stableMode.call(trial, "publish", enabled), false);
assert.equal(stableMode.call(trial, "editor", enabled), false);
assert.equal(stableMode.call(trial, "preview", { env: {} }), false);
