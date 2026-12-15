"use strict";
// harness-inputs: embedded
// harness-set: production
// cache-server diagnostic probe (superseded spec; diagnostic only, never production).
// Harness: asserts patched bundle shape in the verification output.
// Run after building the candidate (crafttool build); see asar-patches/README.md.
const failures = [];
const logs = [];
const origLog = console.log;
console.log = (...a) => {
  logs.push(a.join(" "));
};
let r = { currentProjectPath: "/proj" };
const E = { Get: (x) => provider };
const ot = {};
const z = {
  join: (a, b) =>
    (a.endsWith("/") ? a.slice(0, -1) : a) + "/" + (b.startsWith("/") ? b.slice(1) : b),
  extname: (s) => {
    const k = s.lastIndexOf(".");
    return k >= 0 ? s.slice(k) : "";
  },
};
let files = {
  "/proj/Cache/atlas/a-1/merged_image.png": Buffer.from("PNGDATA-".repeat(100)),
  "/proj/Cache/other/file.txt": Buffer.from("hello"),
};
let statOverride = null;
let statSeq = null;
let statCalls = 0;
const provider = {
  StatSync: (p) => {
    if (statSeq) {
      const v = statSeq[Math.min(statCalls++, statSeq.length - 1)];
      if (v === "throw") throw new Error("statfail");
      return v;
    }
    if (statOverride === "throw") throw new Error("statfail");
    const f = files[p];
    return f ? { size: f.length, mtimeMs: 1234, isFile: () => true } : null;
  },
  ReadFile: async (p) => {
    return files[p] || null;
  },
};
const handler = function (e, t) {
  console.log(`load cache ${e.url} `);
  try {
    let n = z.join(r.currentProjectPath, "Cache"),
      i = E.Get(ot),
      o = e.url;
    o = decodeURIComponent(o);
    let s = o.toLowerCase();
    (s.startsWith("/ld/") || s.startsWith("/cache/") || s.startsWith("/temp/")) &&
      (n = r.currentProjectPath);
    const a = z.extname(o).toLowerCase(),
      c = z.join(n, o);
    let __ds1 = null;
    try {
      __ds1 = i.StatSync ? i.StatSync(c) : null;
    } catch (_) {}
    i.ReadFile(c)
      .then((__b) => {
        try {
          const __du = o.toLowerCase();
          if (__du.includes("atlas") || __du.includes("merged_image") || __du.endsWith(".pck")) {
            const __ds2 = i.StatSync ? i.StatSync(c) : null;
            let __sum = -1;
            if (__b) {
              __sum = 0;
              for (let __k = 0; __k < __b.length; __k += 4096)
                __sum = (__sum + __b[__k] * 31) >>> 0;
            }
            console.log(
              "[CACHEDIAG] u=" +
                o +
                " len=" +
                (__b ? __b.length : -1) +
                " s1=" +
                (__ds1 ? __ds1.size + "@" + __ds1.mtimeMs : "-") +
                " s2=" +
                (__ds2 ? __ds2.size + "@" + __ds2.mtimeMs : "-") +
                " sum=" +
                __sum +
                " rng=" +
                ((e.headers && e.headers.range) || "-") +
                " inm=" +
                ((e.headers && e.headers["if-none-match"]) || "-"),
            );
          }
        } catch (_) {}
        return __b;
      })
      .then(
        (e) => {
          let n = "application/octet-stream";
          if (
            (".js" === a
              ? (n = "text/javascript")
              : ".html" === a
                ? (n = "text/html")
                : ".css" === a
                  ? (n = "text/css")
                  : ".svg" === a || ".svgz" === a
                    ? (n = "image/svg+xml")
                    : ".json" === a
                      ? (n = "application/json")
                      : ".wasm" === a
                        ? (n = "application/wasm")
                        : ".png" === a
                          ? (n = "image/png")
                          : (".jpg" !== a && ".jpeg" !== a) || (n = "image/jpeg"),
            null == e)
          ) {
            const e = "read file failed: " + c;
            (t.writeHead(404, {
              "Content-Type": "text/plain",
              "Content-Length": Buffer.byteLength(e),
            }),
              t.write(e));
          } else
            (t.writeHead(200, { "Content-Type": n, "Content-Length": Buffer.byteLength(e) }),
              t.write(e));
          t.end();
        },
        (e) => {
          e && console.error(`Failed to read cache ${o}`, e);
          const n = e?.message ? e.message : String(e ?? ""),
            r = "read file failed: " + c + n;
          (t.writeHead(404, {
            "Content-Type": "text/plain",
            "Content-Length": Buffer.byteLength(r),
          }),
            t.write(r),
            t.end());
        },
      );
  } catch (n) {
    const r = "read file failed: " + e.url;
    (t.writeHead(404, { "Content-Type": "text/plain", "Content-Length": Buffer.byteLength(r) }),
      t.write(r),
      t.end());
  }
};
function mkRes() {
  return {
    code: 0,
    headers: null,
    body: null,
    ended: false,
    writeHead(c, h) {
      this.code = c;
      this.headers = h;
    },
    write(b) {
      this.body = b;
    },
    end() {
      this.ended = true;
    },
  };
}
async function call(url, headers) {
  const res = mkRes();
  handler({ url: url, headers: headers || {} }, res);
  await new Promise((r2) => setTimeout(r2, 30));
  return res;
}
(async () => {
  logs.length = 0;
  let res = await call("/atlas/a-1/merged_image.png", {});
  origLog(
    "T1 code=" +
      res.code +
      " len=" +
      (res.body ? res.body.length : -1) +
      " diag=" +
      logs.some((l) => l.includes("[CACHEDIAG]")),
  );
  if (!(
    res.code === 200 &&
    (res.body ? res.body.length : -1) === 800 &&
    logs.some((l) => l.includes("[CACHEDIAG]"))
  ))
    failures.push("T1");
  logs.length = 0;
  res = await call("/atlas/a-1/merged_image.png", { range: "bytes=0-99" });
  const d2 = logs.find((l) => l.includes("[CACHEDIAG]")) || "";
  origLog(
    "T2 range ignored full len=" +
      (res.body ? res.body.length : -1) +
      " rngLogged=" +
      d2.includes("rng=bytes=0-99"),
  );
  if (!((res.body ? res.body.length : -1) === 800 && d2.includes("rng=bytes=0-99")))
    failures.push("T2");
  logs.length = 0;
  res = await call("/other/file.txt", {});
  origLog(
    "T3 code=" + res.code + " diagShouldBeFalse=" + !logs.some((l) => l.includes("[CACHEDIAG]")),
  );
  if (!(res.code === 200 && !logs.some((l) => l.includes("[CACHEDIAG]")))) failures.push("T3");
  // T4 variant of the original all-stat-throw case: entry StatSync throws, 2nd StatSync returns null (instead of throwing). The entry catch sets __ds1=null, so [CACHEDIAG] must log s1=- s2=- and still serve 200. Original all-throw also threw on the 2nd call, which the diag try/catch swallows before logging, so it cannot exercise the log line.
  statSeq = ["throw", null];
  statCalls = 0;
  logs.length = 0;
  res = await call("/atlas/a-1/merged_image.png", {});
  const d4 = logs.find((l) => l.includes("[CACHEDIAG]")) || "";
  origLog(
    "T4 entryThrow+secondNull code=" +
      res.code +
      " len=" +
      (res.body ? res.body.length : -1) +
      " diagHasDashS1S2=" +
      (d4.includes("s1=-") && d4.includes("s2=-")),
  );
  if (!(
    res.code === 200 &&
    (res.body ? res.body.length : -1) === 800 &&
    d4.includes("s1=-") &&
    d4.includes("s2=-")
  ))
    failures.push("T4");
  statSeq = null;
  // T4b: StatSync throws only on the first (entry) call, then returns the real stat; the entry catch must still serve 200 and log s1=- with s2=<real>.
  statSeq = ["throw", { size: 800, mtimeMs: 1234 }];
  statCalls = 0;
  logs.length = 0;
  res = await call("/atlas/a-1/merged_image.png", {});
  const d4b = logs.find((l) => l.includes("[CACHEDIAG]")) || "";
  origLog(
    "T4b entryThrowOnly code=" +
      res.code +
      " len=" +
      (res.body ? res.body.length : -1) +
      " diagS1dashS2real=" +
      (d4b.includes("s1=-") && d4b.includes("s2=800@1234")),
  );
  if (!(
    res.code === 200 &&
    (res.body ? res.body.length : -1) === 800 &&
    d4b.includes("s1=-") &&
    d4b.includes("s2=800@1234")
  ))
    failures.push("T4b");
  statSeq = null;
  statSeq = [
    { size: 111, mtimeMs: 1000 },
    { size: 800, mtimeMs: 2000 },
  ];
  statCalls = 0;
  logs.length = 0;
  res = await call("/atlas/a-1/merged_image.png", {});
  const d5 = logs.find((l) => l.includes("[CACHEDIAG]")) || "";
  origLog("T5 torn s1s2differ=" + (d5.includes("s1=111@1000") && d5.includes("s2=800@2000")));
  if (!(d5.includes("s1=111@1000") && d5.includes("s2=800@2000"))) failures.push("T5");
  statSeq = null;
  if (failures.length) {
    console.error("HARNESS FAILURES: " + failures.join(", "));
    process.exit(1);
  }
  origLog("HARNESS DONE");
})().catch((e) => {
  console.error("HARNESS FAIL", e);
  process.exit(1);
});
