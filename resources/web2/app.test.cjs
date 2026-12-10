"use strict";

const test = require("node:test");
const assert = require("node:assert/strict");
const vm = require("node:vm");
const fs = require("node:fs");
const path = require("node:path");

const source = fs.readFileSync(path.join(__dirname, "app.js"), "utf8")
  .replace("  localStorage.removeItem(\"access_token\");", "  window.testHooks={state,loadDevices}; localStorage.removeItem(\"access_token\");");

function storage(initial = {}) {
  const values = new Map(Object.entries(initial));
  return {
    getItem(key) { return values.get(key) || null; },
    setItem(key, value) { values.set(key, String(value)); },
    removeItem(key) { values.delete(key); }
  };
}

function createElement(id = "") {
  const listeners = {};
  return {
    id, listeners, value: "", textContent: "", hidden: false, children: [], src: "", title: "",
    className: "", disabled: false, attributes:{}, dataset:{}, classList: { add() {},toggle() {} },
    setAttribute(name,value){this.attributes[name]=String(value);},
    addEventListener(type, fn) { listeners[type] = fn; },
    append(...items) { this.children.push(...items); },
    click(){this.clicked=true;this.listeners.click?.();},
    remove() { this.removed = true; },
    replaceChildren(...items) { this.children = items; },
    focus() {}, scrollIntoView() {},
    querySelector() { return createElement(); },querySelectorAll(){return [];}
  };
}

function fixture(options = {}) {
  const ids = [
    "v2-host", "v2-key", "v2-id", "v2-server-settings", "v2-message","v2-performance-status",
    "engine-state", "shared-info", "shared-items", "shared-login",
    "shared-login-form", "sso-login-link", "connect-form", "v2-disconnect",
    "v2-password-fields","v2-mfa-fields","v2-mfa-code","v2-mfa-label","v2-mfa-cancel","v2-login-submit","v2-pass","v2-captcha-text","v2-console-login","v2-captcha-refresh","v2-shared-pager","v2-shared-prev","v2-shared-next","v2-shared-page",
    "v2-refresh", "v2-captcha", "v2-captcha-image", "v2-webrtc",
    "v2-page-fullscreen", "v2-screen-fullscreen", "v2-fullscreen-exit", "v2-native-client", "v2-clear-password",
    "v2-download-clipboard","v2-clipboard-toggle","v2-clipboard-copy","v2-clipboard-status",
    "v2-clipboard-paste-text","v2-clipboard-text-input","v2-clipboard-text-send",
    "v2-clipboard-progress-panel","v2-clipboard-progress-title","v2-clipboard-progress-file",
    "v2-clipboard-progress-bar","v2-clipboard-progress-stats",
    "v2-clipboard-progress-cancel","v2-clipboard-progress-minimize",
    "v2-clipboard-progress-close","v2-clipboard-select-files","v2-clipboard-input",
    "v2-session-tabs", "v2-session-panels", "v2-empty-session",
    "v2-mode-desktop", "v2-mode-file", "v2-mode-camera", "v2-mode-terminal", "v2-mode-adminTerminal", "v2-device-query", "v2-search-device", "v2-device-results"
  ];
  const elements = new Map(ids.map(id => [id, createElement(id)]));
  const stage=createElement("stage");
  const stageClasses=new Set();
  stage.classList={
    add(name){stageClasses.add(name);},
    contains(name){return stageClasses.has(name);},
    toggle(name,enabled){if(enabled===true)stageClasses.add(name);else stageClasses.delete(name);}
  };
  const docEvents={};
  const frameEvents={};
  const bridgeCommands=[];
  elements.get("v2-native-client").contentWindow={
    addEventListener(type,listener){frameEvents[type]=listener;},
    setByName(name,value){bridgeCommands.push([name,value]);}
  };
  const server = {
    id_server: "desk.example.com:21116",
    key: "test-server-public-key"
  };
  const apiResults = {
    "/config/server": server,
    "/my/peer/list":{list:[{id:"owned-01",hostname:"Owned Workstation",alias:"Office owned",os:"Windows 11"}],total:1},
    "/geoip/lookup": {device_status:{"123456789":options.online??true,"owned-01":true},locations:{},database_ready:false},
    "/shared_devices/list": {
      total: 1,
      list: [{
        id: "123456789", hostname: "Remote Workstation",
        owner_username: "alice", sources: [{type:"contact",name:"alice"}]
      }]
    },
    "/login-options": { ops: ["company-oidc"], disable_pwd: options.disablePwd ?? true, need_captcha:false }
  };
  const apiCalls = [];
  const localStorage = storage({access_token:"stale-persistent-token",...(options.localToken?{"rustdesk.console.token":options.localToken}:{})});
  const sessionStorage = storage({
    ...(options.token ? {"rustdesk.console.token":options.token} : {}),
    ...(options.webrtcPreference ? {"rustdesk.webclient.webrtc":options.webrtcPreference} : {})
  });
  const assigned = [];
  const longTimers = [];
  const windowEvents={};
  const window = {
    addEventListener(type,listener){windowEvents[type]=listener;},
    setTimeout(callback,delay){
      if(delay>=5000){
        const task={callback,cancelled:false};
        longTimers.push(task);
        return task;
      }
      return setTimeout(callback,0);
    },
    clearTimeout(timer){
      if(timer&&typeof timer.callback==="function")timer.cancelled=true;
      else clearTimeout(timer);
    },
    scrollTo(){},
    navigator:{clipboard:options.clipboard||null,keyboard:options.keyboard||null},
    location:{search:options.search||"",assign(url){assigned.push(url);}}
  };
  const document = {
    fullscreenElement:null,
    body:{classList:{toggle(){}}},
    addEventListener(type,listener){docEvents[type]=listener;},
    async exitFullscreen(){this.fullscreenElement=null;docEvents.fullscreenchange?.();},
    getElementById(id) {return elements.get(id) || null;},
    querySelector(selector) {
      if(selector===".stage")return stage;
      return null;
    },
    createElement(type){return createElement(type);},
    createTextNode(content){return {textContent:String(content)};}
  };
  stage.requestFullscreen=async()=>{document.fullscreenElement=stage;docEvents.fullscreenchange?.();};
  const fetch = async (url,requestOptions) => {
    const u = new URL(String(url), "https://example.test");
    const endpoint = u.pathname.replace(/^\/api\/admin/, "");
    apiCalls.push(endpoint);
    const intercepted=await options.beforeRequest?.(endpoint,requestOptions,u);if(intercepted)return intercepted;
    if(endpoint==="/shared_devices/list"&&!requestOptions?.headers?.["api-token"]){
      return {ok:false,status:403,async json(){return {message:"Unauthenticated"};}};
    }
    if(endpoint==="/config/server"&&options.failServerConfig){
      return {ok:false,status:500,async json(){return {message:"暂时无法读取服务器设置"};}};
    }
    if(!Object.prototype.hasOwnProperty.call(apiResults,endpoint)){
      return {ok:false,status:404,async json(){return {message:"Unexpected path "+endpoint};}};
    }
    return {ok:true,status:200,async json(){return {code:0,data:apiResults[endpoint]};}};
  };
  vm.runInNewContext(source,{
    window, document, fetch, sessionStorage, localStorage, URL, URLSearchParams, TextEncoder,
    FormData:class {constructor(form){this.form=form;}entries(){return Object.entries(this.form.values||{});}},
    MutationObserver: class {observe(){}disconnect(){}},
    console
  }, {filename:path.join(__dirname,"app.js")});
  const settle=async()=>{await new Promise(resolve=>setImmediate(resolve));await new Promise(resolve=>setImmediate(resolve));};
  const flushLongTimers=()=>{
    for(const timer of longTimers.splice(0)){
      if(!timer.cancelled)timer.callback();
    }
  };
  return {hooks:window.testHooks,elements,sessionStorage,localStorage,apiCalls,assigned,document,stage,docEvents,
    frameEvents,bridgeCommands,window,windowEvents,settle,flushLongTimers};
}

