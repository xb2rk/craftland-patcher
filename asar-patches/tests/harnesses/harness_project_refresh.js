"use strict";
// harness-inputs: extracted
// harness-set: production
// project-create-refresh spec: file list refresh on CREATE.
// Harness: asserts patched bundle shape in the verification output.
// Run after building the candidate (crafttool build); see asar-patches/README.md.
const assert = require("node:assert/strict"),
  fs = require("fs"),
  path = require("path");
const file = require("../../specs/project-create-refresh.spec.json").files[0];
const { readExtracted } = require("./_lib");
const code = readExtracted(file);
const patch = file.replacements[0].replace;
assert(code.includes(patch));
const tail = ":t==_i.Dq.RENAME&&this.selectSingleFile(e.treeViewData)";
assert(code.includes(patch + tail));
const run = new Function("e", "t", "_i", "cu", patch + tail);
const queue = [],
  types = [],
  children = ["old"];
const vm = {
  $nextTick(fn) {
    queue.push(fn);
  },
  updateFileNodes() {
    this.fileNodes = children;
  },
  setSelectedNodes(v) {
    this.selected = v;
  },
};
function fire(type) {
  run.call(
    vm,
    { fileType: "sprite", treeViewData: "node" },
    type,
    { Dq: { CREATE: 1, REIMPORT: 2 } },
    { er: (t) => types.push(t) },
  );
}
children.push("open");
fire(1);
children.push("drop");
fire(1);
assert.equal(queue.length, 1);
queue.shift()();
assert.deepEqual(vm.fileNodes, children);
assert.notEqual(vm.fileNodes, children);
assert.deepEqual(types, ["sprite", "sprite"]);
fire(2);
assert.deepEqual(vm.selected, ["node"]);
fire(1);
vm._isDestroyed = true;
vm.updateFileNodes = () => assert.fail();
queue.shift()();
