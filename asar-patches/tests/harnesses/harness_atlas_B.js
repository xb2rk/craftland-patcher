"use strict";
// harness-inputs: embedded
// harness-set: production
// B() GIF atlas material / PVR availability guard (atlas-skip).
// Harness: asserts patched bundle shape in the verification output.
// Run after building the candidate (crafttool build); see asar-patches/README.md.
const failures = [];
let dcCount = 0,
  writeCount = 0,
  stored = null,
  pngExists = true,
  md5val = "abc123";
const t = {
  ReadFileSync: (p, enc) => stored,
  ExistsSync: (p) => pngExists,
  WriteFileSync: (p, data) => {
    writeCount++;
    stored = data;
  },
};
const E = { v: (p) => md5val };
const M = {
  d: async (s, g) => {
    dcCount++;
  },
};
const x = { MZ: 1 };
const o = "info.json",
  n = "merged_image.png",
  s = "dir";
const r = { imageWidth: 2048, imageInfos: [{ fileId: "f0" }] };
async function run(e) {
  let l = JSON.stringify(r);
  let __old = null;
  try {
    __old = t.ReadFileSync(o, "utf8");
  } catch (_) {}
  if (__old === l && t.ExistsSync(n) && e.textureFileInfo && (0, E.v)(n) === e.textureFileInfo);
  else {
    (t.WriteFileSync(o, l), await (0, M.d)(s, e.gap >= 2), (e.textureFileInfo = (0, E.v)(n)));
  }
  e.edgeBleedVersion = x.MZ;
}
(async () => {
  let e = { textureFileInfo: "abc123", edgeBleedVersion: 0 };
  stored = JSON.stringify(r);
  dcCount = 0;
  writeCount = 0;
  await run(e);
  console.log(
    "B1 unchanged dc0=" + dcCount + " write0=" + writeCount + " ver=" + e.edgeBleedVersion,
  );
  if (!(dcCount === 0 && writeCount === 0 && e.edgeBleedVersion === x.MZ)) failures.push("B1");
  e = { textureFileInfo: "abc123", edgeBleedVersion: 0 };
  stored = "old-content";
  dcCount = 0;
  writeCount = 0;
  await run(e);
  console.log("B2 info-changed dc1=" + dcCount + " write1=" + writeCount);
  if (!(dcCount === 1 && writeCount === 1)) failures.push("B2");
  e = { textureFileInfo: "different", edgeBleedVersion: 0 };
  stored = JSON.stringify(r);
  dcCount = 0;
  await run(e);
  console.log("B3 md5-mismatch dc1=" + dcCount);
  if (dcCount !== 1) failures.push("B3");
  e = { textureFileInfo: "abc123", edgeBleedVersion: 0 };
  stored = JSON.stringify(r);
  pngExists = false;
  dcCount = 0;
  await run(e);
  console.log("B4 png-missing dc1=" + dcCount);
  if (dcCount !== 1) failures.push("B4");
  pngExists = true;
  e = { edgeBleedVersion: 0 };
  stored = JSON.stringify(r);
  dcCount = 0;
  await run(e);
  const tfSet = e.textureFileInfo === "abc123";
  console.log("B5 new-atlas dc1=" + dcCount + " tfSet=" + tfSet);
  if (!(dcCount === 1 && tfSet)) failures.push("B5");
  if (failures.length) {
    console.error("HARNESS FAILURES: " + failures.join(", "));
    process.exit(1);
  }
  console.log("HARNESS-B DONE");
})().catch((e2) => {
  console.error("HARNESS FAIL", e2);
  process.exit(1);
});
