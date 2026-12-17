const assert = require("node:assert/strict");
const { test } = require("node:test");
const spec = require("./phase310-preview.spec.json");

const run = spec.files[0].replacements[1].replace.match(/const phase310Run=(.*?);/)[1];
const forward = spec.files[0].replacements[2].replace.match(/_e\.Export\(e,n,(.*)\)\)\)/)[1];
const runEligible = new Function("e", "v", "n", `const phase310Run=${run};return ${forward};`);
const spawn = spec.files[2].replacements.at(-1).replace;
const select = Object.getPrototypeOf(async function () {}).constructor(
  "phase310Preview", "t", "p", "h", "s", "rV",
  `const ${spawn} return m;`,
);
const stock = String.raw`C:\Craftland Studio\release\fccompile_external.exe`;
const sidecar = String.raw`C:\Craftland Studio\release\fcphase310-preview.exe`;
const original = ["-i", "Assets", "-g", "-d"];
const studio = {
  projectModule: { CurrentProjectFolder: "project" },
  compiledOutputPath: "compiled",
  LogComplierVersion() {},
  CallCompiler(exe, args) { return [exe, args]; },
};

test("only Run Game without Publish, release, or prebuild opts in", () => {
  assert.equal(runEligible({ phase310RunGame: true }, true, false), true);
  assert.equal(runEligible({}, true, false), false);
  assert.equal(runEligible({ phase310RunGame: true, buildSource: "publish" }, true, false), false);
  assert.equal(runEligible({ phase310RunGame: true }, true, true), false);
  assert.equal(runEligible({ phase310RunGame: true }, false, false), false);
});

test("Preview dispatches the sidecar with the existing compiler as fallback", async () => {
  const fs = { existsSync: exe => exe === sidecar };
  assert.deepEqual(await select.call(studio, true, false, {}, original, stock, fs),
    [sidecar, ["studio-preview", stock, ...original]]);
});

test("independent guard sends release, beta, ordinary edit and missing sidecar to stock", async () => {
  const fs = { existsSync: () => true };
  const release = [...original, "-c"];
  assert.deepEqual(await select.call(studio, true, true, {}, release, stock, fs), [stock, release]);
  assert.deepEqual(await select.call(studio, true, false, {}, release, stock, fs), [stock, release]);
  assert.deepEqual(await select.call(studio, true, false, { beta: true }, original, stock, fs), [stock, original]);
  assert.deepEqual(await select.call(studio, false, false, {}, original, stock, fs), [stock, original]);
  assert.deepEqual(await select.call(studio, true, false, {}, original, stock, { existsSync: () => false }),
    [stock, original]);
});
