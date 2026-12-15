"use strict";
// harness-inputs: embedded
// harness-set: production
// dc() merged-image rebuild guard (atlas-skip).
// Harness: asserts patched bundle shape in the verification output.
// Run after building the candidate (crafttool build); see asar-patches/README.md.
const failures = [];
let srcMtime = 1000,
  pngMtime = 2000,
  pngExists = true,
  ajData = null;
const n = {
  JoinPath: (...a) => a.join("/"),
  ExistsSync: (p) =>
    p.endsWith("merged_image.png") ? pngExists : p.endsWith("atlas.json") ? ajData !== null : true,
  StatSync: (p) => {
    if (p.endsWith("merged_image.png")) return { mtimeMs: pngMtime };
    return { mtimeMs: srcMtime };
  },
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
            __ss.mtimeMs > __ps.mtimeMs ||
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
  { fileId: "f0", x: 0, y: 0, width: 10, height: 10 },
  { fileId: "f1", x: 12, y: 0, width: 10, height: 10 },
]);
const d1r = Dtest("/dir", { imageInfos: infos });
console.log("D1 unchanged skip=" + (d1r === true));
if (d1r !== true) failures.push("D1");
srcMtime = 3000;
const d2r = Dtest("/dir", { imageInfos: infos });
console.log("D2 source-newer full=" + (d2r === "full-work"));
if (d2r !== "full-work") failures.push("D2");
srcMtime = 1000;
ajData = aj([{ fileId: "f0", x: 0, y: 0, width: 10, height: 10 }]);
const d3r = Dtest("/dir", { imageInfos: infos });
console.log("D3 count-mismatch full=" + (d3r === "full-work"));
if (d3r !== "full-work") failures.push("D3");
ajData = aj([
  { fileId: "f0", x: 99, y: 0, width: 10, height: 10 },
  { fileId: "f1", x: 12, y: 0, width: 10, height: 10 },
]);
const d4r = Dtest("/dir", { imageInfos: infos });
console.log("D4 layout-mismatch full=" + (d4r === "full-work"));
if (d4r !== "full-work") failures.push("D4");
pngExists = false;
const d5r = Dtest("/dir", { imageInfos: infos });
console.log("D5 png-missing full=" + (d5r === "full-work"));
if (d5r !== "full-work") failures.push("D5");
pngExists = true;
if (failures.length) {
  console.error("HARNESS FAILURES: " + failures.join(", "));
  process.exit(1);
}
console.log("HARNESS-DC DONE");
