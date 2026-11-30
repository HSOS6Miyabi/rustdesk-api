"use strict";
const test = require('node:test');
const assert = require('node:assert/strict');
const {createHash} = require('node:crypto');
const {createServer} = require('node:http');
const {readFile} = require('node:fs/promises');
const path = require('node:path');
const {chromium} = require('playwright');
const assets = path.resolve(__dirname,'../web');
const types={'.html':'text/html','.js':'application/javascript','.wasm':'application/wasm','.json':'application/json','.svg':'image/svg+xml','.png':'image/png','.css':'text/css','.ttf':'font/ttf'};
function varint(n){const bytes=[];do{bytes.push((n&127)|(n>=128?128:0));n=Math.floor(n/128);}while(n);return Buffer.from(bytes);}
function field(id,value){if(typeof value==='number')return Buffer.concat([varint(id*8),varint(value)]);const bytes=Buffer.from(value);return Buffer.concat([varint(id*8+2),varint(bytes.length),bytes]);}
const join=(...parts)=>Buffer.concat(parts);
const sha=bytes=>createHash('sha256').update(bytes).digest();
const info=join(field(1,'test-user'),field(2,'test-desktop'),field(3,'Windows'),field(4,join(field(3,160),field(4,120))),field(7,'1.5.3'));
const image=Buffer.from('gkmDQgAJ8Ad2ADgkHBhKAAAwYAAAE7//+HMQAAj////3FNv////+rHWQ/IrDAA==','base64');
const video=field(6,field(6,field(1,join(field(1,image),field(2,1)))));

