"use strict";
// harness-inputs: embedded
// harness-set: production
// dc() merged-image rebuild guard, variant 2 (atlas-skip).
// Harness: asserts patched bundle shape in the verification output.
// Run after building the candidate (crafttool build); see asar-patches/README.md.
const failures = [];
let pngExists = true,
  ajData = null;
const hashes = { "src0.png": "aaa", "src1.png": "bbb" };
const u = { v: (p) => hashes[p] };
const n = {
  JoinPath: (...a) => a.join("/"),
  ExistsSync: (p) =>
    p.endsWith("merged_image.png") ? pngExists : p.endsWith("atlas.json") ? ajData !== null : true,
  StatSync: (p) => ({ mtimeMs: 999999 }),
  ReadFileSync: (p, enc) => ajData,
};
function Dtest(e, i) {
  try {
    const __png = n.JoinPath(e, "merged_image.png"),
      __aj = n.JoinPath(e, "atlas.json");
    if (n.ExistsSync(__png) && n.ExistsSync(__aj)) {
      const __ps = n.StatSync(__png);
      const __ao = JSON.parse(n.ReadFileSync(__aj, "utf8"));
      const __map = {};
      for (const __si of __ao.spriteInfos || []) __map[__si.fileId] = __si;
      let __ok = (__ao.spriteInfos || []).length === (i.imageInfos || []).length;
      if (__ok)
        for (const __s of i.imageInfos || []) {
          const __ss = n.StatSync(__s.path),
            __os = __map[__s.fileId];
          if (
            !__ss ||
            (0, u.v)(__s.path) !== __os.md5Info ||
            !__os ||
            __os.x !== __s.x ||
            __os.y !== __s.y ||
            __os.width !== __s.width ||
            __os.height !== __s.height
          ) {
            __ok = false;
            break;
          }
        }
      if (__ok) return n.ExistsSync(__png);
    }
  } catch (_) {}
  return "full-work";
}
const infos = [
  { fileId: "f0", path: "src0.png", x: 0, y: 0, width: 10, height: 10 },
  { fileId: "f1", path: "src1.png", x: 12, y: 0, width: 10, height: 10 },
];
function aj(list) {
  return JSON.stringify({ spriteInfos: list });
}
ajData = aj([
  { fileId: "f0", x: 0, y: 0, width: 10, height: 10, md5Info: "aaa" },
  { fileId: "f1", x: 12, y: 0, width: 10, height: 10, md5Info: "bbb" },
]);
const e1r = Dtest("/dir", { imageInfos: infos });
console.log("E1 content-same-despite-mtime skip=" + (e1r === true));
if (e1r !== true) failures.push("E1");
hashes["src0.png"] = "zzz";
const e2r = Dtest("/dir", { imageInfos: infos });
console.log("E2 content-changed full=" + (e2r === "full-work"));
if (e2r !== "full-work") failures.push("E2");
hashes["src0.png"] = "aaa";
ajData = aj([
  { fileId: "f0", x: 5, y: 0, width: 10, height: 10, md5Info: "aaa" },
  { fileId: "f1", x: 12, y: 0, width: 10, height: 10, md5Info: "bbb" },
]);
const e3r = Dtest("/dir", { imageInfos: infos });
console.log("E3 layout-mismatch full=" + (e3r === "full-work"));
if (e3r !== "full-work") failures.push("E3");
ajData = aj([
  { fileId: "f0", x: 0, y: 0, width: 10, height: 10 },
  { fileId: "f1", x: 12, y: 0, width: 10, height: 10 },
]);
const e4r = Dtest("/dir", { imageInfos: infos });
console.log("E4 no-md5Info full=" + (e4r === "full-work"));
if (e4r !== "full-work") failures.push("E4");
if (failures.length) {
  console.error("HARNESS FAILURES: " + failures.join(", "));
  process.exit(1);
}
console.log("HARNESS-E DONE");
