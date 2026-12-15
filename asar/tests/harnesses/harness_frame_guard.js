"use strict";
// harness-inputs: embedded
// harness-set: production
// GIF frame-extraction guard (bisect artifact; see atlas-skip spec note).
// Harness: asserts patched bundle shape in the verification output.
// Run after building the candidate (crafttool build); see asar-patches/README.md.
const failures = [];
let srcMtime = 1000,
  copyMtime = 2000,
  frameCount = 3,
  atlasExists = true;
const A = {
  StatSync: (p) =>
    p === "/src/a.gif"
      ? { mtimeMs: srcMtime }
      : p.endsWith("source.gif")
        ? { mtimeMs: copyMtime }
        : null,
  ReaddirSync: (p) => (frameCount === null ? null : new Array(frameCount)),
  ExistsSync: (p) => atlasExists,
  JoinPath: (...a) => a.join("/"),
};
function runGD(d) {
  const y = "/src/a.gif",
    _ = "/proj/Cache/Gif/F1/source.gif",
    k = "/proj/Cache/Gif/F1/frames",
    t = { AtlasUUID: "ns.a-xyz" },
    h = { CurrentProjectFolder: "/proj" },
    P = [{ delay: 100 }, { delay: 100 }, { delay: 100 }];
  let I;
  I = P.map((e) => ("number" === typeof e.delay ? e.delay : 100));
  let __fh = false;
  try {
    const __ss = A.StatSync(y),
      __sc = A.StatSync(_),
      __fr = A.ReaddirSync(k),
      __au = (t.AtlasUUID || "").split(".").pop(),
      __ap = A.JoinPath(h.CurrentProjectFolder, "Cache", "Atlas", __au, "merged_image.png");
    __fh = !!(
      __ss &&
      __sc &&
      __sc.mtimeMs >= __ss.mtimeMs &&
      __fr &&
      __fr.length === P.length &&
      __au &&
      A.ExistsSync(__ap)
    );
  } catch (_) {}
  if (d || __fh) {
    return "cached";
  }
  return "extract";
}
const fr1 = runGD(false);
console.log("F1 fresh-copy cached=" + (fr1 === "cached"));
if (fr1 !== "cached") failures.push("F1");
copyMtime = 500;
const fr2 = runGD(false);
console.log("F2 stale-copy extract=" + (fr2 === "extract"));
if (fr2 !== "extract") failures.push("F2");
copyMtime = 2000;
frameCount = 2;
const fr3 = runGD(false);
console.log("F3 count-mismatch extract=" + (fr3 === "extract"));
if (fr3 !== "extract") failures.push("F3");
frameCount = 3;
atlasExists = false;
const fr4 = runGD(false);
console.log("F4 atlas-missing extract=" + (fr4 === "extract"));
if (fr4 !== "extract") failures.push("F4");
atlasExists = true;
copyMtime = 500;
const fr5 = runGD(true);
console.log("F5 caller-flag cached=" + (fr5 === "cached"));
if (fr5 !== "cached") failures.push("F5");
copyMtime = 2000;
if (failures.length) {
  console.error("HARNESS FAILURES: " + failures.join(", "));
  process.exit(1);
}
console.log("HARNESS-F DONE");
