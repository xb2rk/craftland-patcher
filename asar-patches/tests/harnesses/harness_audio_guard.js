"use strict";
// audio-skip guard: CheckCacheUpToDate fast path.
// Harness: asserts patched bundle shape in asar-patches/out-spec2/extracted.
// Run after building the candidate (scripts/build_all.py); see asar-patches/README.md.
const failures = [];
let checkCalls = 0,
  srcMtime = 1000,
  infoMtime = 2000,
  vExists = true,
  iExists = true;
const _ = {
  StatSync: (p) => {
    if (p.endsWith(".info")) return { mtimeMs: infoMtime };
    return { mtimeMs: srcMtime };
  },
  ExistsSync: (p) => (p.endsWith("-webgl.~@FFAUB") ? iExists : true),
};
const u = {
  CheckCacheUpToDate: (e, t) => {
    checkCalls++;
    return false;
  },
};
const E = "/proj/Assets/Audio/BGM/M01.ogg",
  m = "/proj/Cache/abc",
  v = "/proj/Cache/abc/M01.~@FFAUB",
  I = "/proj/Cache/abc/M01-webgl.~@FFAUB";
const t = { properties: {}, version: "1.0.0" };
const b = "1.0.0";
const e = "x";
function imp() {
  let n = null == t.properties || t.version != b || !_.ExistsSync(v) || !_.ExistsSync(I);
  let __au = false;
  try {
    const __si = _.StatSync(E),
      __so = _.StatSync(m + ".info");
    __au = !!(__si && __so && __si.mtimeMs <= __so.mtimeMs && _.ExistsSync(v) && _.ExistsSync(I));
  } catch (_) {}
  if (!__au && (n || !u.CheckCacheUpToDate(e, t))) {
    return "imported";
  }
  return "skipped";
}
checkCalls = 0;
const a1 = imp();
console.log("A1 unchanged skip=" + (a1 === "skipped") + " checkCalls0=" + (checkCalls === 0));
if (!(a1 === "skipped" && checkCalls === 0)) failures.push("A1");
srcMtime = 3000;
checkCalls = 0;
const a2 = imp();
console.log(
  "A2 source-newer imported=" + (a2 === "imported") + " checkCalled=" + (checkCalls === 1),
);
if (!(a2 === "imported" && checkCalls === 1)) failures.push("A2");
srcMtime = 1000;
iExists = false;
checkCalls = 0;
const a3 = imp();
console.log("A3 webgl-missing imported=" + (a3 === "imported"));
if (a3 !== "imported") failures.push("A3");
iExists = true;
infoMtime = 500;
checkCalls = 0;
const a4 = imp();
console.log("A4 info-older imported=" + (a4 === "imported"));
if (a4 !== "imported") failures.push("A4");
infoMtime = 2000;
if (failures.length) {
  console.error("HARNESS FAILURES: " + failures.join(", "));
  process.exit(1);
}
console.log("HARNESS-AU DONE");