test("WebClient v2 loads its own server settings and shared device list",async()=>{
  const app=fixture({token:"session-token"});
  await app.settle();
  assert.equal(app.elements.get("v2-host").value,"desk.example.com:21116");
  assert.equal(app.elements.get("v2-key").value,"test-server-public-key");
  assert.ok(app.apiCalls.includes("/config/server"));
  assert.ok(app.apiCalls.includes("/shared_devices/list"));
  assert.match(app.elements.get("shared-info").textContent,/1/);
  assert.equal(app.elements.get("shared-items").children.length,1);
  assert.ok(app.apiCalls.includes("/geoip/lookup"));
  const shared=app.elements.get("shared-items").children[0];
  const dot=shared.children[0].children[0].children[0];
  assert.equal(dot.className,"device-status-dot online");
  assert.equal(dot.attributes["aria-label"],"在线");
  app.elements.get("shared-items").children[0].children[1].listeners.click();
  assert.equal(app.elements.get("v2-id").value,"123456789");
  assert.equal(app.elements.get("v2-native-client").src,"/webclient/#/connect/123456789");
});

test("WebClient v2 launches the original RustDesk client with the selected device",async()=>{
  const app=fixture({token:"session-token"});
  await app.settle();
  app.elements.get("v2-id").value="123456789";
  app.elements.get("connect-form").listeners.submit({preventDefault(){}});
  assert.equal(app.elements.get("v2-native-client").src,"/webclient/#/connect/123456789");
  assert.equal(app.localStorage.getItem("custom-rendezvous-server"),"desk.example.com:21116");
  assert.equal(app.sessionStorage.getItem("rustdesk.console.token"),"session-token");
  assert.equal(app.localStorage.getItem("access_token"),null);
  app.elements.get("v2-disconnect").listeners.click();
  assert.equal(app.elements.get("v2-native-client").src,"about:blank");
});

test("WebClient v2 offers SSO when password login is disabled",async()=>{
  const app=fixture({disablePwd:true});
  await app.settle();
  const link=app.elements.get("sso-login-link");
  assert.equal(link.hidden,false);
  assert.equal(app.elements.get("shared-login-form").hidden,true);
  link.listeners.click();
  assert.equal(app.sessionStorage.getItem("rustdesk.console.return"),"/webclient2/");
});

test("WebClient v2 supports password login alongside SSO when allowed",async()=>{
  const app=fixture({disablePwd:false});
  await app.settle();
  assert.equal(app.elements.get("shared-login-form").hidden,false);
  assert.equal(app.elements.get("sso-login-link").hidden,false);
});

test("WebClient v2 enables WebRTC by default and keeps an explicit preference",async()=>{
  const app=fixture({token:"session-token"});
  await app.settle();
  const toggle=app.elements.get("v2-webrtc");
  assert.equal(toggle.checked,true);
  app.elements.get("v2-id").value="123456789";
  app.elements.get("connect-form").listeners.submit({preventDefault(){}});
  assert.equal(app.sessionStorage.getItem("rustdesk.webclient.webrtc"),"Y");
  toggle.checked=false;
  app.elements.get("connect-form").listeners.submit({preventDefault(){}});
  assert.equal(app.sessionStorage.getItem("rustdesk.webclient.webrtc"),"N");
  const optedOut=fixture({webrtcPreference:"N",token:"session-token"});
  await optedOut.settle();
  assert.equal(optedOut.elements.get("v2-webrtc").checked,false);
  const optedIn=fixture({webrtcPreference:"Y",token:"session-token"});
  await optedIn.settle();
  assert.equal(optedIn.elements.get("v2-webrtc").checked,true);
});

test("WebClient v2 collapses server settings for device links and expands for manual connection",async()=>{
  const linked=fixture({token:"session-token",search:"?id=shared-device&name=Office"});
  await linked.settle();
  assert.equal(linked.elements.get("v2-server-settings").open,false);
  assert.equal(linked.elements.get("v2-id").value,"shared-device");
  assert.equal(linked.elements.get("v2-webrtc").checked,true);
  const manual=fixture({token:"session-token"});
  await manual.settle();
  assert.equal(manual.elements.get("v2-server-settings").open,true);
  const index=fs.readFileSync(path.join(__dirname,"index.html"),"utf8");
  assert.match(index,/<details id="v2-server-settings" class="server-settings">/);
  assert.match(index,/<summary>服务器设置/);
  assert.match(index,/<\/details>/);
});


test("WebClient v2 displays offline devices in red without periodic requests",async()=>{
  const app=fixture({token:"session-token",online:false});
  await app.settle();
  const shared=app.elements.get("shared-items").children[0];
  const dot=shared.children[0].children[0].children[0];
  assert.equal(dot.className,"device-status-dot offline");
  assert.equal(dot.attributes["aria-label"],"离线");
  assert.equal(app.apiCalls.filter(path=>path==="/geoip/lookup").length,1);
});

test("Fullscreen uses a compact exit button beside the native toolbar",async()=>{
  const app=fixture({token:"session-token"});
  await app.settle();
  const page=app.elements.get("v2-page-fullscreen");
  const screen=app.elements.get("v2-screen-fullscreen");
  const exit=app.elements.get("v2-fullscreen-exit");
  assert.equal(exit.hidden,true);
  await page.listeners.click();
  assert.equal(page.attributes["aria-pressed"],"true");
  assert.equal(exit.hidden,false);
  app.docEvents.keydown({key:"Escape"});
  assert.equal(exit.hidden,true);
  await screen.listeners.click();
  assert.equal(app.document.fullscreenElement,app.stage);
  assert.equal(exit.hidden,false);
  await exit.listeners.click();
  assert.equal(app.document.fullscreenElement,null);
  assert.equal(exit.hidden,true);
  await page.listeners.click();
  app.elements.get("v2-native-client").listeners.load();
  app.frameEvents.keydown({key:"Escape"});
  assert.equal(exit.hidden,true);
});

test("Shared device names and owner names link to the corresponding control-console details",async()=>{
  const app=fixture({token:"session-token"});
  await app.settle();
  const device=app.elements.get("shared-items").children[0];
  const details=device.children[0].children[0];
  const owner=device.children[0].children[1].children[1];
  assert.match(details.href,/entity=device&value=123456789/);
  assert.match(owner.href,/entity=user&value=alice/);
  assert.equal(device.children[1].textContent,"选中连接");
});

test("WebClient v2 searches owned and shared devices by their details",async()=>{
  const app=fixture({token:"session-token"});
  await app.settle();
  app.elements.get("v2-device-query").value="workstation";
  await app.elements.get("v2-search-device").listeners.click();
  await app.settle();
  assert.ok(app.apiCalls.includes("/my/peer/list"));
  assert.ok(app.apiCalls.includes("/shared_devices/list"));
  const results=app.elements.get("v2-device-results");
  assert.equal(results.children.length,2);
  const ownerResult=results.children[0];
  assert.match(ownerResult.children[0].children[0].href,/entity=device&value=owned-01/);
  assert.match(ownerResult.children[0].children[0].children[0].className,/device-status-dot online/);
  ownerResult.children[1].listeners.click();
  assert.equal(app.elements.get("v2-id").value,"owned-01");
});

