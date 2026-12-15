"use strict";
// Decode direct calls only. Refuse unfamiliar instructions instead of scanning raw bytes.
const fs = require("fs"),
  path = require("path"),
  crypto = require("crypto"),
  assert = require("assert");
const dir = process.argv[2];
const data = fs.readFileSync(path.join(dir, "GameApp.wasm"));
assert.equal(
  crypto.createHash("sha256").update(data).digest("hex"),
  require("./profile_game_wasm").sourceHash,
);
const names = JSON.parse(fs.readFileSync(path.join(dir, "GameApp.symbols.json")));
const selected = new Set(process.argv.slice(3).map(Number));
let i = 8;
function num() {
  let n = 0,
    k = 1;
  for (let j = 0; j < 10; j++) {
    if (i >= data.length) throw Error("truncated");
    const b = data[i++];
    n += (b & 127) * k;
    if (b < 128) return n;
    k *= 128;
  }
  throw Error("bad LEB");
}
function calls(end) {
  const counts = new Map();
  for (let j = num(); j > 0; j--) {
    num();
    i++;
  }
  while (i < end) {
    const op = data[i++];
    if (op === 16) {
      const to = num();
      counts.set(to, (counts.get(to) || 0) + 1);
    } else if (op === 17) {
      num();
      num();
      counts.set("indirect", (counts.get("indirect") || 0) + 1);
    } else if (op === 14) {
      for (let n = num(); n >= 0; n--) num();
    } else if (op >= 40 && op <= 62) {
      num();
      num();
    } else if ([2, 3, 4, 12, 13, 63, 64, 65, 66].includes(op) || (op >= 32 && op <= 36)) num();
    else if (op === 67) i += 4;
    else if (op === 68) i += 8;
    else if ([0, 1, 5, 11, 15, 26, 27].includes(op) || (op >= 69 && op <= 196)) continue;
    else throw Error("unsupported opcode " + op);
  }
  assert.equal(i, end);
  return [...counts].map(([id, n]) => [id, n, (names[id] || "").split("_m")[0]]);
}
const base = WebAssembly.Module.imports(new WebAssembly.Module(data)).length;
while (i < data.length) {
  const kind = data[i++],
    size = num(),
    end = i + size;
  if (kind === 10) {
    const n = num();
    for (let id = base; id < base + n; id++) {
      const length = num(),
        next = i + length;
      if (selected.has(id)) console.log(JSON.stringify({ id, length, calls: calls(next) }));
      i = next;
    }
  }
  i = end;
}
