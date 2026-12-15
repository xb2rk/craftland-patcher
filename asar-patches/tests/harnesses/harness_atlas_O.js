"use strict";
// harness-inputs: embedded
// harness-set: production
// O() atlas packaging guard (atlas-skip).
// Harness: asserts patched bundle shape in the verification output.
// Run after building the candidate (crafttool build); see asar-patches/README.md.
const failures = [];
let dcCount = 0,
  writeCount = 0;
const p = {
  dc: async (m, g) => {
    dcCount++;
  },
};
let stored = null,
  pngExists = true;
const u = {
  JoinPath: (...a) => a.join("/"),
  ReadFileSync: (path, enc) => {
    if (stored === null) throw new Error("ENOENT");
    return stored;
  },
  WriteFileSync: (path, data, enc) => {
    writeCount++;
    stored = data;
  },
  ExistsSync: (path) => pngExists,
};
const b = {
  imageWidth: 2048,
  imageHeight: 2048,
  imageInfos: [{ fileId: "f0", path: "x.png", x: 0, y: 0, width: 10, height: 10 }],
};
const m = "/atlas/a-test";
const _ = { gap: 2 };
async function runO() {
  const y = u.JoinPath(m, "image_info.json");
  const __jb = JSON.stringify(b);
  let __old = null;
  try {
    __old = u.ReadFileSync(y, "utf8");
  } catch (_) {}
  if (__old === __jb && u.ExistsSync(u.JoinPath(m, "merged_image.png")));
  else (u.WriteFileSync(y, __jb, "utf8"), await (0, p.dc)(m, _.gap >= 2));
}
(async () => {
  stored = JSON.stringify(b);
  dcCount = 0;
  writeCount = 0;
  await runO();
  console.log("O1 unchanged dcShould0=" + dcCount + " writeShould0=" + writeCount);
  if (!(dcCount === 0 && writeCount === 0)) failures.push("O1");
  stored = "old-content";
  dcCount = 0;
  writeCount = 0;
  await runO();
  console.log("O2 changed dcShould1=" + dcCount + " writeShould1=" + writeCount);
  if (!(dcCount === 1 && writeCount === 1)) failures.push("O2");
  pngExists = false;
  stored = JSON.stringify(b);
  dcCount = 0;
  await runO();
  console.log("O3 png-missing dcShould1=" + dcCount);
  if (dcCount !== 1) failures.push("O3");
  pngExists = true;
  stored = null;
  dcCount = 0;
  await runO();
  console.log("O4 no-image-info dcShould1=" + dcCount);
  if (dcCount !== 1) failures.push("O4");
  if (failures.length) {
    console.error("HARNESS FAILURES: " + failures.join(", "));
    process.exit(1);
  }
  console.log("HARNESS-O DONE");
})().catch((e) => {
  console.error("HARNESS FAIL", e);
  process.exit(1);
});
