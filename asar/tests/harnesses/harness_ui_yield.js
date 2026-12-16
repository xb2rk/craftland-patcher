"use strict";
// harness-inputs: extracted
// harness-set: trial
// ui-yield spec: tab-paint yield before Unity preview (OB56: preview
// send lives in chunk:8734 LoadCurrentUI; bridge Message in common~E).
// merge-wait was dropped on OB56 (no MergeModel wait registration).
// Harness: asserts patched bundle shape in the verification output.
// Run after building the candidate (crafttool build); see asar/README.md.
const assert = require("node:assert/strict");
const ui = require("../../specs/trials/ui-yield.spec.json").files;
const { readExtracted: read, cut } = require("./_lib");
const editor = read("name:editorview");

async function preview() {
  const frames = [],
    tasks = [],
    rows = [],
    messages = [],
    box = {},
    doc = { hidden: false };
  const raf = (fn) => frames.push(fn);
  const tabSpec = require("../../specs/trials/ui-tab-profile.spec.json");
  const boot = tabSpec.files[0].replacements[0];
  new Function(
    "globalThis",
    "document",
    "requestAnimationFrame",
    "process",
    "require",
    cut(editor, "globalThis.__fcPreview=", "globalThis.__fcUITrace=") +
      boot.replace.slice(0, -boot.find.length),
  )(box, doc, raf, { env: {} }, () => ({
    join: () => "",
    tmpdir: () => "",
    appendFile: (_, line) => rows.push(JSON.parse(line)),
  }));
  const bridgeFile = ui.find((f) => f.path === "chunk:6867");
  const Bridge = new Function(
    "globalThis",
    "b",
    "return class {" + cut(read(bridgeFile), "Message(e,t,n,fcTrace){", "sendLargeMsg(e,t,n){") + "}",
  )(box, 1048576);
  const bridge = Object.assign(new Bridge(), {
    gameInstance: { SendMessage: (ch, key, val) => messages.push([key, val]) },
    defaultChannel: "mock",
    PrepareBytesParam() {},
    ClearBytesParam() {},
    SupportedLargeMsg: {},
    sendLargeMsg() {},
  });
  const queue = { G: (job) => tasks.push(job) };
  const env = {
    globalThis: box,
    o: { V: { Get: () => bridge } },
    Ft: queue,
    D: { j: "bridge" },
  };
  const loadFile = ui.find((f) => f.path === "chunk:8734");
  const method = cut(read(loadFile), "LoadCurrentUI(fc,fcFile){", "CreateEntity(e){");
  const Host = new Function(...Object.keys(env), "return class {" + method + "}")(
    ...Object.values(env),
  );
  const host = new Host();
  host.loadVersion = 0;
  host.exporter = { Export: () => host.currentUIRoot, async SyncPreviewResources() {} };
  host.WriteDebugJson = () => {};
  host.SyncResources = async () => {};
  host.SyncPreviewResources = async () => {};
  function open(id) {
    const file = { path: "Assets/UI/PlantDetailUI.ui" };
    host.currentUIRoot = { id };
    const trace = box.__fcUITrace("open", file) || { mark() {}, end() {}, info() {} };
    if (typeof trace.info !== "function") trace.info = () => {};
    if (typeof trace.mark !== "function") trace.mark = () => {};
    if (typeof trace.end !== "function") trace.end = () => {};
    host.LoadCurrentUI(trace, file);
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
  for (const f of ui) {
    const s = read(f);
    for (const p of f.replacements) assert(s.includes(p.replace), p.find);
  }
  await preview();
})().catch((err) => {
  console.error(err);
  process.exitCode = 1;
});
