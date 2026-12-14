"use strict";
// startup-cache spec: app:// RAM cache handler guard.
// Harness: asserts patched bundle shape in asar-patches/out-spec2/extracted.
// Run after building the candidate (scripts/build_all.py); see asar-patches/README.md.
const failures = [];
const __dirname = "/res";
let handlers = {};
const d = {
  protocol: {
    handle: (e, fn) => {
      handlers[e] = fn;
    },
  },
};
let readCount = 0;
let statMode = "ok";
let fileMtime = 999;
const fileBody = Buffer.from("APPJS-CONTENT-".repeat(10));
const $ = () => ({
  join: (a, b) =>
    (a.endsWith("/") ? a.slice(0, -1) : a) + "/" + (b.startsWith("/") ? b.slice(1) : b),
  extname: (s) => {
    const k = s.lastIndexOf(".");
    return k >= 0 ? s.slice(k) : "";
  },
});
const provider = {
  GetPathProvider: () => ({ GetResourceDirName: () => "LocalData" }),
  StatSync: (p) => {
    if (statMode === "throw") throw new Error("statfail");
    if (statMode === "missing") return null;
    return { size: 12345, mtimeMs: fileMtime };
  },
  ReadFile: async (p) => {
    readCount++;
    return Buffer.from(fileBody);
  },
};
const E = { Get: (x) => provider };
const ot = {};
try {
  (() => {
    ((__legacy = new Map()), async () => {});
  })();
  console.log("legacy pattern: NO throw");
  failures.push("legacy-pattern");
} catch (e) {
  console.log("legacy pattern throws ReferenceError:", e.constructor.name);
  if (e.constructor.name !== "ReferenceError") failures.push("legacy-pattern");
}
class T {
  createScheme(e, t = __dirname) {
    let __sc = new Map();
    d.protocol.handle(e, async (n) => {
      let r = new URL(n.url),
        i = r.pathname,
        o = r.hostname.toLowerCase();
      (console.log(n.url), (i = decodeURI(i)));
      const s = $().extname(i).toLowerCase();
      let a = __dirname,
        c = E.Get(ot);
      (i.includes(c.GetPathProvider().GetResourceDirName()) && (a = t),
        ("cache" == o || "ld" == o) &&
          console.error(
            `${e}://${o}/ are not supported use cache port style instead since multiple projects support`,
          ),
        console.log(`load ${a} / ${i} on ${e}`));
      const __p = $().join(a, i);
      let __hit = null,
        __key = "";
      try {
        const __st = c.StatSync ? c.StatSync(__p) : null;
        if (__st) {
          ((__key = __p + "|" + __st.size + "|" + __st.mtimeMs), (__hit = __sc.get(__key) || null));
        }
      } catch (_) {
        ((__key = ""), (__hit = null));
      }
      const l =
        __hit ||
        (await c.ReadFile(__p).catch((t) => {
          t && console.error(`Failed to read ${i} on ${e} protocol`, t);
        }));
      if (l && __key && l.length < 8388608) {
        if (__sc.size > 4096) __sc.clear();
        __sc.set(__key, l);
      }
      if (!l) return new Response(void 0, { status: 404 });
      let u = "";
      return (
        ".js" === s
          ? (u = "text/javascript")
          : ".html" === s
            ? (u = "text/html")
            : ".css" === s
              ? (u = "text/css")
              : ".svg" === s || ".svgz" === s
                ? (u = "image/svg+xml")
                : ".json" === s
                  ? (u = "application/json")
                  : ".wasm" === s
                    ? (u = "application/wasm")
                    : ".png" === s
                      ? (u = "image/png")
                      : (".jpg" !== s && ".jpeg" !== s) || (u = "image/jpeg"),
        new Response(Buffer.from(l), { status: 200, headers: { "Content-Type": u } })
      );
    });
  }
}
const t = new T();
t.createScheme("app", "/res");
console.log("createScheme registered:", typeof handlers.app);
if (typeof handlers.app !== "function") failures.push("createScheme-registered");
(async () => {
  const req = (u) => ({ url: u });
  let r1 = await handlers.app(req("app://./js/app.js"));
  console.log("r1 status", r1.status, "reads", readCount, "ct", r1.headers.get("content-type"));
  if (!(
    r1.status === 200 &&
    readCount === 1 &&
    r1.headers.get("content-type") === "text/javascript"
  ))
    failures.push("r1");
  let r2 = await handlers.app(req("app://./js/app.js"));
  console.log("r2 status", r2.status, "reads should=1:", readCount);
  if (!(r2.status === 200 && readCount === 1)) failures.push("r2");
  fileMtime = 1000;
  let r3 = await handlers.app(req("app://./js/app.js"));
  console.log("r3 stat-changed reads should=2:", readCount);
  if (!(r3.status === 200 && readCount === 2)) failures.push("r3");
  statMode = "throw";
  let r4 = await handlers.app(req("app://./js/app.js"));
  console.log("r4 stat-throw status should=200:", r4.status, "reads should=3:", readCount);
  if (!(r4.status === 200 && readCount === 3)) failures.push("r4");
  const txt = await r2.text();
  console.log("body ok:", txt.indexOf("APPJS-CONTENT") === 0);
  if (txt.indexOf("APPJS-CONTENT") !== 0) failures.push("body-ok");
  if (failures.length) {
    console.error("HARNESS FAILURES: " + failures.join(", "));
    process.exit(1);
  }
  console.log("HARNESS DONE");
})().catch((e) => {
  console.error("HARNESS FAIL", e);
  process.exit(1);
});
