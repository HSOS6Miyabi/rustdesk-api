"use strict";
const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");
const ts = require("typescript");

function translator(search = "") {
  const modules = new Map();
  function load(name) {
    if (modules.has(name)) return modules.get(name);
    const filename = path.join(__dirname, "../src", name + ".ts");
    const code = ts.transpileModule(fs.readFileSync(filename, "utf8"), {
      compilerOptions: { module: ts.ModuleKind.CommonJS },
    }).outputText;
    const exports = {};
    modules.set(name, exports);
    vm.runInNewContext(code, {
      exports, require: id => load(path.basename(id)),
      window: { location: { search } }, URLSearchParams,
    }, { filename });
    return exports;
  }
  return load("webclient_translation").translate;
}

const labels = {
  "Scale original": "原始尺寸",
  "Scale adaptive": "适应窗口",
  "Scale custom": "自定义缩放",
  "Image Quality": "画质",
  "Follow remote cursor": "跟随远程光标",
  "Follow remote window focus": "跟随远程窗口焦点",
  "Zoom cursor": "缩放光标",
  "Show quality monitor": "显示质量监测",
  "terminal-admin-login-tip": "请输入被控端的管理员账号和密码。",
};
test("WebClient localizes every remote display label and admin hint in simplified Chinese", () => {
  const translate = translator();
  for (const locale of ["cn", "zh", "zh_CN", "zh-CN", "zh-Hans", "zh-Hans-CN"]) {
    for (const [key, value] of Object.entries(labels)) {
      assert.equal(translate(locale, key), value, locale + ": " + key);
    }
  }
  assert.equal(translator("?lang=cn")("en_US", "Image Quality"), "画质");
});
test("English and other locales retain menu labels and cannot expose the raw admin hint", () => {
  const translate = translator();
  for (const key of Object.keys(labels).filter(key => key !== "terminal-admin-login-tip")) {
    assert.equal(translate("en_US", key), key);
  }
  const englishHint = "Enter the username and password of an administrator on the remote device.";
  assert.equal(translate("en_US", "terminal-admin-login-tip"), englishHint);
  assert.equal(translate("de_DE", "terminal-admin-login-tip"), englishHint);
  assert.equal(translator("?lang=en")("zh_CN", "terminal-admin-login-tip"), englishHint);
  assert.equal(translate("zh_TW", "Password"), "密碼");
  assert.equal(translate("zh_CN", "Password"), "密码");
  assert.equal(translate("zh_CN", "unknown-webclient-key"), "unknown-webclient-key");
  assert.equal(translate("en_US", "verify_rustdesk_password_tip"), "Please enter your password");
});

const extraDisplayLabels = {"Decrease": "缩小", "Increase": "放大", "True color (4:4:4)": "真彩模式（4:4:4）"};
const androidNavigationLabels = {"Back": "回退", "Home": "主页", "Apps": "应用"};

test("the rebuilt WebClient bundle contains the localized UI and readable English hint", () => {
  // Vite can emit literal Unicode or escape it during minification.
  const bundle = fs.readFileSync(path.join(__dirname, "../dist/index.js"), "utf8")
    .replace(/\\u([0-9a-f]{4})/gi, (_, value) => String.fromCharCode(parseInt(value, 16)));
  for (const [key, value] of Object.entries({...labels, ...extraDisplayLabels, ...androidNavigationLabels})) {
    assert.ok(bundle.includes(value), "stale generated WebClient bundle, missing: " + key);
  }
  assert.ok(bundle.includes("Enter the username and password of an administrator on the remote device."));
});

test("WebClient display menu localizes scale controls and true-color label without changing fallback", () => {
  const translate = translator();
  for (const [key, value] of Object.entries(extraDisplayLabels)) {
    assert.equal(translate("zh_CN", key), value, key);
    assert.equal(translator("?lang=zh-Hans")("en_US", key), value, key);
    assert.equal(translate("en_US", key), key);
    assert.equal(translator("?lang=en")("zh_CN", key), key);
  }
  assert.equal(translate("zh_TW", "Password"), "密碼");
  assert.equal(translate("zh_CN", "unknown-webclient-display-label"), "unknown-webclient-display-label");
});


test("WebClient uses upstream Chinese labels for Android navigation without changing fallbacks", () => {
  const translate = translator();
  for (const [key, value] of Object.entries(androidNavigationLabels)) {
    assert.equal(translate("zh_CN", key), value);
    assert.equal(translator("?lang=zh-Hans")("en_US", key), value);
    assert.equal(translate("en_US", key), key);
    assert.equal(translate("unknown_ZZ", key), key);
  }
});
