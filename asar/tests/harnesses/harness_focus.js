"use strict";
// harness-inputs: extracted
// harness-set: production
const assert = require("node:assert/strict");
const vm = require("node:vm");
const { readExtracted, cut } = require("./_lib");
const editor = readExtracted("name:editorview");
const spans = readExtracted("chunk:2650");
for (const s of [
  "fc-trial-build.jsonl",
  "__fcFocusProbe",
  "empty-hud",
  "__fcAutoPending",
  "EditorGen",
])
  assert(editor.includes(s), s);
for (const s of ["exportMainScene", "resourceExport", "atlas", "packScene", "compile"])
  assert(spans.includes(s), s);
const probe = cut(
  editor,
  "(()=>{\nif(typeof window==='undefined'||typeof document==='undefined'||globalThis.__fcFocusProbe",
  "(()=>{var e={106:",
);
let now = 1000,
  tick,
  frame,
  cleared = false;
const listeners = {},
  events = [];
const addEventListener = (name, callback) => {
  listeners[name] = callback;
};
const context = {
  Date: { now: () => now },
  window: {
    addEventListener,
    requestAnimationFrame: (f) => {
      frame = f;
    },
  },
  document: { hidden: false, hasFocus: () => !context.document.hidden, addEventListener },
  __fcTrialTime: (phase, t, ok, types) => events.push({ phase, ...types }),
  setInterval: (f) => {
    tick = f;
    return 1;
  },
  clearInterval: () => {
    cleared = true;
  },
};
vm.runInNewContext(probe, context);
assert.equal(context.__fcFocusProbe("publish"), undefined);
assert.equal(context.__fcFocusProbe("build"), undefined);
assert.equal(events.length, 0);
const traceId = context.__fcFocusProbe("preview");
assert.equal(events[0].traceId, traceId);
assert.match(traceId, /^0-1000-1$/);
context.__fcCompilerMark(traceId, "spawn", { wrapperPid: 23 });
assert.equal(events.at(-1).wrapperPid, 23);
assert.equal(events.at(-1).phase, "compiler.spawn");
assert.equal(events.at(-1).traceId, traceId);
assert(editor.includes("FCC_TRACE_ID:fcTrace"));
now += 1000;
tick();
frame();
context.document.hidden = true;
listeners.blur();
listeners.visibilitychange();
now += 4000;
tick();
assert.equal(events.at(-1).gap, 4000);
assert.equal(events.at(-1).frameAge, 4000);
assert.equal(events.at(-1).hidden, true);
context.document.hidden = false;
listeners.focus();
assert.equal(events.at(-1).focused, true);
now += 180001;
tick();
assert(cleared);

// Execute the actual patched method with a child that streams diagnostics.
// No Studio process is launched by this test.
const { EventEmitter } = require("node:events");
const { PassThrough } = require("node:stream");
const method = cut(
  editor,
  "async _CallCompilerInternal(e,t,a,r,i){",
  "GetGraphIdFromScriptGfile(e)",
);
async function checkChild(kind, code, flags = [], strict = false) {
  const child = Object.assign(new EventEmitter(), {
    pid: 1234,
    stdout: new PassThrough(),
    stderr: new PassThrough(),
  });
  const log = [];
  const opened = [];
  // OB56 renames the OB55 sandbox globals: iN.spawn, vV.ComplierLogBoundary,
  // Oo.CI; oG/AV/co no longer exist in the editorview method span.
  const sandbox = {
    ...context,
    console: { userLog() {}, error() {} },
    f: { V: { Get: () => ({ AddLog: (msg, level, options) => {
      log.push(msg);
      options.onDbClick?.();
    } }) } },
    _: { g: "log-host" },
    iN: { spawn: () => child },
    vV: { ComplierLogBoundary: "----" },
    Oo: { CI: /(\.\/Assets\/[^\n]+\.fcg):\d+:\d+\s*$/ },
    mi: { FY: {} },
    ji: { FY: {} },
    Z: { $t: () => "compile error" },
    Ha: { rW: "ok", eo: Error },
    J: { $t: () => "compile error" },
  };
  const helper = vm.runInNewContext(`({${method}})`, sandbox);
  helper.RefreshManifest = async () => {
    log.push("read");
    return "ok";
  };
  helper.HandleWrapped = () => {};
  helper.GetLicense = () => "";
  helper.TryOpenFileFromComplierMessage = (location, file) => opened.push([location, file]);
  const env = { FCC_BUILD_KIND: kind, FCC_TRACE_ID: traceId, FCC_PHASE310_ONLY: strict ? "1" : "0" };
  events.length = 0;
  const result = helper._CallCompilerInternal("fc", flags, { env, cwd: "D:\\Projects\\PlantsVsZombiesFCC" }, "dir", () => {});
  child.stdout.write("one");
  if (strict) {
    child.stderr.write("two\n\t./Assets/Scripts/Foo.");
    child.stderr.write("fcg:10:3\n--");
    assert.deepEqual(log, ["one"]);
    child.stderr.write("--\nthree\n\t./Assets/Scripts/Bar.fcg:5:2\n----");
    const ended = new Promise((resolve) => child.stderr.once("end", resolve));
    child.stderr.end();
    await ended;
  } else {
    child.stderr.write("two");
  }
  child.emit("exit", code);
  const answer = await result;
  assert.equal(answer === "ok", code === 0);
  if (strict) {
    assert.deepEqual(log, ["one", "two\n\t./Assets/Scripts/Foo.fcg:10:3", "three\n\t./Assets/Scripts/Bar.fcg:5:2"]);
    assert.deepEqual(opened, [
      ["./Assets/Scripts/Foo.fcg:10:3", "./Assets/Scripts/Foo.fcg"],
      ["./Assets/Scripts/Bar.fcg:5:2", "./Assets/Scripts/Bar.fcg"],
    ]);
  } else {
    assert.deepEqual(log, code === 0 ? ["one", "two", "read"] : ["one", "two"]);
  }
  const phases = ["request", "spawn", "firstOutput", "exit"];
  if (!code) phases.push("manifest");
  const traced = (kind === "preview" || kind === "editor") && !flags.includes("-c");
  assert.deepEqual(
    events.map((e) => e.phase),
    traced ? phases.map((s) => "compiler." + s) : [],
  );
  assert(events.every((e) => e.traceId === traceId));
}
(async () => {
  await checkChild("preview", 0);
  await checkChild("preview", 1, [], true);
  await checkChild("editor", 1);
  await checkChild("build", 0);
  await checkChild("publish", 0);
  await checkChild("preview", 0, ["-c"]);
  console.log("PASS focus, visibility, frame gap and correlated compiler markers");
})().catch((err) => {
  console.error(err);
  process.exitCode = 1;
});
