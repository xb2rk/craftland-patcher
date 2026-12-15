"use strict";
// harness-inputs: embedded
// harness-set: trial
// ui-tab-profile spec: .ui tab timings and renderer frame delays.
// Harness: asserts patched bundle shape in the verification output.
// Run after building the candidate (crafttool build); see asar-patches/README.md.
const assert = require("node:assert/strict");
const { files } = require("../../specs/trials/ui-tab-profile.spec.json");
async function run(file) {
  const rows = [],
    queued = [],
    messages = [],
    frames = [],
    box = {};
  const boot = files[0].replacements[0];
  new Function(
    "globalThis",
    "document",
    "requestAnimationFrame",
    "require",
    boot.replace.slice(0, -boot.find.length),
  )(
    box,
    { hidden: false },
    (cb) => frames.push(cb),
    () => ({
      join: () => "",
      tmpdir: () => "",
      appendFile: (_, line) => rows.push(JSON.parse(line)),
    }),
  );
  class Root {
    constructor(file) {
      this.__gfile = file;
    }
  }
  const api = {
    LoadGFile: (e) => new Root(e),
    GetPathProvider: () => ({ GetUnityResourceRoot: () => "" }),
    JoinPath: (x) => x,
    WriteFileSync() {},
    Message: (k) => messages.push(k),
    openTab() {},
    SetCurrentActiveTab() {},
    OpenGFile() {},
  };
  const di = { V: { Get: () => api } },
    dispatch = { G: (fn) => queued.push(fn) },
    types = { W: Root },
    err = { rW: "ok" },
    variant = { DZ() {} };
  const env = {
    globalThis: box,
    _: di,
    f: di,
    m: { i: {} },
    b: types,
    g: types,
    k: err,
    E: err,
    Te: {},
    _e: {},
    J: {},
    Z: {},
    ie: { ...dispatch },
    ne: dispatch,
    ae: {},
    D: {},
    v: {},
    Ae: variant,
    Pe: variant,
    lg: { H: { SaveLastOpenedTabs() {} } },
    V: {},
  };
  const Host = new Function(
    ...Object.keys(env),
    "return class {" +
      file.replacements
        .filter((x) => !x.find.startsWith("globalThis"))
        .map((x) => x.replace)
        .join("\n") +
      "}",
  )(...Object.values(env));
  const host = Object.assign(new Host(), {
    loadUIInUnityVersion: 0,
    UIExportUnity: { Export: () => ({}), async SyncPreviewResources() {} },
    CleanSelection() {},
    RegisterAndCreateNode() {},
    RefreshRootDepthRange() {},
    FindRootConflictHud() {},
    SyncUIGridSettingsToUnity() {},
    onEvtUILoaded: { Fire() {} },
    onEvtUIUnLoaded: { Fire() {} },
    refreshEasyListPreviewThrottled: { cancel() {} },
  });
  const asset = { fileId: 2, path: "Assets/UI/PlantDetailUI.ui", fileType: "ui" };
  for (let i = 0; i < 2; i++) assert.equal(await host.OpenUIFromGFile(asset), "ok");
  for (const job of queued) await job();
  assert.deepEqual(messages, ["LoadUI"]);
  if (host.closeTab) {
    const tab = { id: 2, gfile: asset };
    Object.assign(host, {
      tabList: [tab, { id: 3 }],
      tabMap: new Map(),
      tabStates: new Map(),
      tabTypeMap: new Map([["ui", new Set([tab])]]),
    });
    host.closeTab(2);
    assert.equal(host.tabList.length, 1);
  }
  while (frames.length) frames.shift()();
  assert.equal(rows.filter((r) => r.action === "open").length, 2);
  assert.deepEqual(
    rows.filter((r) => r.action === "preview").map((r) => r.status),
    ["superseded", "ok"],
  );
  assert(rows.some((r) => r.action === "unload"));
  if (host.closeTab) assert(rows.some((r) => r.action === "close"));
  assert(rows.every((r) => r.name === "PlantDetailUI.ui" && r.secondFrameMs >= r.ms));
}
Promise.all(files.map(run)).catch((e) => {
  console.error(e);
  process.exitCode = 1;
});
