"use strict";
// harness-inputs: embedded
// harness-set: trial
// Harness assertion.
// Harness: asserts patched bundle shape in the verification output.
// Run after building the candidate (crafttool build); see asar-patches/README.md.
const assert = require("node:assert/strict");
const source = require("../../specs/trials/ui-yield.spec.json").files[0].replacements[0].replace;
async function run(enabled) {
  const box = {},
    bridge = {},
    frames = [],
    timers = new Set(),
    sent = [];
  let now = 0,
    version = 0;
  const schedule = (fn, ms) => {
    const job = { fn, time: now + ms };
    timers.add(job);
    return job;
  };
  const advance = (ms) => {
    now += ms;
    for (const job of [...timers])
      if (timers.has(job) && job.time <= now) {
        timers.delete(job);
        job.fn();
      }
  };
  new Function(
    "globalThis",
    "process",
    "performance",
    "document",
    "requestAnimationFrame",
    "setTimeout",
    "clearTimeout",
    source.slice(0, source.indexOf("globalThis.__fcUITrace=")),
  )(
    box,
    { env: { FCC_UI_BURST: enabled ? "1" : "0" } },
    { now: () => now },
    { hidden: false },
    (fn) => frames.push(fn),
    schedule,
    (x) => timers.delete(x),
  );
  function open() {
    const id = ++version;
    const p = box.__fcPreview.post(bridge, (reason) => {
      if (id !== version) return;
      sent.push([id, reason]);
      now += 400;
    });
    frames.shift()();
    advance(0);
    return p;
  }
  await open();
  const a = open();
  advance(25);
  const b = open();
  advance(55);
  await Promise.all([a, b]);
  assert.deepEqual(
    sent.map((x) => x[0]),
    enabled ? [1, 3] : [1, 2, 3],
  );
  const edit = open();
  box.__fcPreview.flush(bridge, "UpdateUIEntitiesProperty");
  await edit;
  assert.equal(sent.at(-1)[1], enabled ? "beforeEdit" : "frame");
  advance(200);
  await open();
  assert.equal(sent.at(-1)[1], "frame");
  assert.equal(timers.size, 0);
}
Promise.all([run(true), run(false)]).catch((e) => {
  console.error(e);
  process.exitCode = 1;
});
