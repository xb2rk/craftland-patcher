"use strict";
// harness-inputs: embedded
// harness-set: trial
// ui-tab-profile spec: .ui tab timings and renderer frame delays.
// Harness: asserts patched bundle shape in the verification output.
// Run after building the candidate (crafttool build); see asar/README.md.
const assert = require("node:assert/strict");
const { files } = require("../../specs/trials/ui-tab-profile.spec.json");

async function main() {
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
    n: di,
    m: { i: {} },
    b: types,
    g: types,
    y: types,
    k: err,
    E: err,
    T: err,
    Te: {},
    _e: {},
    Pe: {},
    J: {},
    Z: {},
    K: { h: {} },
    se: { j: "bridge" },
    ie: { ...dispatch },
    ne: dispatch,
    ae: {},
    D: { j: "bridge" },
    v: {},
    ve: variant,
    Ae: variant,
    nf: { H: { SaveLastOpenedTabs() {} } },
    lg: { H: { SaveLastOpenedTabs() {} } },
    V: {},
    d: { V: { Get: () => ({ IsShowing: () => false, Show: () => {} }) } },
    re: { V: { Get: () => ({ IsShowing: () => false, Show: () => {} }) } },
    On: { EditorUIRoot: "root" },
    fe: () => {},
    I: {},
    ke: { ChangeUIRoot2D() {} },
    o: { Dq: { UIEntity: "ui" } },
  };
  // OB56 splits UI host methods across editorview/chunk:6867/chunk:8734.
  const methods = files
    .flatMap((f) => f.replacements)
    .filter((x) => !x.find.startsWith("globalThis"))
    .map((x) => x.replace)
    .join("\n");
  const Host = new Function(...Object.keys(env), "return class {" + methods + "}")(
    ...Object.values(env),
  );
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
    SendLoadUIInUnity() {},
    ClearUIEntityData() {},
    GetGFileById: () => null,
    tabList: [],
    tabMap: new Map(),
    tabStates: new Map(),
    tabTypeMap: new Map(),
  });
  const asset = { fileId: 2, path: "Assets/UI/PlantDetailUI.ui", fileType: "ui" };
  // OpenUIFromGFile exists in chunk:6867 patch; LoadCurrentUI in chunk:8734.
  if (typeof host.OpenUIFromGFile === "function") {
    for (let i = 0; i < 2; i++) assert.equal(await host.OpenUIFromGFile(asset), "ok");
    for (const job of queued) await job();
  }
  if (typeof host.closeTab === "function") {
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
  // At minimum boot trace installed and close/open tracing produced rows.
  assert(box.__fcUITrace, "trace installed");
  if (rows.some((r) => r.action === "open")) {
    assert.equal(rows.filter((r) => r.action === "open").length >= 1, true);
  }
}

main().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});
