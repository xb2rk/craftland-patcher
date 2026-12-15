"use strict";
// harness-inputs: embedded
// harness-set: production
// M() PVR crunch return-path guard (atlas-skip).
// Harness: asserts patched bundle shape in the verification output.
// Run after building the candidate (crafttool build); see asar-patches/README.md.
const failures = [];
let crunch = 0;
const E = {
  H0: async (...a) => {
    crunch++;
  },
};
let pvrMtime = 2000,
  pngMtime = 1000,
  pvrExists = true,
  pngExists = true;
const provider = {
  JoinPath: (...a) => a.join("/"),
  ExistsSync: (p) => (p.endsWith(".pvr") ? pvrExists : p.endsWith(".png") ? pngExists : true),
  StatSync: (p) => {
    if (p.endsWith(".pvr")) return { mtimeMs: pvrMtime };
    if (p.endsWith(".png")) return { mtimeMs: pngMtime };
    return null;
  },
};
const r = { V: { Get: (k) => provider } };
const s = { Ol: {} };
function x(e) {
  const t = r.V.Get(s.Ol),
    a = t.JoinPath(e, "merged_image.png");
  if (t.ExistsSync(a)) return a;
  const i = t.JoinPath(e, "merged_image");
  return t.ExistsSync(i) ? i : null;
}
async function M(e, t = !1) {
  const a = r.V.Get(s.Ol),
    i = a.JoinPath(e, "WebGL", "merged_image.pvr");
  try {
    const __sp = a.ExistsSync(i) ? a.StatSync(i) : null,
      __sn = __sp ? x(e) : null;
    if (__sp && __sn) {
      const __sa = a.StatSync(__sn);
      if (__sa && __sp.mtimeMs >= __sa.mtimeMs) return i;
    }
  } catch (_) {}
  if (!t && a.ExistsSync(i)) return i;
  const n = x(e);
  return n
    ? (await (0, E.H0)(e, "WebGL", "merged_image.pvr", n, !1, !1, !0), a.ExistsSync(i) ? i : null)
    : null;
}
(async () => {
  const dir = "/proj/Cache/Atlas/a-test";
  let out = await M(dir, true);
  console.log(
    "T1 forced-but-pvr-newer crunchShould0=" +
      crunch +
      " outOk=" +
      (out === dir + "/WebGL/merged_image.pvr"),
  );
  if (!(crunch === 0 && out === dir + "/WebGL/merged_image.pvr")) failures.push("T1");
  pvrMtime = 500;
  crunch = 0;
  out = await M(dir, true);
  console.log("T2 png-newer crunchShould1=" + crunch);
  if (crunch !== 1) failures.push("T2");
  pvrExists = false;
  crunch = 0;
  out = await M(dir, false);
  console.log("T3 pvr-missing crunchShould1=" + crunch);
  if (crunch !== 1) failures.push("T3");
  pvrExists = true;
  pvrMtime = 500;
  crunch = 0;
  out = await M(dir, false);
  console.log("T4 unforced-existing crunchShould0=" + crunch);
  if (crunch !== 0) failures.push("T4");
  if (failures.length) {
    console.error("HARNESS FAILURES: " + failures.join(", "));
    process.exit(1);
  }
  console.log("HARNESS-M DONE");
})().catch((e) => {
  console.error("HARNESS FAIL", e);
  process.exit(1);
});
