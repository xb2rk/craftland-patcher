const assert = require('node:assert/strict');
const { test } = require('node:test');
const { profilerFor } = require('./spec.cjs');
const project = () => String.raw`D:\Craftland Projects\PlantsVsZombiesFCC`;

test('Run Game spans preserve results, errors and timing', async () => {
  const lines = [];
  let now = 0;
  const measure = profilerFor({}, project, () => 'run-1', () => now, line => lines.push(line));
  assert.equal(await measure('resource.atlas', async () => { now += 40; return 123; }), 123);
  const failure = new Error('cancelled');
  await assert.rejects(measure('exportMainScene', () => { now += 12; throw failure; }), error => error === failure);
  assert.deepEqual(lines.map(line => JSON.parse(line.slice('Phase310Post '.length))), [
    { runId: 'run-1', stage: 'resource.atlas', milliseconds: 40, status: 'returned' },
    { runId: 'run-1', stage: 'exportMainScene', milliseconds: 12, status: 'threw' },
  ]);
});

test('Publish and release builds are outside the profiler', () => {
  for (const params of [{ buildSource: 'publish' }, { type: 'release' }, { buildConfig: 'release' }, { type: 'prebuild' }]) {
    assert.equal(profilerFor(params, project, () => '', () => 0, () => {}), undefined);
  }
});

test('Run Game profiling is limited to the two trial project names', () => {
  assert.equal(profilerFor({}, () => 'D:/Craftland Projects/Bee-Swarm', () => '', () => 0, () => {}), undefined);
  assert.equal(typeof profilerFor({}, () => 'D:/Craftland Projects/DigAPet/', () => '', () => 0, () => {}), 'function');
  assert.equal(profilerFor({}, () => { throw new Error('project unavailable'); }, () => '', () => 0, () => {}), undefined);
});

test('a logging failure preserves the build result', async () => {
  const measure = profilerFor({}, project, () => 'run-1', () => 0, () => { throw new Error('log unavailable'); });
  assert.equal(await measure('runServer', () => 17), 17);
});