test('Flutter desktop keeps authentication separate from metadata and displays a decoded VP9 frame',{timeout:100000},async()=>{
  const server=createServer(async(req,res)=>{
    const pathname=new URL(req.url,'http://localhost').pathname;
    if(pathname==='/webclient-config/index.js'){res.writeHead(200,{'content-type':'text/javascript'});return res.end('');}
    if(!pathname.startsWith('/webclient/')){res.writeHead(404);return res.end();}
    const file=path.resolve(assets,'.'+pathname.slice(10)+(pathname.endsWith('/')?'index.html':''));
    if(!file.startsWith(assets+path.sep)){res.writeHead(403);return res.end();}
    try{const bytes=await readFile(file);res.writeHead(200,{'content-type':types[path.extname(file)]||'application/octet-stream'});res.end(bytes);}catch{res.writeHead(404);res.end();}
  });
  await new Promise(r=>server.listen(0,'127.0.0.1',r));
  let browser,page;const errors=[];
  try{
    browser=await chromium.launch({args:['--enable-unsafe-swiftshader']});
    const ctx=await browser.newContext({viewport:{width:800,height:600},serviceWorkers:'block'});
    await ctx.route(/https:\/\/[^/]+\/.*canvaskit.*\.(?:js|wasm)(?:\?|$)/,async route=>{
      const p=new URL(route.request().url()).pathname;
      const name=p.includes('/chromium/')?'chromium/'+path.basename(p):path.basename(p);
      await route.fulfill({body:await readFile(path.join(assets,'canvaskit',name)),contentType:types[path.extname(name)],headers:{'access-control-allow-origin':'*'}});
    });
    await ctx.addInitScript(()=>{localStorage.setItem('custom-rendezvous-server','127.0.0.1:21116');localStorage.setItem('remote-id','123456');});
    let relay;const outgoing=[];
    await ctx.routeWebSocket('**/*',ws=>ws.onMessage(msg=>{
      if(new URL(ws.url()).port==='21118')ws.send(field(19,join(field(2,'fixture-relay'),field(7,'1.5.3'))));
      else{relay=ws;outgoing.push(Buffer.from(msg));}
    }));
    page=await ctx.newPage();page.on('pageerror',e=>{const value=String(e.stack||e).replace(/:[0-9]+\/webclient\//g,'/webclient/');if(errors.length<14&&!errors.includes(value))errors.push(value);});page.on('console',m=>{if(['error','warning'].includes(m.type())) console.log(m.type(),m.text().slice(0,450));});
    await page.goto(`http://127.0.0.1:${server.address().port}/webclient/#/connect/123456`);
    await page.waitForFunction(()=>window.curConn?._ws && typeof window.onGlobalEvent==='function',null,{timeout:30000});
    const until=async(fn,label)=>{const deadline=Date.now()+8000;while(!fn()){if(Date.now()>deadline)throw Error(label);await page.waitForTimeout(40);}};
    await until(()=>relay&&outgoing.length>=2,'relay handshake did not finish');
    await page.evaluate(()=>{window.sessionTestEvents=[];const original=window.onGlobalEvent;window.onGlobalEvent=function(raw){window.sessionTestEvents.push(JSON.parse(raw));return original.call(this,raw);};});
    relay.send(field(9,join(field(1,'salt'),field(2,'challenge'))));
    await page.waitForFunction(()=>window.sessionTestEvents.some(e=>e.type==='input-password'));
    relay.send(field(19,field(6,join(field(1,42),field(2,1)))));
    relay.send(field(25,info));relay.send(video);
    const delay=field(5,field(1,54821));relay.send(delay);
    await until(()=>outgoing.some(m=>m.equals(delay)),'peer messages stopped during authentication');
    assert.equal(await page.evaluate(()=>!!window.curConn._peerInfo||window.sessionTestEvents.some(e=>e.name==='peer_info'||e.name==='sync_peer_info')),false);
    if(process.env.SESSION_SCREENSHOT)await page.screenshot({path:path.join(path.dirname(process.env.SESSION_SCREENSHOT),'password.png')});
    const login=async password=>{
      if(password==='wrong'){
        await page.keyboard.type(password);
        await page.keyboard.press('Enter');
      }else await page.evaluate(p=>window.setByName('session_login',JSON.stringify({password:p,remember:false})),password);
      const digest=sha(join(sha(password+'salt'),Buffer.from('challenge')));
      await until(()=>outgoing.some(m=>m.includes(digest)),'password challenge response was not sent');
    };
    await page.waitForFunction(()=>document.activeElement?.shadowRoot?.activeElement?.type==='password'||document.querySelector('flutter-view')!==null);
    await login('wrong');relay.send(field(8,field(1,'Wrong Password')));
    await page.waitForFunction(()=>window.sessionTestEvents.some(e=>e.type==='re-input-password'));
    await login('correct');relay.send(field(8,field(2,info)));
    await page.waitForFunction(()=>window.sessionTestEvents.some(e=>e.name==='peer_info'));
    const pi=await page.evaluate(()=>window.sessionTestEvents.find(e=>e.name==='peer_info'));
    assert.deepEqual(JSON.parse(pi.features),{});
    relay.send(field(25,info));await page.waitForFunction(()=>window.sessionTestEvents.some(e=>e.name==='sync_peer_info'));
    let red=0;
    for(let i=0;i<15&&red<800;i++){
      relay.send(video);await page.waitForTimeout(250);
      const png=await page.screenshot();
      red=await page.evaluate(async data=>{const img=await createImageBitmap(await(await fetch('data:image/png;base64,'+data)).blob());const c=document.createElement('canvas');c.width=img.width;c.height=img.height;const g=c.getContext('2d');g.drawImage(img,0,0);const pixels=g.getImageData(0,0,c.width,c.height).data;let n=0;for(let j=0;j<pixels.length;j+=4)if(pixels[j]>200&&pixels[j+1]<40&&pixels[j+2]<40)n++;img.close();return n;},png.toString('base64'));
    }
    assert.ok(red>=800,'remote red frame was not visible: '+red+' pixels');
    if(process.env.SESSION_SCREENSHOT)await page.screenshot({path:process.env.SESSION_SCREENSHOT});
    assert.deepEqual(errors,[]);
  }catch(err){if(page){console.error('Browser errors:',errors,'session:',await page.evaluate(()=>({route:location.hash,conn:!!window.curConn,events:window.sessionTestEvents?.map(e=>e.type||e.name),codecs:Object.keys(window.curConn?._nativeConfigs||{}),software:!!window.curConn?._videoDecoder,info:!!window.curConn?._peerInfo,first:window.curConn?._firstFrame})).catch(()=>null));if(process.env.SESSION_SCREENSHOT)await page.screenshot({path:process.env.SESSION_SCREENSHOT}).catch(()=>{});}throw err;}
  finally{await browser?.close();server.closeAllConnections();await new Promise(r=>server.close(r));}
});
