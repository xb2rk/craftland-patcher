"use strict";
// harness-inputs: embedded
// harness-set: trial
// trial-export spec: automatic compile trigger trace and progress limits.
// Harness: asserts patched bundle shape in the verification output.
// Run after building the candidate (crafttool build); see asar/README.md.
const assert = require("node:assert/strict");
const [editor, exportFile] = require("../../specs/trials/trial-export.spec.json").files;
const patches = exportFile.replacements;
async function main() {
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
  // Real OB56 naming: module scope is `o` (File class at o.o), loop key is
  // `a`, gfile value is `s`. Patches 1/2 are authored against that shape.
  const Visit = new Function(
    "o",
    "Date",
    "globalThis",
    "visits",
    "return class {" +
      patches[0].replace +
      "for(let [a,s] of i){let i='';if(s instanceof o.o){" +
      patches[1].replace +
      "visits.push(r.path)}" +
      patches[2].replace +
      "}}",
  )({ o: File }, { now: () => 100 }, { __fcTrialTime: (...args) => events.push(args) }, visits);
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
