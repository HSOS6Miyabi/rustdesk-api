"use strict";

let converter;
let pendingFrame;
const buffers = new Map();

function reserve(name, size) {
  let buffer = buffers.get(name);
  if (!buffer || buffer.capacity < size) {
    if (buffer) { converter.free(buffer.ptr); buffers.delete(name); }
    const ptr = converter.malloc(size);
    if (!ptr) throw new Error("Insufficient memory for video frame");
    buffer = {ptr, capacity: size};
    buffers.set(name, buffer);
  }
  return buffer.ptr;
}

function present(frame) {
  const {displayWidth: width, displayHeight: height} = frame.format;
  const size = width * height * 4;
  if (!Number.isSafeInteger(size) || size <= 0 || size > 128 * 1024 * 1024) {
    throw new RangeError("Invalid video frame dimensions");
  }
  const y = reserve("Y", frame.y.bytes.length);
  const u = reserve("U", frame.u.bytes.length);
  const v = reserve("V", frame.v.bytes.length);
  const dest = reserve("output", size);
  // An allocation may grow WebAssembly memory and invalidate earlier views.
  const heap = new Uint8Array(converter.memory.buffer);
  heap.set(frame.y.bytes, y); heap.set(frame.u.bytes, u); heap.set(frame.v.bytes, v);
  converter.yuv420_rgb24_std(width, height, y, u, v, frame.y.stride, frame.v.stride, dest, width * 4, 1);
  // The bundled converter writes B,G,R,x; Flutter consumes opaque R,G,B,A.
  const input = new Uint32Array(converter.memory.buffer, dest, size / 4);
  const output = new Uint32Array(input.length);
  for (let i = 0; i < input.length; i++) {
    const px = input[i];
    output[i] = 0xff000000 | ((px & 255) << 16) | (px & 0xff00) | ((px >>> 16) & 255);
  }
  self.postMessage(new Uint8Array(output.buffer), [output.buffer]);
}

self.addEventListener("message", ({data}) => {
  if (converter) present(data);
  else pendingFrame = data;
});

fetch("yuv.wasm").then(async response => {
  if (!response.ok) throw new Error(`Video converter returned HTTP ${response.status}`);
  converter = (await WebAssembly.instantiate(await response.arrayBuffer())).instance.exports;
  if (pendingFrame) { const frame = pendingFrame; pendingFrame = undefined; present(frame); }
}).catch(error => { setTimeout(() => { throw error; }, 0); });
