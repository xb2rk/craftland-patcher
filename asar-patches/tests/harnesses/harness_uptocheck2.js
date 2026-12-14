"use strict";
// CheckCacheUpToDate second-variant guard.
// Harness: asserts patched bundle shape in asar-patches/out-spec2/extracted.
// Run after building the candidate (scripts/build_all.py); see asar-patches/README.md.
const failures = [];
let delInfo = 0,
  delOther = 0,
  rmdirCalls = 0;
let srcMtime = 1000,
  infoMtime = 2000,
  infoExists = true,
  outExists = true;
const BS = String.fromCharCode(92);
const cacheDir = "/proj/Cache" + BS + "F1";
const infoPath = cacheDir + ".info";
const outPath = cacheDir + BS + "out1";
const snapshot = JSON.stringify({
  infoMd5: "storedHash",
  files: [{ path: BS + "out1", infoMd5: "outHash" }],
});
const he = { v: (p, t) => "H-" + p };
const ve = {
  ExistsSync: (p) => (p === infoPath ? infoExists : p === outPath ? outExists : true),
  StatSync: (p) => {
    if (p === infoPath) return infoExists ? { mtimeMs: infoMtime, isDirectory: () => false } : null;
    if (p === "/proj/Assets/a.ogg") return { mtimeMs: srcMtime, isDirectory: () => false };
    if (p === cacheDir) return { mtimeMs: 1500, isDirectory: () => true };
    return { mtimeMs: 1600, isDirectory: () => false };
  },
  ReadFileSync: (p, enc) => {
    if (p === infoPath && !infoExists) throw new Error("ENOENT " + p);
    return snapshot;
  },
  DeleteSync: (p) => {
    if (p === infoPath) delInfo++;
    else delOther++;
  },
  RmdirSync: (p) => {
    rmdirCalls++;
  },
};
class T {
  constructor() {
    this.projectFolder = "/proj/";
  }
  GetFullPath(e) {
    return "/proj/" + e;
  }
  CheckCacheUpToDate(e, t, a) {
    const r = this.GetFullPath(e),
      i = this.projectFolder + "Cache\\" + t.fileId,
      o = i + ".info";
    function n() {
      if (ve.ExistsSync(o))
        try {
          ve.DeleteSync(o);
        } catch (t) {
          console.error(`clean ${o} failed`, t);
        }
      const e = ve.StatSync(i);
      if (e)
        try {
          e.isDirectory() ? ve.RmdirSync(i) : ve.DeleteSync(i);
        } catch (t) {
          console.error(`clean ${o} failed`, t);
        }
    }
    let s = (0, he.v)(r, t);
    t.__infoMd5 = s;
    try {
      const __si = ve.StatSync(r),
        __so = ve.StatSync(o);
      if (__si && __so && __si.mtimeMs <= __so.mtimeMs) {
        const __t2 = JSON.parse(ve.ReadFileSync(o, "utf8"));
        if (__t2 && __t2.files && __t2.files.every((__f) => ve.ExistsSync(i + __f.path))) return !0;
      }
    } catch (_) {}
    try {
      let e = !0;
      if (ve.ExistsSync(o)) {
        let t = JSON.parse(ve.ReadFileSync(o, "utf8"));
        if (t) {
          if ((t.infoMd5 != s && (e = !1), t.files))
            for (let a of t.files) {
              if (0 == e) break;
              let t = i + a.path;
              const r = (0, he.v)(t, null);
              r != a.infoMd5 && ((e = !1), console.warn(a.path, r, a.infoMd5));
            }
        } else e = !1;
        if (e) return !0;
      }
    } catch (l) {
      console.error(l);
    }
    return (!1 !== a && n(), !1);
  }
}
const t1 = new T();
let r = t1.CheckCacheUpToDate("Assets/a.ogg", { fileId: "F1" });
console.log("C1 uptodate=" + r + " cleanCalls=" + (delInfo + delOther + rmdirCalls));
if (!(r === true && delInfo + delOther + rmdirCalls === 0)) failures.push("C1");
delInfo = 0;
delOther = 0;
rmdirCalls = 0;
srcMtime = 3000;
r = t1.CheckCacheUpToDate("Assets/a.ogg", { fileId: "F1" });
console.log("C2 source-newer false=" + (r === false) + " cleaned=" + (delInfo > 0));
if (!(r === false && delInfo > 0)) failures.push("C2");
srcMtime = 1000;
outExists = false;
delInfo = 0;
delOther = 0;
rmdirCalls = 0;
r = t1.CheckCacheUpToDate("Assets/a.ogg", { fileId: "F1" });
console.log("C3 output-missing false=" + (r === false));
if (r !== false) failures.push("C3");
outExists = true;
infoExists = false;
delInfo = 0;
delOther = 0;
rmdirCalls = 0;
r = t1.CheckCacheUpToDate("Assets/a.ogg", { fileId: "F1" });
console.log("C4 no-snapshot false=" + (r === false));
if (r !== false) failures.push("C4");
infoExists = true;
if (failures.length) {
  console.error("HARNESS FAILURES: " + failures.join(", "));
  process.exit(1);
}
console.log("HARNESS-C DONE");
