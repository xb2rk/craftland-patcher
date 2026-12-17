"use strict";
// harness-inputs: embedded
// harness-set: trial
// trial-export spec: automatic compile trigger trace and progress limits.
// Harness: asserts patched bundle shape in the verification output.
// Run after building the candidate (crafttool build); see asar/README.md.
const assert = require("node:assert/strict");
const [editor, exportFile] = require("../../specs/trials/trial-export.spec.json").files;
const patches = exportFile.replacements;
async function firstPaint() {
  const anchor = require("../../specs/trials/trial-export.spec.json").files[2].replacements[1];
  const paint = anchor.replace.slice(anchor.replace.indexOf("const fcStart="), anchor.replace.indexOf("const fcSetup="));
  const frames = new Map();
  let sequence = 0;
  const window = {
    document: { hidden: false },
    requestAnimationFrame(callback) { frames.set(++sequence, callback); return sequence; },
    cancelAnimationFrame(id) { frames.delete(id); },
  };
  const log = [];
  const run = new Function("window", "globalThis", "return async function(fcPrepare){" + paint + "}")(
    window, { __fcTrialTime: (phase) => log.push(phase) },
  );
  const host = {};
  const pending = run.call(host, () => log.push("save-debug"));
  assert.equal(host.__fcProgressPending, true);
  assert.deepEqual(log, []);
  for (let i = 1; i <= 2; i++) {
    const frame = frames.get(i);
    frames.delete(i);
    frame();
    if (i === 1) assert.deepEqual(log, []);
  }
  await pending;
  assert.equal(host.__fcProgressPending, false);
  assert.deepEqual(log, ["run.progressPaintOpportunity", "save-debug"]);
  window.document.hidden = true;
  await run.call(host);
  assert.equal(frames.size, 0);
}
async function main() {
  await firstPaint();
  for (const mode of [undefined, "save", "open", "both", "invalid"]) {
    for (const trigger of ["open", "save"]) {
      const records = [];
      const Host = new Function(
        "process",
        "globalThis",
        "return class {" + editor.replacements[0].replace + "}}",
      )(mode && { env: { FCC_SKIP_AUTO_COMPILE: mode } }, {
        __fcTrialTime: (p) => records.push(p),
      });
      const host = new Host();
      host.Compile = (...args) => args;
      const skip = mode === trigger || mode === "both";
      assert.deepEqual(await host.__fcAuto(trigger), skip ? undefined : [false, true]);
      assert.deepEqual(records, [(skip ? "skip." : "auto.") + trigger]);
    }
  }
  class File {
    constructor(path) {
      this.path = path;
      this.fileType = 7;
    }
  }
  const rows = Array.from({ length: 100 }, (_, i) => [i, new File(String(i))]);
  const progress = [],
    events = [],
    visits = [];
  let yields = 0;
  const replacement = (start) => patches.find(({ find }) => find.startsWith(start)).replace;
  // Exercise the OB56 loop shape with a fake renderer clock.
  const Visit = new Function(
    "o",
    "Date",
    "globalThis",
    "performance",
    "visits",
    "return class {" +
      replacement("async visitResources(") +
      "for(let [a,s] of i){let i='';if(s instanceof o.o){" +
      replacement("i=s.path,this.reportProgress(") +
      "visits.push(r.path)}" +
      replacement("this.m_visitedCount++}") +
      "}}",
  )(
    { o: File },
    { now: () => 100 },
    {
      scheduler: { async yield() { yields++; } },
      __fcTrialTime: (...args) => events.push(args),
    },
    { now: () => visits.length * 5 },
    visits,
  );
  const visitor = new Visit();
  visitor.m_visitedCount = 0;
  visitor.reportProgress = (x) => progress.push(x);
  visitor.m_ResourceCollector = {
    NewlyResources: rows,
    FinishLastCollect() {
      events.push("finish");
    },
  };
  await visitor.visitResources();
  assert.deepEqual(
    visits,
    rows.map(([, a]) => a.path),
  );
  assert.equal(visitor.m_visitedCount, 100);
  assert.deepEqual(progress, ["0", "99"]);
  assert.deepEqual(events, ["finish", ["visit.types", 100, true, [[7, [100, 0]]]]]);
  assert.equal(yields, 0);
  visits.length = 0;
  progress.length = 0;
  events.length = 0;
  visitor.m_visitedCount = 0;
  visitor.__fcPreviewResource = true;
  await visitor.visitResources();
  assert.deepEqual(visits, rows.map(([, file]) => file.path));
  assert.equal(visitor.m_visitedCount, 100);
  assert(yields > 1);
  assert.deepEqual(events[1], ["visit.yields", 100, true, { count: yields }]);
  const walk = new Function(
    "return async function(e,t,i,n){let r=[];for(let a of e.children)this.checkCanCombineStatic(a)?r.push(a):await this.exportSceneEntity(a,t,i,n);if(r.length)await this.startOfflineCombines(r,e,t)}",
  )();
  const order = [];
  const tree = {
    checkCanCombineStatic: (x) => x === 2,
    async exportSceneEntity(x) {
      order.push(x);
    },
    async startOfflineCombines(r) {
      order.push(r);
    },
  };
  await walk.call(tree, { children: [1, 2, 3] });
  await walk.call(tree, { children: [4] });
  assert.deepEqual(order, [1, 3, [2], 4]);
  tree.exportSceneEntity = async () => {
    throw Error("entity failure");
  };
  await assert.rejects(walk.call(tree, { children: [1] }), /entity failure/);
}
main().catch((err) => {
  console.error(err);
  process.exitCode = 1;
});
