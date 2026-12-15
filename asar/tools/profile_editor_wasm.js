"use strict";
// Build a separate timing-only copy of the pinned Studio editor module.
// Original functions retain their public indices and signatures. New bodies
// live at the tail, so existing direct calls and table entries need no edits.
const fs = require("node:fs");
const path = require("node:path");
const crypto = require("node:crypto");
const assert = require("node:assert/strict");
const hash = (b) => crypto.createHash("sha256").update(b).digest("hex");
const sourceHash = "998fd2adcef5d173b35b16b38680bfb27b9ae9263ad43f6c101e56008eef8197";
const targets = {
  13473: "cachedTransform",
  59772: "localPosition",
  59779: "localEuler",
  59791: "localScale",
  57425: "baseInit",
  57426: "userData",
  12656: "jsonObject",
  28210: "groupInit",
  25421: "uiEntity",
  25498: "widgetEntity",
  25447: "imageEntity",
  25566: "labelEntity",
  25302: "buttonEntity",
  25620: "layoutEntity",
  25656: "panelEntity",
  25736: "scrollEntity",
  25370: "listEntity",
  25773: "textureEntity",
  21783: "rectInit",
  21873: "widgetInit",
  22129: "labelInit",
  22251: "panelInit",
  22595: "spriteInit",
  57091: "load",
  43659: "jsonRead",
  24774: "scene",
  27208: "initUI",
  27209: "initWidget",
  24811: "callback",
  24783: "unload",
  24784: "clearEntities",
  12650: "jsonWrite",
  57421: "entityInit",
  24798: "depth",
  24778: "selector",
  9765: "forceLayout",
  9766: "layout",
  10107: "textEnable",
  77347: "resourceLoad",
  59630: "destroy",
  56728: "createObject",
  43562: "addComponent",
};
const cat = (...pieces) => Buffer.concat(pieces.map((x) => Buffer.from(x)));
function u(n) {
  const bytes = [];
  do {
    const low = n & 127;
    n >>>= 7;
    bytes.push(low | (n ? 128 : 0));
  } while (n);
  return Buffer.from(bytes);
}
function sized(v) {
  return cat(u(v.length), v);
}
function reader(b) {
  let p = 0;
  function take(len) {
    assert(p + len <= b.length);
    const out = b.subarray(p, p + len);
    p += len;
    return out;
  }
  function num() {
    let v = 0;
    for (let i = 0; i < 5; i++) {
      const byte = take(1)[0];
      v += (byte & 127) * 2 ** (7 * i);
      if (!(byte & 128)) return v;
    }
    throw new Error("invalid index");
  }
  return { take, num, block: () => take(num()), remaining: () => b.length - p };
}
function extended(section, extra) {
  const r = reader(section),
    n = r.num();
  return cat(u(n + extra.length), r.take(r.remaining()), ...extra);
}
function timedBody(id, args, clock, ms, count, enabled, total, self, range) {
  // Place the original result below the measurement operands on the stack.
  const start = u(args);
  const elapsed = cat([0x10], u(clock), [0x20], start, [0xa1]); // now - start
  const invoke = cat(...Array.from({ length: args }, (_, j) => cat([0x20], u(j))), [0x10], u(id));
  // Subtract the sum of all timed descendants' self time exactly once.
  // Untimed child work stays attributed to the nearest timed ancestor.
  const track = total !== undefined,
    base = u(args + 1),
    duration = u(args + 2);
  return cat(
    [1, track ? 3 : 1, 0x7c],
    // No clock or counter updates outside UI preview dispatch.
    [0x23],
    u(enabled),
    [0x45, 0x04, 0x40],
    invoke,
    [0x0f, 0x0b],
    track ? cat([0x23], u(total), [0x21], base) : [],
    [0x10],
    u(clock),
    [0x21],
    start,
    range
      ? cat(
          [0x23],
          u(range.first),
          [0x44, 0, 0, 0, 0, 0, 0, 0, 0, 0x61, 0x04, 0x40, 0x20],
          start,
          [0x24],
          u(range.first),
          [0x0b],
        )
      : [],
    invoke,
    [0x23],
    u(ms),
    elapsed,
    track ? cat([0x22], duration) : [],
    [0xa0, 0x24],
    u(ms),
    track
      ? cat(
          [0x23],
          u(self),
          [0x20],
          duration,
          [0x23],
          u(total),
          [0x20],
          base,
          [0xa1, 0xa1, 0xa0, 0x24],
          u(self),
          [0x20],
          base,
          [0x20],
          duration,
          [0xa0, 0x24],
          u(total),
        )
      : [],
    range
      ? cat(
          [0x23],
          u(range.peak),
          [0x20],
          duration,
          [0xa5, 0x24],
          u(range.peak),
          [0x20],
          start,
          [0x20],
          duration,
          [0xa0, 0x24],
          u(range.last),
        )
      : [],
    [0x23],
    u(count),
    [0x41, 1, 0x6a, 0x24],
    u(count),
    [0x0b],
  );
}
function profile(input) {
  return instrument(input, sourceHash, targets);
}
function instrument(input, pinned, targets, exclusive = false, ranges = false) {
  assert(!ranges || exclusive);
  assert.equal(hash(input), pinned, "Unsupported WASM build");
  const original = new WebAssembly.Module(input);
  const imports = WebAssembly.Module.imports(original);
  assert(imports.every((x) => x.kind === "function"));
  const clock = imports.findIndex((x) => x.module === "env" && x.name === "emscripten_get_now");
  assert(clock >= 0);
  const r = reader(input),
    header = r.take(8),
    sections = new Map();
  while (r.remaining()) {
    const id = r.take(1)[0];
    assert(!sections.has(id));
    sections.set(id, r.block());
  }
  const types = reader(sections.get(1)),
    params = [];
  for (let i = types.num(); i > 0; i--) {
    assert.equal(types.take(1)[0], 0x60);
    params.push(types.block().length);
    types.block();
  }
  const functions = reader(sections.get(3)),
    code = reader(sections.get(10));
  const n = functions.num(),
    base = imports.length,
    globalBase = reader(sections.get(6)).num();
  assert.equal(code.num(), n);
  const globals = [],
    exports = [],
    added = [],
    newTypes = [],
    bodies = [];
  function metric(name, decl) {
    const id = globalBase + globals.length;
    globals.push(Buffer.from(decl));
    exports.push(cat(sized(Buffer.from(name)), [3], u(id)));
    return id;
  }
  const enabled = metric("fc_active", [0x7f, 1, 0x41, 0, 0x0b]);
  const double = (name) => metric(name, [0x7c, 1, 0x44, 0, 0, 0, 0, 0, 0, 0, 0, 0x0b]);
  const total = exclusive ? double("fc_total") : undefined;
  for (let i = 0; i < n; i++) {
    const type = functions.num(),
      body = code.block(),
      name = targets[i + base];
    if (!name) {
      bodies.push(sized(body));
      continue;
    }
    const ms = metric("fc_ms_" + name, [0x7c, 1, 0x44, 0, 0, 0, 0, 0, 0, 0, 0, 0x0b]);
    const count = metric("fc_n_" + name, [0x7f, 1, 0x41, 0, 0x0b]);
    const self = exclusive ? double("fc_self_" + name) : undefined;
    const range = ranges
      ? {
          first: double("fc_first_" + name),
          last: double("fc_last_" + name),
          peak: double("fc_peak_" + name),
        }
      : undefined;
    bodies.push(
      sized(
        timedBody(
          base + n + added.length,
          params[type],
          clock,
          ms,
          count,
          enabled,
          total,
          self,
          range,
        ),
      ),
    );
    added.push(sized(body));
    newTypes.push(u(type));
  }
  assert.equal(added.length, Object.keys(targets).length);
  sections.set(3, extended(sections.get(3), newTypes));
  sections.set(6, extended(sections.get(6), globals));
  sections.set(7, extended(sections.get(7), exports));
  sections.set(10, Buffer.concat([u(n + added.length), ...bodies, ...added]));
  const out = cat(header, ...Array.from(sections, ([id, data]) => cat([id], sized(data))));
  const mod = new WebAssembly.Module(out);
  assert.deepEqual(WebAssembly.Module.imports(mod), imports);
  const all = WebAssembly.Module.exports(mod);
  assert.deepEqual(all.slice(0, -exports.length), WebAssembly.Module.exports(original));
  assert.equal(all.filter((x) => x.name.startsWith("fc_")).length, exports.length);
  return out;
}
if (require.main === module) {
  const studio =
    process.env.CRAFTLAND_STUDIO_DIR ||
    path.join(process.env.LOCALAPPDATA, "Programs/Craftland Studio");
  const input = path.join(studio, "resources/LocalData/EditorApp/Build/EditorApp.wasm");
  const out = profile(fs.readFileSync(input));
  const dst = path.resolve(__dirname, "../../out/asar/EditorApp.fc-u5.wasm");
  fs.mkdirSync(path.dirname(dst), { recursive: true });
  fs.writeFileSync(dst, out);
  console.log(dst, hash(out));
}
module.exports = { timedBody, targets, profile, instrument, cat, u, sized };
