"use strict";
// ui-yield + merge-wait specs: tab-paint yield before Unity preview.
// Harness: asserts patched bundle shape in asar-patches/out-spec2/extracted.
// Run after building the candidate (scripts/build_all.py); see asar-patches/README.md.
const assert = require("node:assert/strict");
const fs = require("node:fs"),
  path = require("node:path");
const merge = require("../../specs/trials/merge-wait.spec.json").files[0];
const ui = require("../../specs/trials/ui-yield.spec.json").files;
const read = (f) =>
  fs.readFileSync(path.resolve(__dirname, "../../out-spec2/extracted", f.path), "utf8");
const editor = read(merge);
function cut(sourceText, startMarker, endMarker) {
  const startIdx = sourceText.indexOf(startMarker),
    j = sourceText.indexOf(endMarker, startIdx + startMarker.length);
  assert(startIdx >= 0 && j > startIdx, startMarker);
  return sourceText.slice(startIdx, j);
}

async function cooldown(patched) {
  const timers = [],
    order = [];
  const mod = cut(editor, "73061:(e,t,a)=>", "class s{").slice(6) + "}";
  const tf = {};
  const register = new Function("setTimeout", "return " + mod)((cb, delay) => {
    timers.push(delay);
    setTimeout(cb, delay);
  });
  register(null, tf, {
    d: (out, defs) => {
      out.YZ = defs.YZ();
    },
  });
  const expr = merge.replacements[0][patched ? "replace" : "find"].split("]")[0];
  const decorate = new Function("tf", "return " + expr)(tf);
  let active = 0,
    peak = 0;
  const method = {
    value: async function (id) {
      peak = Math.max(peak, ++active);
      order.push(id);
      await new Promise((resolve) => setTimeout(resolve, 1));
      active--;
      return id;
    },
  };
  decorate({}, "MergeModel", method);
  const started = performance.now();
  const ids = [0, 1, 2, 3, 4, 5, 6];
  const out = await Promise.all(ids.map((id) => method.value(id)));
  const duration = performance.now() - started;
  assert.deepEqual(out, ids);
  assert.deepEqual(order, ids);
  assert.equal(peak, 1);
  assert.deepEqual(timers, patched ? [] : Array(7).fill(500));
  console.log(
    patched ? "patched" : "stock",
    "7 simulated merges, ms",
    duration.toFixed(1),
    "peak",
    peak,
  );
}
async function preview(f) {
  const frames = [],
    tasks = [],
    rows = [],
    messages = [],
    box = {},
    doc = { hidden: false };
  const raf = (fn) => frames.push(fn);
  new Function(
    "globalThis",
    "document",
    "requestAnimationFrame",
    "process",
    "require",
    cut(editor, "globalThis.__fcPreview=", "globalThis.__fcWarm="),
  )(box, doc, raf, { env: {} }, () => ({
    join: () => "",
    tmpdir: () => "",
    appendFile: (_, line) => rows.push(JSON.parse(line)),
  }));
  const Bridge = new Function(
    "globalThis",
    "w",
    "return class {" + cut(read(ui[2]), "Message(e,t,n,fcTrace){", "sendLargeMsg(e,t,n){") + "}",
  )(box, 1048576);
  const bridge = Object.assign(new Bridge(), {
    gameInstance: { SendMessage: (ch, key, val) => messages.push([key, val]) },
    defaultChannel: "mock",
    ClearBytesParam() {},
    JoinPath: (x) => x,
    GetPathProvider: () => ({ GetUnityResourceRoot: () => "" }),
    WriteFileSync() {},
  });
  const di = { V: { Get: () => bridge } },
    queue = { G: (job) => tasks.push(job) };
  const env = { globalThis: box, _: di, f: di, ie: queue, ne: queue, ae: {}, D: {}, v: {} };
  const method = cut(read(f), "SendLoadUIInUnity(fc,fcFile){", "SendShowUIInUnity(e){");
  const Host = new Function(...Object.keys(env), "return class {" + method + "}")(
    ...Object.values(env),
  );
  const host = new Host();
  host.loadUIInUnityVersion = 0;
  host.UIExportUnity = { Export: () => host.currentUIRoot, async SyncPreviewResources() {} };
  function open(id) {
    const file = { path: "Assets/UI/PlantDetailUI.ui" };
    host.currentUIRoot = { id };
    const trace = box.__fcUITrace("open", file);
    host.SendLoadUIInUnity(trace, file);
    trace.end();
    return tasks.shift()();
  }
  const drain = () => {
    while (frames.length) frames.shift()();
  };
  let first = open(1);
  await Promise.resolve();
  assert.equal(messages.length, 0);
  drain();
  await first;
  drain();
  assert.equal(messages.length, 1);
  assert.equal(rows.find((x) => x.action === "preview").dispatch, "frame");
  assert.equal(typeof rows.find((x) => x.action === "preview").nativeMs, "number");
  const second = open(2);
  await Promise.resolve();
  const third = open(3);
  await Promise.resolve();
  drain();
  await Promise.all([second, third]);
  drain();
  assert.deepEqual(
    messages.map((x) => JSON.parse(x[1]).id),
    [1, 3],
  );
  assert(rows.some((x) => x.status === "superseded"));
  const edit = open(4);
  await Promise.resolve();
  bridge.Message("UpdateUIEntitiesProperty", "edit");
  await edit;
  drain();
  assert.deepEqual(
    messages.slice(-2).map((x) => x[0]),
    ["LoadUI", "UpdateUIEntitiesProperty"],
  );
  const closed = open(5);
  await Promise.resolve();
  host.currentUIRoot = null;
  drain();
  await closed;
  drain();
  assert.equal(messages.length, 4);
  doc.hidden = true;
  await open(6);
  doc.hidden = false;
  await open(7);
  drain();
  assert.equal(messages.length, 6);
  assert(rows.some((x) => x.dispatch === "direct"));
  assert(rows.some((x) => x.dispatch === "timeout"));
}
(async () => {
  for (const f of [merge, ...ui]) {
    const s = read(f);
    for (const p of f.replacements) assert(s.includes(p.replace), p.find);
  }
  await Promise.all([cooldown(false), cooldown(true), ...ui.slice(0, 2).map(preview)]);
})().catch((err) => {
  console.error(err);
  process.exitCode = 1;
});
