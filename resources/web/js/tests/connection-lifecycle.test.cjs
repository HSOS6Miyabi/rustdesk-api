"use strict";

const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");
const ts = require("typescript");

const source = file => fs.readFileSync(path.resolve(__dirname, "../src", file), "utf8");
const compiled = ts.transpileModule(source("connection.ts"), {compilerOptions: {
  module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2020, esModuleInterop: true
}}).outputText;

function deferred() {
  let resolve, reject;
  const promise = new Promise((ok, fail) => { resolve = ok; reject = fail; });
  return {promise, resolve, reject};
}
// Let the current chain of microtasks settle. All delays are explicit gates.
const tick = () => new Promise(resolve => setImmediate(resolve));

async function fixture({rtc = true, reply, relayOpen, software = false,
  host = "desktop.example.test", relay = "", wsHost = ""} = {}) {
  const sockets = [], peers = [], events = [], errors = [], decoders = [], paints = [];
  const window = {ws_host: wsHost, onRgba: (...args) => paints.push(args), frameElement: {dataset: {
    rustdeskHost: host, rustdeskKey: "fixture", rustdeskWebrtc: rtc ? "Y" : "N"
  }}};
  const globals = {
    __esModule: true,
    getConn: () => window.curConn,
    getPeers: () => ({}),
    msgbox: (type, title, text) => errors.push([type, title, text]),
    pushEvent: (name, value) => events.push({name, value})
  };

  class Stream {
    readers = [];
    next() {
      if (this.closed) return Promise.reject(Error("transport closed"));
      this.reader = deferred();
      this.readers.push(this.reader);
      return this.reader.promise;
    }
    close() {
      this.closed = true;
      for (const reader of this.readers) reader.reject(Error("transport closed"));
    }
  }
  class Socket extends Stream {
    constructor(uri, signal) {
      super();
      this.signal = signal;
      this.uri = uri;
      sockets.push(this);
    }
    async open() { if (!this.signal) await relayOpen?.promise; }
    sendRendezvous(data) { this.request = data; }
    sendMessage(data) { this.message = data; }
    sendWebRTCOffer(data) { this.offer = data; }
    async next() {
      if (!this.signal) return super.next();
      if (reply) return reply.promise;
      if (rtc && !this.offer) return {relay_response: {refuse_reason: "unexpected second attempt"}};
      return {relay_response: {uuid: "leg", version: "1.5.3", relay_server: relay, pk: Uint8Array.of(1),
        webrtc_sdp_answer: this.offer ? "fixture" : ""}};
    }
  }
  class Peer {
    constructor() { peers.push(this); }
    createDataChannel() { return this.channel = {readyState: "connecting"}; }
    async createOffer() { return {type: "offer", sdp: "fixture"}; }
    async setLocalDescription(value) { this.localDescription = value; }
    async setRemoteDescription() { this.channel.readyState = "open"; }
    close() { this.closed = true; }
  }
  class RTC extends Stream {
    constructor(peer) { super(); this.peer = peer; }
    close() { super.close(); this.peer.close(); }
  }
  const request = {fromPartial: data => data};
  const imports = {
    "./globals": globals, "./websock": Socket, "./webrtc_transport": RTC,
    "./rendezvous.js": {PunchHoleRequest: request, RequestRelay: request,
      ConnType: {FILE_TRANSFER: 1, DEFAULT_CONN: 0}, NatType: {SYMMETRIC: 2}},
    "./webrtc_protocol": {encodeWebRTCEndpoint: () => "offer", decodeWebRTCEndpoint: () => ({}),
      fingerprintFromSDP: () => "fixture"},
    "./native_video.mjs": {discoverNativeVideoCodecs: async () => software ? {} : {vp9: {}}},
    "./video_pacing.mjs": await import("../src/video_pacing.mjs"),
    "./codec": {loadVp9: async ready => { decoders.push(ready); }}
  };
  const mod = {exports: {}};
  vm.runInNewContext(compiled, {
    module: mod, exports: mod.exports, require: name => imports[name] || {},
    window, location: {protocol: "https:"}, RTCPeerConnection: Peer,
    localStorage: {getItem: () => null}, sessionStorage: {getItem: () => null},
    console: {log() {}, warn() {}, debug() {}}, setTimeout, clearTimeout, performance
  });

  // Use the same bridge constructors and ownership boundaries as session_start.
  const bridge = source("globals.js");
  const context = {
    window, Connection: mod.exports.default, setConn: conn => { window.curConn = conn; },
    BrowserFileTransfer: (await import("../src/browser_file_transfer.mjs")).BrowserFileTransfer,
    BrowserFileClipboard: (await import("../src/browser_clipboard_files.mjs")).BrowserFileClipboard,
    pushEvent: globals.pushEvent, suspendClipboardInput() {}, announceClipboardReady() {}, reportFileClipboardStatus() {}, decompress() {}
  };
  vm.runInNewContext(bridge.slice(bridge.indexOf("export function newConn()"),
    bridge.indexOf("function openLocalFilePicker(")).replaceAll("export function", "function"), context);
  globals.attachSessionBridges = context.attachSessionBridges;
  const conn = context.newConn();
  conn.secure = async () => true;
  return {conn, sockets, peers, events, errors, decoders, paints};
}