test("Linked devices start the existing RustDesk client using the original toolbar",async()=>{
  const app=fixture({token:"session-token",search:"?id=owned-01&name=Office%20desktop"});
  await app.settle();
  assert.equal(app.elements.get("v2-id").value,"owned-01");
  assert.equal(app.elements.get("v2-native-client").title,"Office desktop · 桌面 · RustDesk");
  assert.equal(app.elements.get("v2-native-client").src,"/webclient/#/connect/owned-01");
  app.elements.get("v2-native-client").listeners.load();
  assert.match(app.elements.get("engine-state").textContent,/RustDesk 操作界面/);
});
test("Selecting a shared device keeps its name as the iframe accessibility title",async()=>{
  const app=fixture({token:"session-token"});
  await app.settle();
  const item=app.elements.get("shared-items").children[0];
  item.children[1].listeners.click();
  assert.equal(app.elements.get("v2-native-client").title,"Remote Workstation · 桌面 · RustDesk");
  assert.equal(app.elements.get("v2-id").value,"123456789");
  app.elements.get("v2-id").value="manual-02";
  app.elements.get("v2-id").listeners.input();
  assert.equal(app.elements.get("v2-native-client").title,"Remote Workstation · 桌面 · RustDesk");
  app.elements.get("connect-form").listeners.submit({preventDefault(){}});
  assert.equal(app.elements.get("v2-native-client").title,"Remote Workstation · 桌面 · RustDesk");
  assert.equal(app.elements.get("v2-session-panels").children[0].title,"manual-02 · 桌面 · RustDesk");
});
test("The original Flutter client renders the operation bar without an additional toolbar",()=>{
  const html=fs.readFileSync(path.join(__dirname,"index.html"),"utf8");
  const css=fs.readFileSync(path.join(__dirname,"style.css"),"utf8");
  const original=fs.readFileSync(path.join(__dirname,"../web/index.html"),"utf8");
  assert.match(html,/<iframe id="v2-native-client"/);
  assert.match(html,/id="v2-session-tabs"/);
  assert.match(html,/id="v2-session-panels"/);
  assert.match(html,/id="v2-fullscreen-exit"/);
  assert.doesNotMatch(html,/class="stage-toolbar"|id="v2-active-device-id"|id="app"/);
  assert.match(original,/flutter_bootstrap\.js/);
  assert.match(css,/\.native-client\{/);
  assert.match(css,/\.stage:fullscreen/);
});

test("Switching remote-session tabs preserves existing iframe connections",async()=>{
  const app=fixture({token:"session-token"});
  await app.settle();
  const id=app.elements.get("v2-id");
  const connect=app.elements.get("connect-form").listeners.submit;
  const first=app.elements.get("v2-native-client");
  id.value="first-device";
  connect({preventDefault(){}});
  const firstAddress=first.src;
  assert.equal(app.elements.get("v2-session-tabs").children.length,1);
  id.value="second-device";
  id.listeners.input();
  connect({preventDefault(){}});
  const tabs=app.elements.get("v2-session-tabs");
  const panels=app.elements.get("v2-session-panels");
  assert.equal(tabs.children.length,2);
  assert.equal(panels.children.length,1);
  const second=panels.children[0];
  assert.equal(first.src,firstAddress);
  assert.equal(second.src,"/webclient/#/connect/second-device");
  assert.equal(tabs.children[1].children[0].attributes["aria-selected"],"true");
  tabs.children[0].children[0].listeners.click();
  assert.equal(first.src,firstAddress);
  assert.equal(second.src,"/webclient/#/connect/second-device");
  assert.equal(tabs.children[0].children[0].attributes["aria-selected"],"true");
  assert.equal(app.elements.get("v2-id").value,"first-device");
  app.elements.get("v2-disconnect").listeners.click();
  assert.equal(first.src,"about:blank");
  assert.equal(second.removed,undefined);
  assert.equal(tabs.children.length,1);
  assert.equal(tabs.children[0].children[0].attributes["aria-selected"],"true");
});

test("Function tabs keep the remote desktop mounted while opening new RustDesk modes",async()=>{
  const app=fixture({token:"session-token"});
  await app.settle();
  app.elements.get("v2-id").value="desk-01";
  app.elements.get("connect-form").listeners.submit({preventDefault(){}});
  const desktop=app.elements.get("v2-native-client");
  const address=desktop.src;
  assert.equal(app.elements.get("v2-mode-desktop").attributes["aria-selected"],"true");
  app.elements.get("v2-mode-file").listeners.click();
  assert.equal(app.elements.get("v2-mode-file").attributes["aria-selected"],"true");
  assert.equal(app.elements.get("v2-session-panels").children[0].src,"/webclient/#/file-transfer/desk-01");
  assert.equal(desktop.src,address);
  app.elements.get("v2-mode-desktop").listeners.click();
  assert.equal(desktop.src,address);
  assert.equal(app.elements.get("v2-session-panels").children.length,1);
  assert.equal(app.elements.get("v2-mode-desktop").attributes["aria-selected"],"true");
  app.elements.get("v2-mode-camera").listeners.click();
  assert.equal(app.elements.get("v2-session-panels").children[1].src,"/webclient/#/view-camera/desk-01");
  app.elements.get("v2-mode-terminal").listeners.click();
  assert.equal(app.elements.get("v2-session-panels").children[2].src,"/webclient/#/terminal/desk-01");
  app.elements.get("v2-mode-adminTerminal").listeners.click();
  assert.equal(app.elements.get("v2-session-panels").children[3].src,"/webclient/#/terminal-admin/desk-01");
  assert.equal(desktop.src,address);
});

test("Remembered password deletion is scoped to one server and device without closing its session",async()=>{
  const app=fixture({token:"session-token"});
  await app.settle();
  const firstId="desk-01",otherId="desk-02",host="desk.example.com:21116";
  const savedKey="rustdesk.webclient.credentials.v1:"+JSON.stringify([host,firstId]);
  const otherKey="rustdesk.webclient.credentials.v1:"+JSON.stringify([host,otherId]);
  app.localStorage.setItem(savedKey,"[1,2,3]");
  app.localStorage.setItem(otherKey,"[4,5,6]");
  app.localStorage.setItem("peers",JSON.stringify({[firstId]:{remember:true,password:"legacy"}}));
  app.elements.get("v2-id").value=firstId;
  app.elements.get("connect-form").listeners.submit({preventDefault(){}});
  const frame=app.elements.get("v2-native-client"),existing=frame.src;
  app.elements.get("v2-clear-password").listeners.click();
  assert.equal(app.localStorage.getItem(savedKey),null);
  assert.equal(app.localStorage.getItem(otherKey),"[4,5,6]");
  assert.equal(JSON.parse(app.localStorage.getItem("peers"))[firstId].remember,false);
  assert.equal(JSON.parse(app.localStorage.getItem("peers"))[firstId].password,undefined);
  assert.deepEqual(app.bridgeCommands.map(command=>command[0]),["forget_password"]);
  assert.equal(frame.src,existing);
  assert.equal(app.elements.get("v2-session-tabs").children.length,1);
  assert.match(app.elements.get("v2-message").textContent,/已清除/);
});

test("closing the final remote tab restores a new-session tab and permits reconnecting",async()=>{
  const app=fixture({token:"session-token"});
  await app.settle();
  const tabs=app.elements.get("v2-session-tabs");
  assert.equal(tabs.children.length,1);
  assert.match(tabs.children[0].textContent,/新建连接/);
  app.elements.get("v2-id").value="desk-19";
  app.elements.get("connect-form").listeners.submit({preventDefault(){}});
  assert.equal(tabs.children.length,1);
  tabs.children[0].children[1].listeners.click();
  assert.equal(tabs.children.length,1);
  assert.match(tabs.children[0].textContent,/新建连接/);
  assert.equal(app.elements.get("v2-empty-session").hidden,false);
  tabs.children[0].listeners.click();
  assert.equal(app.elements.get("v2-native-client").src,"/webclient/#/connect/desk-19");
  assert.equal(tabs.children[0].attributes["aria-selected"],undefined);
  assert.equal(tabs.children[0].children[0].attributes["aria-selected"],"true");
});

test("outside-browser files are forwarded to the active file-transfer session",async()=>{
  const app=fixture({token:"session-token"});
  await app.settle();
  app.elements.get("v2-id").value="desk-99";
  app.elements.get("connect-form").listeners.submit({preventDefault(){}});
  const files=[{name:"notes.txt",size:30}];
  const event={dataTransfer:{types:["Files"],files},preventDefault(){this.prevented=true;}};
  const stage=app.stage;
  stage.listeners.dragover(event);
  assert.equal(event.prevented,true);
  assert.equal(stage.children[0].hidden,false);
  stage.listeners.drop(event);
  assert.match(app.elements.get("v2-message").textContent,/文件传输标签/);
  app.elements.get("v2-mode-file").listeners.click();
  const upload=app.elements.get("v2-session-panels").children[0];
  let got=[];
  upload.contentWindow={__rustdeskReceiveFiles(items,folder){got=[items,folder]}};
  stage.listeners.drop(event);
  assert.equal(got[0].length,1);
  assert.equal(got[0][0].name,"notes.txt");
  assert.equal(got[1],false);
});

test("remote toolbar closes the corresponding WebClient tab without leaving the Flutter home screen",async()=>{
  const app=fixture({token:"session-token"});
  await app.settle();
  app.elements.get("v2-id").value="remote-device";
  app.elements.get("connect-form").listeners.submit({preventDefault(){}});
  const frame=app.elements.get("v2-native-client");
  app.window.__rustdeskOnSessionClosed(frame.contentWindow,"remote-device");
  await new Promise(resolve=>setTimeout(resolve,12));
  assert.equal(frame.src,"about:blank");
  assert.equal(app.elements.get("v2-session-tabs").children.length,1);
  assert.match(app.elements.get("v2-session-tabs").children[0].textContent,/新建连接/);
});

test("RustDesk native fullscreen button switches the parent stage fullscreen",async()=>{
  const keyboard={locks:0,unlocks:0,async lock(){this.locks++;},unlock(){this.unlocks++;}};
  const app=fixture({token:"session-token",keyboard});
  await app.settle();
  app.elements.get("v2-id").value="remote-device";
  app.elements.get("connect-form").listeners.submit({preventDefault(){}});
  const child=app.elements.get("v2-native-client").contentWindow;
  assert.equal(app.window.__rustdeskIsFullscreen(),false);
  await app.window.__rustdeskSetFullscreen(true,child);
  assert.equal(app.document.fullscreenElement,app.stage);
  assert.equal(app.window.__rustdeskIsFullscreen(),true);
  assert.equal(app.stage.classList.contains("webclient-native-fullscreen"),true);
  assert.equal(keyboard.locks,1);
  assert.equal(app.elements.get("v2-fullscreen-exit").hidden,true);
  app.docEvents.keydown({key:"Escape"});
  await app.settle();
  assert.equal(app.document.fullscreenElement,null);
  assert.ok(keyboard.unlocks>=1);
  await app.window.__rustdeskSetFullscreen(true,child);
  app.elements.get("v2-native-client").listeners.load();
  app.frameEvents.keydown({key:"Escape"});
  await app.settle();
  assert.equal(app.document.fullscreenElement,null);
  await app.window.__rustdeskSetFullscreen(true,child);
  await app.window.__rustdeskSetFullscreen(false,child);
  assert.equal(app.document.fullscreenElement,null);
  assert.equal(app.window.__rustdeskIsFullscreen(),false);
  assert.equal(app.stage.classList.contains("webclient-native-fullscreen"),false);
});

test("clipboard controls request browser permissions, transfer text and download remote files",async()=>{
  const clipboard={async readText(){return "selected text"},async writeText(text){this.last=text;}};
  const app=fixture({token:"session-token",clipboard});
  await app.settle();
  app.elements.get("v2-id").value="remote-device";
  app.elements.get("connect-form").listeners.submit({preventDefault(){}});
  const calls=[];
  const child=app.elements.get("v2-native-client").contentWindow;
  child.__rustdeskClipboardAccess={
    enable(text){calls.push(["enable",text]);},
    disable(){calls.push(["disable"]);},
    sendLocal(text){calls.push(["sendLocal",text]);},
    offerFiles(files){calls.push(["files",files]);},
    async downloadRemoteFiles(){return {name:"remote.zip",count:2};}
  };
  app.window.__rustdeskClipboardReady(child);
  assert.ok(calls.some(call=>call[0]==="enable"));
  assert.equal(app.elements.get("v2-clipboard-toggle").attributes["aria-pressed"],"true");
  await app.elements.get("v2-clipboard-toggle").listeners.click();
  assert.equal(app.elements.get("v2-clipboard-toggle").attributes["aria-pressed"],"false");
  await app.elements.get("v2-clipboard-toggle").listeners.click();
  assert.equal(app.elements.get("v2-clipboard-toggle").attributes["aria-pressed"],"true");
  assert.ok(calls.some(call=>call[0]==="enable"&&call[1]==="selected text"));
  await app.window.__rustdeskReceiveRemoteClipboard("remote text",child);
  assert.equal(clipboard.last,"remote text");
  await app.elements.get("v2-download-clipboard").listeners.click();
  assert.match(app.elements.get("v2-message").textContent,/remote.zip/);
  await app.elements.get("v2-clipboard-toggle").listeners.click();
  assert.equal(app.elements.get("v2-clipboard-toggle").attributes["aria-pressed"],"false");
  assert.ok(calls.some(call=>call[0]==="disable"));
});

test("remote action buttons remain available on small screens and remote desktop appears first",()=>{
  const fs=require("node:fs"),path=require("node:path");
  const html=fs.readFileSync(path.join(__dirname,"index.html"),"utf8");
  const css=fs.readFileSync(path.join(__dirname,"style.css"),"utf8");
  assert.match(html,/class="top-remote-actions"/);
  for(const id of ["v2-download-clipboard","v2-page-fullscreen","v2-screen-fullscreen"]){
    assert.equal(html.split('id="'+id+'"').length,2);
  }
  assert.match(css,/max-width:760px/);
  assert.match(css,/\.stage\{order:-1/);
  assert.match(css,/\.brand\{display:none/);
});


test("clipboard download progress is visible, collapsible, cancellable, and does not interrupt remote tabs",async()=>{
  const clipboard={async readText(){return "";},async writeText(){}};
  const app=fixture({token:"session-token",clipboard});
  await app.settle();
  app.elements.get("v2-id").value="workstation";
  app.elements.get("connect-form").listeners.submit({preventDefault(){}});
  const session=app.elements.get("v2-native-client").contentWindow;
  let rejectDownload;
  const calls=[];
  session.__rustdeskClipboardAccess={
    enable(){calls.push("enabled");},
    suspendText(){calls.push("suspendText");},
    disable(){calls.push("disabled");},
    cancelRemoteFiles(){
      calls.push("cancel");
      rejectDownload(new Error("Cancelled"));
      return true;
    },
    async downloadRemoteFiles(){
      calls.push("download");
      return new Promise((resolve,reject)=>{rejectDownload=reject;});
    }
  };
  app.window.__rustdeskClipboardReady(session);
  const pending=app.elements.get("v2-download-clipboard").listeners.click();
  const panel=app.elements.get("v2-clipboard-progress-panel");
  assert.equal(panel.hidden,false);
  app.window.__rustdeskClipboardFileStatus("start",{count:2,total:1024},session);
  app.window.__rustdeskClipboardFileStatus("progress",{
    name:"quarter.txt",overallReceived:256,overallTotal:1024,index:1,count:2
  },session);
  assert.equal(app.elements.get("v2-clipboard-progress-bar").value,25);
  assert.match(app.elements.get("v2-clipboard-progress-stats").textContent,/256 B \/ 1.0 KB/);
  app.elements.get("v2-clipboard-progress-minimize").listeners.click();
  assert.equal(panel.dataset.collapsed,"true");
  app.elements.get("v2-mode-file").listeners.click();
  assert.equal(app.elements.get("v2-native-client").src,"/webclient/#/connect/workstation");
  assert.equal(app.elements.get("v2-session-panels").children[0].src,"/webclient/#/file-transfer/workstation");
  assert.ok(calls.includes("suspendText"));
  app.window.__rustdeskClipboardFileStatus("progress",{
    name:"quarter.txt",overallReceived:768,overallTotal:1024,index:2,count:2
  },session);
  assert.equal(app.elements.get("v2-clipboard-progress-bar").value,75);
  app.elements.get("v2-clipboard-progress-cancel").listeners.click();
  await pending;
  assert.ok(calls.includes("cancel"));
  assert.match(app.elements.get("v2-clipboard-progress-title").textContent,/取消/);
  assert.equal(app.elements.get("v2-download-clipboard").disabled,false);
});

test("clipboard progress reports completed file download without a blocking modal",async()=>{
  const app=fixture({token:"session-token",clipboard:{async readText(){return "";}}});
  await app.settle();
  app.elements.get("v2-id").value="desk-02";
  app.elements.get("connect-form").listeners.submit({preventDefault(){}});
  const frame=app.elements.get("v2-native-client").contentWindow;
  frame.__rustdeskClipboardAccess={
    enable(){},disable(){},
    async downloadRemoteFiles(){
      app.window.__rustdeskClipboardFileStatus("start",{count:1,total:10},frame);
      app.window.__rustdeskClipboardFileStatus("progress",{name:"notes.txt",
        overallReceived:10,overallTotal:10,index:1,count:1},frame);
      return {name:"notes.txt",count:1};
    }
  };
  await app.elements.get("v2-download-clipboard").listeners.click();
  assert.equal(app.elements.get("v2-clipboard-progress-panel").hidden,false);
  assert.equal(app.elements.get("v2-clipboard-progress-bar").value,100);
  assert.equal(app.elements.get("v2-clipboard-progress-cancel").hidden,true);
  assert.equal(app.elements.get("v2-download-clipboard").disabled,false);
  assert.match(app.elements.get("v2-clipboard-progress-title").textContent,/完成/);
});


test("clipboard files can be selected and pasted through the parent file picker",async()=>{
  const app=fixture({token:"session-token"});
  await app.settle();
  app.elements.get("v2-id").value="file-target";
  app.elements.get("connect-form").listeners.submit({preventDefault(){}});
  const child=app.elements.get("v2-native-client").contentWindow;
  const offered=[];
  child.__rustdeskClipboardAccess={
    enable(){},disable(){},
    offerFiles(files,paste){offered.push({files,paste});return true;}
  };
  app.window.__rustdeskClipboardReady(child);
  const button=app.elements.get("v2-clipboard-select-files");
  button.listeners.click();
  const input=app.elements.get("v2-clipboard-input");
  assert.equal(input.clicked,true);
  input.files=[{name:"notes.txt",size:8,slice(){}}];
  input.listeners.change();
  assert.equal(offered.length,1);
  assert.equal(offered[0].paste,true);
  assert.equal(offered[0].files[0].name,"notes.txt");
  assert.match(app.elements.get("v2-clipboard-status").textContent,/1 个文件/);
});

test("clipboard notifications can be dismissed during a download without cancelling it",async()=>{
  const app=fixture({token:"session-token"});
  await app.settle();
  app.elements.get("v2-id").value="downloading-device";
  app.elements.get("connect-form").listeners.submit({preventDefault(){}});
  const child=app.elements.get("v2-native-client").contentWindow;
  let resolveDownload;
  child.__rustdeskClipboardAccess={
    enable(){},disable(){},
    async downloadRemoteFiles(){return new Promise(resolve=>{resolveDownload=resolve;});}
  };
  const pending=app.elements.get("v2-download-clipboard").listeners.click();
  await app.settle();
  const panel=app.elements.get("v2-clipboard-progress-panel");
  assert.equal(panel.hidden,false);
  app.elements.get("v2-clipboard-progress-close").listeners.click();
  assert.equal(panel.hidden,true);
  assert.equal(app.elements.get("v2-download-clipboard").disabled,true);
  app.window.__rustdeskClipboardFileStatus("progress",{name:"upload.txt",
    overallReceived:3,overallTotal:10,index:1,count:1},child);
  assert.equal(panel.hidden,true);
  resolveDownload({name:"archive.zip",count:1});
  await pending;
  assert.equal(panel.hidden,true);
  assert.equal(app.elements.get("v2-download-clipboard").disabled,false);
});

test("completed clipboard notifications disappear automatically",async()=>{
  const app=fixture({token:"session-token"});
  await app.settle();
  app.elements.get("v2-id").value="complete-device";
  app.elements.get("connect-form").listeners.submit({preventDefault(){}});
  const child=app.elements.get("v2-native-client").contentWindow;
  child.__rustdeskClipboardAccess={
    enable(){},disable(){},
    async downloadRemoteFiles(){return {name:"notes.txt",count:1};}
  };
  await app.elements.get("v2-download-clipboard").listeners.click();
  const panel=app.elements.get("v2-clipboard-progress-panel");
  assert.equal(panel.hidden,false);
  app.flushLongTimers();
  assert.equal(panel.hidden,true);
});

test("native fullscreen CSS hides the session controls and preserves ordinary fullscreen tabs",()=>{
  const css=fs.readFileSync(path.join(__dirname,"style.css"),"utf8");
  const html=fs.readFileSync(path.join(__dirname,"index.html"),"utf8");
  assert.match(css,/webclient-native-fullscreen:fullscreen \.workspace-switcher/);
  assert.match(css,/webclient-native-fullscreen:fullscreen \.session-panels/);
  assert.match(html,/id="v2-clipboard-progress-close"/);
});

test("dropping files onto the desktop offers them to the remote clipboard",async()=>{
  const app=fixture({token:"session-token"});
  await app.settle();
  app.elements.get("v2-id").value="desktop-drop";
  app.elements.get("connect-form").listeners.submit({preventDefault(){}});
  const received=[];
  app.elements.get("v2-native-client").contentWindow.__rustdeskClipboardAccess={
    enable(){},offerFiles(files,paste){received.push({files,paste});return true;}
  };
  const transfer={types:["Files"],files:[{name:"local.txt",size:10,slice(){}}]};
  const event={dataTransfer:transfer,preventDefault(){}};
  app.stage.listeners.dragover(event);
  assert.match(app.stage.children[0].textContent,/剪贴板粘贴/);
  app.stage.listeners.drop(event);
  assert.equal(received.length,1);
  assert.equal(received[0].paste,true);
  assert.equal(received[0].files[0].name,"local.txt");
  assert.match(app.elements.get("v2-message").textContent,/远程剪贴板/);
});

test("top-level clipboard read sends host text only to the active session",async()=>{
  const clipboard={async readText(){return "host text";}};
  const app=fixture({token:"session-token",clipboard});
  await app.settle();
  app.elements.get("v2-id").value="clipboard-desk";
  app.elements.get("connect-form").listeners.submit({preventDefault(){}});
  const child=app.elements.get("v2-native-client").contentWindow;
  const reads=await app.window.__rustdeskReadHostClipboard(child);
  assert.equal(reads.available,true);
  assert.equal(reads.text,"host text");
  const invalid=await app.window.__rustdeskReadHostClipboard({});
  assert.equal(invalid.available,false);
  const messages=[];
  child.__rustdeskClipboardAccess={enable(){},disable(){},pasteText(text){messages.push(text);return true;}};
  await app.elements.get("v2-clipboard-paste-text").listeners.click();
  assert.deepEqual(messages,["host text"]);
  assert.match(app.elements.get("v2-clipboard-status").textContent,/已将本机文本发送/);
});

test("manual paste works when browser denies clipboard-read permission",async()=>{
  const clipboard={async readText(){throw Error("NotAllowedError");}};
  const app=fixture({token:"session-token",clipboard});
  await app.settle();
  app.elements.get("v2-id").value="clipboard-desk";
  app.elements.get("connect-form").listeners.submit({preventDefault(){}});
  const child=app.elements.get("v2-native-client").contentWindow;
  const messages=[];
  child.__rustdeskClipboardAccess={enable(){},disable(){},pasteText(text){messages.push(text);return true;}};
  await app.elements.get("v2-clipboard-paste-text").listeners.click();
  const input=app.elements.get("v2-clipboard-text-input");
  assert.equal(input.hidden,false);
  input.value="fallback paste";
  app.elements.get("v2-clipboard-text-send").listeners.click();
  assert.deepEqual(messages,["fallback paste"]);
  assert.equal(input.hidden,true);
});

test("fullscreen buttons stay in session settings and clipboard transfer actions stay in header",()=>{
  const html=fs.readFileSync(path.join(__dirname,"index.html"),"utf8");
  const top=html.split('<div class="top-remote-actions"')[1].split("</div>")[0];
  const aside=html.split('<div class="clipboard-actions">')[1].split("</div>")[0];
  for(const id of ["v2-clipboard-select-files","v2-clipboard-paste-text"]){
    assert.match(top,new RegExp('id="'+id+'"'));
    assert.doesNotMatch(aside,new RegExp('id="'+id+'"'));
  }
  for(const id of ["v2-page-fullscreen","v2-screen-fullscreen"]){
    assert.match(aside,new RegExp('id="'+id+'"'));
    assert.doesNotMatch(top,new RegExp('id="'+id+'"'));
  }
});

test("performance reports display active remote render cost only",async()=>{
  const app=fixture({token:"session-token"});
  await app.settle();
  app.elements.get("v2-id").value="render-device";
  app.elements.get("connect-form").listeners.submit({preventDefault(){}});
  const source=app.elements.get("v2-native-client").contentWindow;
  const status=app.elements.get("v2-performance-status");
  app.window.__rustdeskRemotePerformance({
    transport:"WebSocket",fps:18.5,decode_ms:12.5,render_ms:23.1,buffered_bytes:2048
  },source);
  assert.match(status.textContent,/18\.5 帧\/秒/);
  assert.match(status.textContent,/23\.1 毫秒/);
  assert.equal(status.dataset.slow,"true");
  const text=status.textContent;
  app.window.__rustdeskRemotePerformance({fps:1},{}); 
  assert.equal(status.textContent,text);
});

test("linked WebClient settings remain collapsed when the account has no saved server configuration",async()=>{
  const linked=fixture({token:"session-token",failServerConfig:true,
    search:"?id=464956471&name=meili"});
  await linked.settle();
  const settings=linked.elements.get("v2-server-settings");
  assert.equal(settings.open,false);
  assert.equal(linked.elements.get("v2-id").value,"464956471");
  const direct=fixture();
  await direct.settle();
  assert.equal(direct.elements.get("v2-server-settings").open,true);
  const html=fs.readFileSync(path.join(__dirname,"index.html"),"utf8");
  assert.match(html,/<details id="v2-server-settings" class="server-settings">/);
  assert.doesNotMatch(html,/<details id="v2-server-settings"[^>]*\sopen>/);
});


const responseData=data=>({ok:true,status:200,async json(){return {code:0,data};}});
for(const method of ["tfa_check","email_check"]){
  test("WebClient completes "+method+" authentication",async()=>{
    const payloads=[];const app=fixture({disablePwd:false,beforeRequest(endpoint,options){
      if(endpoint!=="/login")return;
      const body=JSON.parse(options.body);payloads.push(body);
      return responseData(payloads.length===1?{type:method,secret:"challenge",user:{name:"alice"}}:{token:"authenticated-token"});
    }});await app.settle();const form=app.elements.get("shared-login-form");
    form.values={username:"alice",password:"password"};await form.listeners.submit({preventDefault(){},currentTarget:form});
    assert.equal(app.elements.get("v2-mfa-fields").hidden,false);assert.equal(app.elements.get("v2-password-fields").hidden,true);
    form.values={code:"123456"};await form.listeners.submit({preventDefault(){},currentTarget:form});
    assert.equal(payloads[1].type,method==="email_check"?"email_code":"tfa_code");assert.equal(payloads[1].secret,"challenge");assert.equal(payloads[1].tfaCode,"123456");
    assert.equal(app.localStorage.getItem("rustdesk.console.token"),"authenticated-token");assert.equal(app.elements.get("shared-login").hidden,true);
  });
}

test("concurrent shared-device refreshes display only the newest response",async()=>{
  let race=false;const resolvers=[];const app=fixture({token:"token",beforeRequest:endpoint=>race&&endpoint==="/shared_devices/list"?new Promise(resolve=>resolvers.push(resolve)):undefined});await app.settle();race=true;
  const first=app.hooks.loadDevices(),second=app.hooks.loadDevices();await app.settle();
  resolvers[1](responseData({total:1,list:[{id:"new"}]}));await app.settle();
  resolvers[0](responseData({total:1,list:[{id:"old"}]}));await Promise.all([first,second]);
  const list=app.elements.get("shared-items");assert.equal(list.children.length,1);assert.equal(list.children[0].children[0].children[0].children[1].textContent,"new");
});

test("a temporary shared-device service error retains the login session",async()=>{
  let fail=false;const app=fixture({token:"token",beforeRequest:endpoint=>fail&&endpoint==="/shared_devices/list"?{ok:false,status:503,async json(){return {error:"Unavailable"};}}:undefined});await app.settle();
  fail=true;await app.hooks.loadDevices();assert.equal(app.sessionStorage.getItem("rustdesk.console.token"),"token");assert.equal(app.hooks.state.token,"token");
  fail=false;await app.hooks.loadDevices();assert.match(app.elements.get("shared-info").textContent,/共 1 台/);
});

test("connection tabs restore their own server public key and WebRTC preference",async()=>{
  const app=fixture({token:"token"});await app.settle();const el=id=>app.elements.get(id),form=el("connect-form"),submit=()=>form.listeners.submit({preventDefault(){}});
  el("v2-id").value="first";el("v2-host").value="server-a";el("v2-key").value="key-A";el("v2-webrtc").checked=false;submit();
  el("v2-id").value="second";el("v2-host").value="server-b";el("v2-key").value="key-B";el("v2-webrtc").checked=true;submit();
  const firstTab=el("v2-session-tabs").children[0].children[0];firstTab.listeners.click();
  assert.equal(el("v2-host").value,"server-a");assert.equal(el("v2-key").value,"key-A");assert.equal(el("v2-webrtc").checked,false);
  assert.equal(el("v2-native-client").dataset.rustdeskKey,"key-A");assert.equal(el("v2-session-panels").children[0].dataset.rustdeskKey,"key-B");
  el("v2-mode-file").listeners.click();assert.equal(app.localStorage.getItem("key"),"key-A");
});

test("shared device paging reaches records after the first hundred devices",async()=>{
  const app=fixture({token:"token",beforeRequest(endpoint,_options,url){
    if(endpoint!=="/shared_devices/list")return;
    const page=Number(url.searchParams.get("page"));return responseData({total:101,list:[{id:page===1?"first":"last"}]});
  }});await app.settle();assert.equal(app.elements.get("v2-shared-pager").hidden,false);
  app.elements.get("v2-shared-next").listeners.click();await app.settle();
  assert.equal(app.elements.get("v2-shared-page").textContent,"2 / 2");assert.equal(app.elements.get("v2-shared-next").disabled,true);
  assert.equal(app.elements.get("shared-items").children[0].children[0].children[0].children[1].textContent,"last");
});


test("changing WebClient accounts closes old authenticated sessions and clears selected device data",async()=>{
  const app=fixture({token:"old-account"});await app.settle();
  const el=id=>app.elements.get(id);el("v2-id").value="private-device";
  el("connect-form").listeners.submit({preventDefault(){}});
  assert.match(el("v2-native-client").src,/private-device/);
  app.localStorage.setItem("rustdesk.console.token","new-account");
  app.windowEvents.storage({key:"rustdesk.console.token",newValue:"new-account"});await app.settle();
  assert.equal(el("v2-native-client").src,"about:blank");
  assert.equal(el("v2-id").value,"");assert.equal(app.sessionStorage.getItem("rustdesk.console.token"),"new-account");
  assert.equal(app.localStorage.getItem("remote-id"),null);
  assert.match(el("v2-message").textContent,/原账户的远程连接已断开/);
});

test("a stale linked device lookup cannot disclose details after an account change",async()=>{
  let resolveDetails;
  const app=fixture({token:"old-account",search:"?id=private-device",beforeRequest(endpoint){
    if(endpoint==="/my/directory/device")return new Promise(resolve=>{resolveDetails=resolve;});
  }});
  await app.settle();
  app.localStorage.setItem("rustdesk.console.token","new-account");
  app.windowEvents.storage({key:"rustdesk.console.token",newValue:"new-account"});await app.settle();
  resolveDetails(responseData({id:"private-device",alias:"Private account device"}));await app.settle();
  assert.notEqual(app.hooks.state.activeName,"Private account device");
  assert.equal(app.elements.get("v2-id").value,"");
});


test("shared device pagination clears stale rows and allows retry after a failed page",async()=>{
  let resolvePage,fail=true;
  const app=fixture({token:"token",beforeRequest(endpoint,_options,url){
    if(endpoint!=="/shared_devices/list")return;
    const page=Number(url.searchParams.get("page"));
    if(page===2&&fail)return new Promise(resolve=>{resolvePage=resolve;});
    return responseData({total:101,list:[{id:page===1?"first":"last"}]});
  }});
  await app.settle();
  const el=id=>app.elements.get(id);
  assert.equal(el("shared-items").children.length,1);
  el("v2-shared-next").listeners.click();
  await app.settle();
  assert.equal(el("shared-items").children.length,0);
  assert.equal(el("v2-shared-page").textContent,"2 / 2");
  assert.equal(el("v2-shared-prev").disabled,true);
  assert.equal(el("v2-shared-next").disabled,true);
  resolvePage({ok:false,status:503,async json(){return {error:"Unavailable"};}});
  await app.settle();
  assert.equal(el("shared-items").children.length,0);
  assert.match(el("shared-info").textContent,/读取共享设备失败/);
  assert.equal(el("v2-shared-prev").disabled,false);
  fail=false;
  await app.hooks.loadDevices();
  assert.equal(el("shared-items").children.length,1);
  assert.equal(el("shared-items").children[0].children[0].children[0].children[1].textContent,"last");
});


test("WebClient search discards results after the query changes and respects input composition",async()=>{
  let finish;
  const app=fixture({token:"session-token",beforeRequest(endpoint){
    if(endpoint==="/my/peer/list")return new Promise(resolve=>{finish=resolve;});
  }});
  await app.settle();
  const query=app.elements.get("v2-device-query"),results=app.elements.get("v2-device-results");
  query.value="workstation";
  const before=app.apiCalls.length;
  query.listeners.keydown({key:"Enter",isComposing:true,preventDefault(){throw Error("IME Enter was intercepted");}});
  assert.equal(app.apiCalls.length,before);
  const pending=app.elements.get("v2-search-device").listeners.click();
  await app.settle();
  assert.equal(typeof finish,"function");
  query.value="different";
  query.listeners.input();
  finish(responseData({list:[{id:"old-device"}],total:1}));
  await pending;
  await app.settle();
  assert.equal(results.children.length,0);
});


test("clearing the target device clears the login link return parameters",async()=>{
  const app=fixture();await app.settle();
  const id=app.elements.get("v2-id"),link=app.elements.get("v2-console-login");
  id.value="previous-device";app.hooks.state.activeName="Previous device";
  link.listeners.click();
  assert.match(link.href,/id=previous-device/);
  id.value="";link.listeners.click();
  assert.equal(link.href,"/_admin/#/login?return=webclient2");
  assert.equal(app.sessionStorage.getItem("rustdesk.console.return"),"/webclient2/");
});


test("WebClient coalesces concurrent login-options requests and refreshes options on demand",async()=>{
  const app=fixture();await app.settle();
  const count=()=>app.apiCalls.filter(path=>path==="/login-options").length;
  assert.equal(count(),1);
  await app.elements.get("v2-captcha-refresh").listeners.click();
  assert.equal(count(),2);
});

test("WebClient search retains matches from both device directories",async()=>{
  const app=fixture({token:"session-token",beforeRequest(endpoint,_options,url){
    if(!url.searchParams.has("keyword")&&!url.searchParams.has("search"))return;
    if(endpoint==="/my/peer/list"||endpoint==="/shared_devices/list"){
      const prefix=endpoint==="/my/peer/list"?"owned":"shared";
      return responseData({total:30,list:Array.from({length:30},(_,i)=>({id:prefix+"-"+i}))});
    }
  }});
  await app.settle();
  app.elements.get("v2-device-query").value="device";
  await app.elements.get("v2-search-device").listeners.click();
  assert.equal(app.elements.get("v2-device-results").children.length,60);
});

test("WebClient expands missing server settings when the connection form is submitted",async()=>{
  const app=fixture({token:"session-token",failServerConfig:true,search:"?id=464956471"});
  await app.settle();
  const settings=app.elements.get("v2-server-settings");
  assert.equal(settings.open,false);
  app.elements.get("connect-form").listeners.submit({preventDefault(){}});
  assert.equal(settings.open,true);
  assert.match(app.elements.get("v2-message").textContent,/请填写服务器和设备 ID/);
  const html=fs.readFileSync(path.join(__dirname,"index.html"),"utf8");
  assert.match(html,/<form id="connect-form" novalidate>/);
});

test("shared devices and search results render before optional status requests complete",async()=>{
  let deferred,delay=false;
  const app=fixture({token:"session-token",beforeRequest(endpoint){
    if(endpoint==="/geoip/lookup"&&delay)return new Promise(resolve=>{deferred=resolve;});
  }});
  await app.settle();
  delay=true;
  const loading=app.hooks.loadDevices();
  await app.settle();
  assert.equal(typeof deferred,"function");
  const card=app.elements.get("shared-items").children[0];
  assert.ok(card);
  const dot=card.children[0].children[0].children[0];
  assert.equal(dot.className,"device-status-dot unknown");
  deferred(responseData({device_status:{"123456789":true}}));
  await loading;
  assert.equal(app.elements.get("shared-items").children[0],card);
  assert.equal(dot.className,"device-status-dot online");

  deferred=null;
  app.elements.get("v2-device-query").value="office";
  const searching=app.elements.get("v2-search-device").listeners.click();
  await app.settle();
  assert.equal(typeof deferred,"function");
  const results=app.elements.get("v2-device-results");
  assert.equal(results.children.length,2);
  const first=results.children[0];
  const indicator=first.children[0].children[0].children[0];
  assert.equal(indicator.className,"device-status-dot unknown");
  deferred(responseData({device_status:{"owned-01":true}}));
  await searching;
  assert.equal(results.children[0],first);
  assert.equal(indicator.className,"device-status-dot online");
});

test("WebClient retains search results when either device directory fails",async()=>{
  for(const failing of ["/my/peer/list","/shared_devices/list"]){
    const app=fixture({token:"session-token",beforeRequest(endpoint,_options,url){
      if(!url.searchParams.has("keyword")&&!url.searchParams.has("search"))return;
      if(endpoint===failing)return {ok:false,status:503,async json(){return {message:"Service unavailable"};}};
      if(endpoint==="/my/peer/list"||endpoint==="/shared_devices/list")return responseData({list:[{id:"available-device",alias:"Available"}],total:1});
    }});
    await app.settle();
    app.elements.get("v2-device-query").value="device";
    await app.elements.get("v2-search-device").listeners.click();
    const target=app.elements.get("v2-device-results");
    assert.equal(target.children.length,2);
    assert.match(target.children[0].textContent,/暂时无法搜索/);
    assert.equal(target.children[1].className,"webclient-search-result");
    assert.match(target.children[1].children[0].children[0].href,/available-device/);
  }
});

test("closing the final remote session leaves page and native fullscreen",async()=>{
  for(const native of [false,true]){
    const app=fixture({token:"session-token"});
    await app.settle();
    app.elements.get("v2-id").value="fullscreen-desk";
    app.elements.get("connect-form").listeners.submit({preventDefault(){}});
    const frame=app.elements.get("v2-native-client");
    if(native)await app.window.__rustdeskSetFullscreen(true,frame.contentWindow);
    else await app.elements.get("v2-page-fullscreen").listeners.click();
    assert.equal(app.window.__rustdeskIsFullscreen(),true);
    app.elements.get("v2-disconnect").listeners.click();
    await app.settle();
    assert.equal(app.window.__rustdeskIsFullscreen(),false);
    assert.equal(app.elements.get("v2-empty-session").hidden,false);
    assert.equal(app.elements.get("v2-fullscreen-exit").hidden,true);
  }
});

test("clipboard reads and file selection remain associated with the initiating session",async()=>{
  let finishRead;
  const app=fixture({token:"session-token",clipboard:{readText(){return new Promise(resolve=>{finishRead=resolve;});}}});
  await app.settle();
  const id=app.elements.get("v2-id");
  const connect=()=>app.elements.get("connect-form").listeners.submit({preventDefault(){}});
  id.value="desk-first";connect();
  const first=app.elements.get("v2-native-client").contentWindow;
  const sent=[],offered=[];
  const bridge=name=>({enable(){},disable(){},pasteText(value){sent.push([name,value]);return true;},
    offerFiles(files){offered.push([name,files]);return true;}});
  first.__rustdeskClipboardAccess=bridge("first");
  const pending=app.elements.get("v2-clipboard-paste-text").listeners.click();
  app.elements.get("v2-clipboard-select-files").listeners.click();
  id.value="desk-second";id.listeners.input();connect();
  const second=app.elements.get("v2-session-panels").children[0];
  second.contentWindow={__rustdeskClipboardAccess:bridge("second")};
  finishRead("local text");await pending;
  const input=app.elements.get("v2-clipboard-input");
  input.files=[{name:"notes.txt",size:8}];input.listeners.change();
  assert.deepEqual(sent,[]);
  assert.deepEqual(offered,[]);
  assert.equal(app.elements.get("v2-clipboard-text-input").hidden,true);
});

test("clipboard permission responses after disabling sharing do not change the current controls",async()=>{
  let finishRead;
  const app=fixture({token:"session-token",clipboard:{readText(){return new Promise(resolve=>{finishRead=resolve;});}}});
  await app.settle();
  app.elements.get("v2-id").value="clipboard-desk";
  app.elements.get("connect-form").listeners.submit({preventDefault(){}});
  const button=app.elements.get("v2-clipboard-toggle");
  await button.listeners.click();
  const pending=button.listeners.click();
  await button.listeners.click();
  finishRead("old text");await pending;
  assert.equal(button.attributes["aria-pressed"],"false");
  assert.match(app.elements.get("v2-clipboard-status").textContent,/已关闭/);
});

test("pasting into an ordinary form field does not update the remote clipboard",async()=>{
  const app=fixture({token:"session-token"});
  await app.settle();
  app.elements.get("v2-id").value="clipboard-desk";
  app.elements.get("connect-form").listeners.submit({preventDefault(){}});
  const sent=[];
  app.elements.get("v2-native-client").contentWindow.__rustdeskClipboardAccess={sendLocal(text){sent.push(text);}};
  app.docEvents.paste({target:{closest:()=>({})},clipboardData:{files:[],getData:()=>"form value"}});
  assert.deepEqual(sent,[]);
  app.docEvents.paste({target:{closest:()=>null},clipboardData:{files:[],getData:()=>"remote value"}});
  assert.deepEqual(sent,["remote value"]);
});

test("late download progress cannot overwrite the cancelled state",async()=>{
  const app=fixture({token:"session-token"});
  await app.settle();
  app.elements.get("v2-id").value="clipboard-desk";
  app.elements.get("connect-form").listeners.submit({preventDefault(){}});
  const child=app.elements.get("v2-native-client").contentWindow;
  let finish;
  child.__rustdeskClipboardAccess={downloadRemoteFiles(){return new Promise(resolve=>{finish=resolve;});},cancelRemoteFiles(){}};
  const pending=app.elements.get("v2-download-clipboard").listeners.click();
  app.elements.get("v2-clipboard-progress-cancel").listeners.click();
  app.window.__rustdeskClipboardFileStatus("downloaded",{name:"late.zip",count:1},child);
  finish({name:"late.zip",count:1});await pending;
  assert.match(app.elements.get("v2-clipboard-progress-title").textContent,/取消/);
});

test("editing a new target preserves the existing session title and clears old performance details",async()=>{
  const app=fixture({token:"session-token"});
  await app.settle();
  const id=app.elements.get("v2-id"),connect=()=>app.elements.get("connect-form").listeners.submit({preventDefault(){}});
  id.value="first-desk";connect();
  const first=app.elements.get("v2-native-client"),originalTitle=first.title;
  app.window.__rustdeskRemotePerformance({fps:10,decode_ms:45,render_ms:5},first.contentWindow);
  const status=app.elements.get("v2-performance-status");
  assert.equal(status.dataset.slow,"true");
  id.value="second-desk";id.listeners.input();
  assert.equal(first.title,originalTitle);
  connect();
  assert.equal(first.title,originalTitle);
  assert.equal(status.dataset.slow,undefined);
  assert.equal(status.title,"");
});

test("late remote clipboard write failure does not restore another session's copy control",async()=>{
  let failWrite;
  const app=fixture({token:"session-token",clipboard:{writeText(){return new Promise((_resolve,reject)=>{failWrite=reject;});}}});
  await app.settle();
  const id=app.elements.get("v2-id"),connect=()=>app.elements.get("connect-form").listeners.submit({preventDefault(){}});
  id.value="first-desk";connect();
  const first=app.elements.get("v2-native-client").contentWindow;
  const pending=app.window.__rustdeskReceiveRemoteClipboard("first text",first);
  id.value="second-desk";id.listeners.input();connect();
  failWrite(Error("Permission denied"));await pending;
  assert.equal(app.elements.get("v2-clipboard-copy").hidden,true);
  assert.doesNotMatch(app.elements.get("v2-clipboard-status").textContent,/收到远程文本/);
});
