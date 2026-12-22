"use strict";
const assert=require("node:assert/strict");
const fs=require("node:fs");
const http=require("node:http");
const path=require("node:path");
const {chromium}=require(process.env.RD_PLAYWRIGHT_PACKAGE||"playwright");
const staticFiles={
 "/webclient2/":["index.html","text/html; charset=utf-8"],
 "/webclient2/style.css":["style.css","text/css"],
 "/webclient2/app.js":["app.js","text/javascript"],
};
function reply(res,data){
 res.setHeader("Content-Type","application/json");res.end(JSON.stringify({code:0,data}));
}
(async()=>{
 const requests=[];
 const server=http.createServer((req,res)=>{
  const url=new URL(req.url,"http://127.0.0.1");
  requests.push([req.method,url.pathname]);
  const asset=staticFiles[url.pathname];
  if(asset){res.setHeader("Content-Type",asset[1]);res.end(fs.readFileSync(path.join(__dirname,asset[0])));return;}
  if(url.pathname==="/webclient-config/index.js"){res.setHeader("Content-Type","text/javascript");res.end("");return;}
  if(url.pathname==="/_admin/favicon.svg"){res.writeHead(204).end();return;}
  if(url.pathname==="/api/admin/config/server"){reply(res,{id_server:"",key:""});return;}
  if(url.pathname==="/api/admin/login-options"){reply(res,{ops:[],disable_pwd:true,need_captcha:false});return;}
  if(url.pathname==="/api/admin/captcha"){reply(res,{});return;}
  res.writeHead(404).end();
 });
 await new Promise(resolve=>server.listen(0,"127.0.0.1",resolve));
 const origin="http://127.0.0.1:"+server.address().port;
 let browser;
 try{
  browser=await chromium.launch({headless:true,...(process.env.RD_CHROMIUM?{executablePath:process.env.RD_CHROMIUM}:{})});
  const widths=[1440,720,390,320].filter(width=>!process.env.RD_PANEL_WIDTH||width===Number(process.env.RD_PANEL_WIDTH));
  assert(widths.length,"No matching browser viewport");
  for(const width of widths){
   const p=await browser.newPage({viewport:{width,height:width===720?450:780},hasTouch:width<500,isMobile:width<500,serviceWorkers:"block"});
   const prevented=[],errors=[];const start=requests.length;
   p.on("pageerror",e=>errors.push(e.message));
   await p.route("**/*",r=>new URL(r.request().url()).origin===origin?r.continue():(prevented.push("non-loopback"),r.abort()));
   try{
    await p.goto(origin+"/webclient2/");
    const toggle=p.locator("#v2-connection-toggle");
    const panel=p.locator("#v2-connection-panel");
    const frame=p.locator("#v2-native-client");
    await p.locator("#v2-connection-heading").waitFor();
    assert.equal(await toggle.getAttribute("aria-expanded"),"true");
    assert.equal(await toggle.getAttribute("aria-controls"),"v2-connection-panel");
    await p.evaluate(()=>{
     const iframe=document.querySelector("#v2-native-client");
     iframe.classList.remove("session-inactive");
     iframe.srcdoc='<canvas id="synthetic-frame" width="1920" height="1080"></canvas>';
     window.fixtureFrame=iframe;
     document.querySelector("#v2-message").textContent="合成：连接状态保留";
     document.querySelector("#shared-info").textContent="合成：共享列表状态保留";
    });
    const canvas=frame.contentFrame().locator("#synthetic-frame");
    await canvas.waitFor({state:"attached"});
    const startBounds=await frame.boundingBox();assert(startBounds);
    if(width===1440){
     const style=await panel.evaluate(e=>({width:getComputedStyle(e).scrollbarWidth,color:getComputedStyle(e).scrollbarColor,scroll:e.scrollHeight>e.clientHeight}));
     assert.equal(style.width,"thin");assert(style.color.endsWith("rgba(0, 0, 0, 0)"));assert(style.scroll);
     await panel.hover({position:{x:50,y:115}});await p.mouse.wheel(0,400);
     await p.waitForFunction(()=>document.querySelector("#v2-connection-panel").scrollTop>0);
    }
    if(width<=760){
     await panel.evaluate(e=>window.scrollTo(0,e.getBoundingClientRect().top+scrollY+185));
     await p.waitForFunction(()=>document.querySelector("#v2-connection-panel").getBoundingClientRect().top<-120);
    }
    const closePanel=p.locator("#v2-close-connection-panel");
    assert(await closePanel.evaluate(e=>{const r=e.getBoundingClientRect(),a=e.closest("aside").getBoundingClientRect();
     const hit=document.elementFromPoint(r.x+r.width/2,r.y+r.height/2);
     return r.top>=Math.max(0,a.top)-1&&r.bottom<=Math.min(innerHeight,a.bottom)+1&&e.contains(hit);
    }),"the collapse action must remain visible and clickable while the connection fields scroll at "+width+"px");
    const countBefore=requests.length;
    await toggle.focus();await p.keyboard.press("Enter");
    assert.equal(await toggle.getAttribute("aria-expanded"),"false");
    assert(await toggle.evaluate(e=>document.activeElement===e));
    assert(!await panel.isVisible());
    assert.equal(await p.getByRole("heading",{name:"远程连接",exact:true}).count(),0);
    const collapsedBounds=await frame.boundingBox();assert(collapsedBounds);
    if(width>760)assert(collapsedBounds.width>startBounds.width+250);
    else assert(Math.abs(collapsedBounds.width-startBounds.width)<=1);
    assert.equal(await canvas.getAttribute("width"),"1920");
    assert.equal(await canvas.getAttribute("height"),"1080");
    if(width<500)await toggle.tap();else await toggle.press("Space");
    assert.equal(await toggle.getAttribute("aria-expanded"),"true");
    assert(await panel.isVisible());
    const heading=p.locator("#v2-connection-heading");
    assert(await heading.evaluate(e=>document.activeElement===e),"reopening should move focus into the panel at "+width+"px");
    assert(await heading.evaluate(e=>{const r=e.getBoundingClientRect(),a=e.closest("aside").getBoundingClientRect();return r.top>=Math.max(a.top,0)-1&&r.bottom<=Math.min(a.bottom,innerHeight)+1;}),"focused heading must not be clipped at "+width+"px");
    await p.keyboard.press("Tab");
    assert(await p.locator("#v2-close-connection-panel").evaluate(e=>document.activeElement===e),"Tab should reach the reopened panel action, not the unrelated mode tabs");
    assert.equal(await p.locator("#v2-message").textContent(),"合成：连接状态保留");
    assert.equal(await p.locator("#shared-info").textContent(),"合成：共享列表状态保留");
    assert(await frame.evaluate(e=>e===window.fixtureFrame));
    assert(Math.abs((await frame.boundingBox()).width-startBounds.width)<=1);
    await p.locator("#v2-close-connection-panel").click();
    assert(await toggle.evaluate(e=>document.activeElement===e));
    assert(await p.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1));
    assert.equal(requests.length,countBefore,"panel interactions must not request or recreate transport");
    assert(requests.slice(start).every(([method,url])=>method==="GET"&&(/^(?:\/webclient2\/|\/webclient-config\/|\/_admin\/favicon|\/api\/admin\/(?:config|login-options|captcha))/.test(url))));
    assert.deepEqual(errors,[]);assert.deepEqual(prevented,[]);
    console.log("PASS WebClient v2 panel",width,"thin scrollbar, responsive collapse/restore, stable synthetic state/frame/keyboard, no requests");
   }finally{await p.close();}
  }
 }finally{await browser?.close();server.closeAllConnections();await new Promise(resolve=>server.close(resolve));}
})().catch(e=>{console.error(e);process.exitCode=1});
