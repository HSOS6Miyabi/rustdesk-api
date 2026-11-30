"use strict";
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

function solidFrame(width, height, y, u, v) {
  const plane = (w, h, value) => ({bytes: Buffer.alloc(w * h, value), stride: w});
  return {format: {displayWidth: width, displayHeight: height}, y: plane(width, height, y),
    u: plane(width / 2, height / 2, u), v: plane(width / 2, height / 2, v)};
}

test('the software renderer retains the first pending frame and outputs RGBA after resizing', {timeout: 5000}, async () => {
  const web = path.resolve(__dirname, '../..');
  let deliver, load, first;
  const frames = [];
  const loaded = new Promise(resolve => {load = resolve;});
  const painted = new Promise(resolve => {first = resolve;});
  const self = {
    addEventListener(name, fn) {assert.equal(name, 'message'); deliver = frame => fn({data: frame});},
    postMessage(pixels) {frames.push(pixels); first();}
  };
  vm.runInNewContext(fs.readFileSync(path.join(web, 'yuv.js'), 'utf8'),
    {fetch: () => loaded, self, WebAssembly, Uint8Array, Uint32Array, setTimeout});
  deliver(solidFrame(160, 120, 81, 90, 240));
  assert.equal(frames.length, 0);
  load({ok: true, arrayBuffer: () => fs.promises.readFile(path.join(web, 'yuv.wasm'))});
  await painted;
  assert.ok(frames[0][0] > 240 && frames[0][2] < 10);
  deliver(solidFrame(1920, 1080, 41, 240, 110));
  assert.equal(frames[1].length, 1920 * 1080 * 4);
  assert.ok(frames[1][2] > 240 && frames[1][0] < 10);
  assert.equal(frames[1].at(-1), 255);
});