test("close while RTC signaling is pending discards the late relay plan", async () => {
  const reply = deferred();
  const {conn, sockets, peers, events, errors} = await fixture({reply});
  const run = conn.start("desk");
  await tick();
  conn.close();
  const stopped = sockets[0].closed && peers[0].closed;
  reply.resolve({relay_response: {uuid: "late", version: "1.5.3"}});
  await tick();
  conn.close();
  await run;
  assert.ok(stopped);
  assert.equal(sockets.length, 1);
  assert.deepEqual([events, errors], [[], []]);
});

test("close during a pending relay open prevents a late request and ready event", async () => {
  const relayOpen = deferred();
  const {conn, sockets, events, errors} = await fixture({rtc: false, relayOpen});
  const run = conn.start("desk");
  await tick();
  conn.close();
  relayOpen.resolve();
  await tick();
  conn.close();
  await run;
  assert.equal(sockets.length, 2);
  assert.ok(sockets[1].closed);
  assert.equal(sockets[1].request, undefined);
  assert.deepEqual([events, errors], [[], []]);
});

test("reconnecting an active direct session owns just one new route and reader", async () => {
  const {conn, sockets, events, errors} = await fixture();
  const first = conn.start("desk");
  await tick();
  const second = conn.reconnect();
  await tick();
  const current = conn._ws;
  conn.close();
  await Promise.all([first, second]);
  assert.ok(current?.reader);
  assert.deepEqual(sockets.map(socket => socket.offer?.id), ["desk", "desk"]);
  assert.deepEqual(events.map(event => event.value.direct), [true, true]);
  assert.deepEqual(errors, []);
});

test("a dropped established direct channel reports one error without starting another route", async () => {
  const {conn, sockets, errors} = await fixture();
  const run = conn.start("desk");
  await tick();
  conn._ws.close();
  await run;
  assert.equal(sockets.length, 1);
  assert.equal(errors.length, 1);
  assert.match(errors[0][2], /transport closed/);
});

test("a completed handshake after cancellation does not announce the old transport", async () => {
  const {conn, events, errors, sockets} = await fixture();
  const ready = deferred();
  conn.secure = () => ready.promise;
  const run = conn.start("desk");
  await tick();
  conn.close();
  ready.resolve(true);
  await run;
  assert.equal(sockets.length, 1);
  assert.deepEqual([events, errors], [[], []]);
});

