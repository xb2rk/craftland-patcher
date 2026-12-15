"use strict";
// harness-inputs: embedded
// harness-set: production
// Harness assertion.
// Harness: asserts patched bundle shape in the verification output.
// Run after building the candidate (crafttool build); see asar-patches/README.md.
const assert = require("node:assert/strict");
const { timedBody, cat, sized } = require("../../tools/profile_editor_wasm");
const sec = (id, b) => cat([id], sized(b));
const f64 = [124, 1, 68, 0, 0, 0, 0, 0, 0, 0, 0, 11],
  i32 = [127, 1, 65, 0, 11];
const globals = [i32, f64, f64, i32, f64, f64, i32, f64, f64, f64, f64];
const bytes = cat(
  [0, 97, 115, 109, 1, 0, 0, 0],
  sec(1, [2, 96, 0, 1, 124, 96, 1, 127, 1, 127]),
  sec(2, [1, 1, 101, 1, 116, 0, 0]),
  sec(3, [4, 1, 1, 1, 1]),
  sec(6, cat([11], ...globals)),
  sec(7, cat([12, 1, 102, 0, 1], ...globals.map((_, i) => [1, 65 + i, 3, i]))),
  sec(
    10,
    cat(
      [4],
      sized(timedBody(3, 1, 0, 2, 3, 0, 1, 4)),
      sized(timedBody(4, 1, 0, 5, 6, 0, 1, 7, { first: 8, last: 9, peak: 10 })),
      sized([0, 32, 0, 16, 2, 16, 2, 11]),
      sized([0, 32, 0, 65, 1, 106, 11]),
    ),
  ),
);
let now = 0;
const exp = new WebAssembly.Instance(new WebAssembly.Module(bytes), { e: { t: () => ++now } })
  .exports;
assert.equal(exp.f(8), 10);
assert.equal(now, 0);
exp.A.value = 1;
assert.equal(exp.f(8), 10);
assert.deepEqual(
  [exp.B.value, exp.C.value, exp.D.value, exp.E.value, exp.F.value, exp.G.value, exp.H.value],
  [5, 5, 1, 3, 2, 2, 2],
);
assert.deepEqual([exp.I.value, exp.J.value, exp.K.value], [2, 5, 1]);
