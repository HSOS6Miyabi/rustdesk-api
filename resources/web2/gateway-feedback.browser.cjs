"use strict";
const assert = require("node:assert/strict");
const {readFileSync} = require("node:fs");
const {createServer} = require("node:http");
const path = require("node:path");
const {chromium} = require(process.env.RD_PLAYWRIGHT_PACKAGE || "playwright");
const assets = new Map([
 ["/webclient2/", ["index.html", "text/html"]],
 ["/webclient2/app.js", ["app.js", "text/javascript"]],
 ["/webclient2/style.css", ["style.css", "text/css"]],
]);
const json = (res, value) => res.writeHead(200, {"content-type":"application/json"}).end(JSON.stringify(value));
(async () => {
 let active, browser;
 const unexpected = [];
 const server = createServer((req, res) => {
  const url = new URL(req.url, "http://127.0.0.1");
  if (req.method !== "GET") { unexpected.push(req.method); return res.writeHead(405).end(); }
  const asset = assets.get(url.pathname);
  if (asset) return res.writeHead(200, {"content-type":asset[1]+"; charset=utf-8"}).end(readFileSync(path.join(__dirname, asset[0])));
  if (url.pathname === "/webclient-config/index.js") return res.writeHead(200, {"content-type":"text/javascript"}).end("");
  if (url.pathname === "/_admin/favicon.svg" || url.pathname === "/favicon.ico") return res.writeHead(204).end();
  if (url.pathname === "/api/admin/login-options") {
   assert.equal(req.headers["accept-language"], "zh-CN");
   active.reads++;
   const respond = () => {
    if (active.ready) return json(res, {code:0, data:{ops:[], disable_pwd:true, need_captcha:false}});
    if (active.status === 502) return res.writeHead(502, {"content-type":"text/html"}).end("<h1>Synthetic gateway</h1>");
    return res.writeHead(active.status, {"content-type":"application/json"}).end(JSON.stringify({message:"fixture proxy detail"}));
   };
   if (active.reads<2) return respond();
   active.release=respond; return;
  }
  unexpected.push(url.pathname);
  return res.writeHead(404).end();
 });
 await new Promise(resolve => server.listen(0, "127.0.0.1", resolve));
 const origin = "http://127.0.0.1:" + server.address().port;
 try {
  browser = await chromium.launch({headless:true, ...(process.env.RD_CHROMIUM ? {executablePath:process.env.RD_CHROMIUM} : {})});
  const red=process.env.RD_GATEWAY_RED === "1";
  for (const [width,status] of (red ? [[320,502]] : [[320,502],[390,503],[1440,504]])) {
   active = {status, reads:0, ready:false};
   const page = await browser.newPage({viewport:{width,height:830}, isMobile:width<500, hasTouch:width<500, serviceWorkers:"block"});
   const external = [], errors = [];
   page.on("pageerror", error => errors.push(error.message));
   await page.route("**/*", r => new URL(r.request().url()).origin === origin ? r.continue() : (external.push("blocked"), r.abort()));
   try {
    await page.goto(origin + "/webclient2/");
    if (red) {
     await page.getByText("无法获取登录方式：HTTP 502", {exact:true}).waitFor();
     assert.equal(await page.getByRole("button", {name:"重试读取登录方式"}).count(), 0);
     assert.equal(active.reads, 1);
     console.log("RED 320: only HTTP 502 text; no read-only recovery action");
     continue;
    }
    const feedback=page.locator("#v2-login-options-status");
    await page.waitForFunction(([selector,status]) => {
     const node=document.querySelector(selector);
     return node?.textContent === ("无法读取登录方式：服务暂不可用（HTTP "+status+"）。");
    }, ["#v2-login-options-status",status]);
    assert.equal(await feedback.getAttribute("role"),"status");
    const retry = page.getByRole("button", {name:"重试读取登录方式",exact:true});
    const bounds = await retry.boundingBox();
    assert(bounds && bounds.height>=44 && bounds.x>=0 && bounds.x+bounds.width<=width);
    assert.equal(active.reads, 1, "initial reads must share a single normal request");
    assert.equal(await page.getByText("fixture proxy detail",{exact:true}).count(),0);
    assert.equal(await page.locator("#v2-native-client").getAttribute("src"), "about:blank");
    assert(await page.evaluate(() => document.documentElement.scrollWidth<=innerWidth+1));
    if(process.env.RD_GATEWAY_ARTIFACT_DIR){
     const dir=process.env.RD_GATEWAY_ARTIFACT_DIR;
     require("node:fs").mkdirSync(dir,{recursive:true});
     await retry.scrollIntoViewIfNeeded();
     await page.screenshot({path:path.join(dir,"gateway-"+status+"-"+width+".png")});
    }
    const beginManualRetry = async () => {
     const expected=active.reads+1;
     const started=page.waitForRequest(req => new URL(req.url()).pathname==="/api/admin/login-options");
     await retry.focus();
     await page.keyboard.press("Enter");
     await started;
     await page.waitForFunction(() => document.querySelector("#v2-retry-login-options").getAttribute("aria-disabled")==="true");
     assert.equal(await feedback.textContent(),"正在重新读取登录方式…");
     await page.keyboard.press("Enter");
     await page.locator("#v2-retry-login-options").dispatchEvent("click");
     assert.equal(active.reads,expected,"pending manual retry must ignore duplicate activation");
     assert.equal(typeof active.release,"function");
    };
    await beginManualRetry();
    if(status===503){
     active.release();
     await page.waitForFunction(() => document.querySelector("#v2-retry-login-options").getAttribute("aria-disabled")===null);
     assert.equal(await feedback.textContent(),"无法读取登录方式：服务暂不可用（HTTP 503）。");
     assert.equal(await retry.isVisible(),true);
     assert.equal(active.reads,2,"continued gateway failure leaves recovery manual");
     active.release=null;
     await beginManualRetry();
    }
    const other=page.getByRole("link",{name:"共享设备管理",exact:true});
    if(width===1440)await other.focus();
    active.ready=true;
    active.release();
    const passkey = page.getByRole("link", {name:"在控制台使用通行密钥登录",exact:true});
    await page.getByText("密码登录已关闭，请在控制台使用通行密钥登录。",{exact:true}).waitFor();
    if(width===1440){
     assert(await other.evaluate(node=>document.activeElement===node),"recovery must not steal focus");
    }else{
     await page.waitForFunction(() => document.activeElement?.id==="v2-console-login");
    }
    assert.equal(await retry.isVisible(), false);
    assert.equal(active.reads, status===503?3:2, "each explicit keyboard retry triggers exactly one new request");
    assert.equal(await page.locator("#v2-native-client").getAttribute("src"), "about:blank");
    assert.equal(await passkey.getAttribute("href"),"/_admin/#/login?return=webclient2");
    assert.deepEqual(external, []);
    assert.deepEqual(errors, []);
    console.log("PASS login-options gateway", status, width, "explicit retry, 44px, keyboard focus, no login or remote session");
   } finally { await page.close(); }
  }
  assert.deepEqual(unexpected, []);
 } finally { await browser?.close(); server.closeAllConnections(); await new Promise(resolve=>server.close(resolve)); }
})().catch(error => { console.error(error); process.exitCode=1; });