test("reconnect replaces closed file bridges and suppresses an old directory callback", async () => {
  const {conn, sockets, events, errors} = await fixture({rtc: false});
  conn.setSessionMode("file");
  const first = conn.start("desk");
  await tick();
  const old = conn._fileBridge, clipboard = conn._fileClipboard, done = deferred();
  old.handleMessage = () => done.promise;
  conn._ws.reader.resolve({file_response: {dir: {id: 7}}});
  await tick();
  const second = conn.reconnect();
  await tick();
  const restarted = !conn._fileBridge.closed && !conn._fileClipboard.closed;
  done.resolve(false);
  await tick();
  conn.close();
  await Promise.all([first, second]);
  assert.ok(old.closed && clipboard.closed && restarted);
  assert.notEqual(conn._fileBridge, old);
  assert.notEqual(conn._fileClipboard, clipboard);
  assert.deepEqual(sockets.filter(s => !s.signal).map(s => s.request.request_relay.uuid), ["leg", "leg"]);
  assert.deepEqual(events.map(event => event.name), ["connection_ready", "connection_ready"]);
  assert.deepEqual(errors, []);
});

test("reconnect during VP9 initialization keeps the target, discarding the old decoder", async () => {
  const {conn, sockets, errors, decoders} = await fixture({software: true});
  const first = conn.start("desk");
  await tick();
  const second = conn.reconnect();
  await tick();
  let retired = 0;
  decoders[0]({close() { retired++; }});
  decoders[1]?.({close() {}});
  await tick();
  conn.close();
  await Promise.all([first, second]);
  assert.equal(retired, 1);
  assert.equal(decoders.length, 2);
  assert.deepEqual(sockets.map(socket => socket.offer?.id), ["desk"]);
  assert.deepEqual(errors, []);
});

test("late software and native frame completions cannot paint or acknowledge after close", async () => {
  const {conn, paints, errors} = await fixture();
  const copy = deferred();
  const pending = conn.drawNativeFrame({displayWidth: 1, displayHeight: 1, copyTo: () => copy.promise}, 0);
  let complete, acknowledgements = 0;
  conn._videoDecoder = {close() {}, frameBuffer: {}, processFrame(_data, cb) { complete = cb; }};
  conn.sendVideoReceived = () => acknowledgements++;
  conn.setDraw(frame => paints.push(frame));
  conn.handleVideoFrame({vp9s: {frames: [{data: Uint8Array.of(0)}]}});
  conn.close();
  copy.resolve();
  await pending;
  complete(true);
  assert.deepEqual([paints, errors, acknowledgements], [[], [], 0]);
});

test("ID and relay WebSockets retain IPv6 literals, custom offsets and configured HTTPS routing", async () => {
  for (const [host, relay, wsHost, signalURI, relayURI] of [
    ["desktop.example.test", "", "", "desktop.example.test:21118", "desktop.example.test:21119"],
    ["192.0.2.10:22116", "relay.example.test:22117", "", "192.0.2.10:22118", "relay.example.test:22119"],
    ["[2001:db8::1]:22116", "[2001:db8::2]:22117", "", "[2001:db8::1]:22118", "[2001:db8::2]:22119"],
    ["2001:db8::3", "", "", "[2001:db8::3]:21118", "[2001:db8::3]:21119"],
    ["[2001:db8::4]", "", "wss://proxy.example.test/", "proxy.example.test/ws/id", "proxy.example.test/ws/relay"]
  ]) {
    const {conn, sockets, errors} = await fixture({rtc: false, host, relay, wsHost});
    const run = conn.start("desk");
    await tick();
    conn.close();
    await run;
    assert.deepEqual(sockets.map(s => s.uri), ["wss://" + signalURI, "wss://" + relayURI]);
    assert.deepEqual(errors, []);
  }
});

test("a cancelled download cannot update the directory view, but ordinary listings still work", async () => {
  const {conn, events} = await fixture({rtc: false});
  conn.setSessionMode("file");
  const run = conn.start("desk");
  await tick();
  conn._fileBridge.startDownload({id: 9, path: "/fixture"});
  conn._fileBridge.cancel(9);
  for (const id of [9, 0]) {
    conn._ws.reader.resolve({file_response: {dir: {id, entries: []}}});
    await tick();
  }
  conn.close();
  await run;
  const listings = events.filter(event => event.name === "file_dir");
  assert.deepEqual(listings.map(event => JSON.parse(event.value.value).id), [0]);
});
