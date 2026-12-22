"use strict";
const assert=require("node:assert/strict");
const {readFileSync}=require("node:fs");
const {createServer}=require("node:http");
const path=require("node:path");
const {chromium}=require(process.env.RD_PLAYWRIGHT_PACKAGE||"playwright");
const assets={
 "/webclient2/":["index.html","text/html"],
 "/webclient2/app.js":["app.js","text/javascript"],
 "/webclient2/style.css":["style.css","text/css"],
};
function json(res,data,status=200){
 res.writeHead(status,{"content-type":"application/json"}).end(JSON.stringify(data));
}
(async()=>{
 const languageHeaders=[],unexpected=[];
 let failShared=false;
 const server=createServer((req,res)=>{
  const url=new URL(req.url,"http://127.0.0.1");
  if(req.method!=="GET"){unexpected.push(req.method);res.writeHead(405).end();return;}
  if(assets[url.pathname]){
   const [file,type]=assets[url.pathname];
   res.writeHead(200,{"content-type":type+"; charset=utf-8"}).end(readFileSync(path.join(__dirname,file)));return;
  }
  if(url.pathname==="/webclient-config/index.js"){res.writeHead(200,{"content-type":"text/javascript"}).end("");return;}
  if(url.pathname==="/_admin/favicon.svg"){res.writeHead(204).end();return;}
  if(url.pathname.startsWith("/api/admin/"))languageHeaders.push(req.headers["accept-language"]);
  switch(url.pathname){
   case "/api/admin/config/server":return json(res,{code:0,data:{id_server:"",key:""}});
   case "/api/admin/login-options":return json(res,{code:0,data:{ops:[],disable_pwd:true,need_captcha:false}});
   case "/api/admin/shared_devices/list":
    return failShared?json(res,{code:500},500):json(res,{code:0,data:{total:0,list:[]}});
   default:unexpected.push(url.pathname);res.writeHead(404).end();
  }
 });
 await new Promise(resolve=>server.listen(0,"127.0.0.1",resolve));
 const origin="http://127.0.0.1:"+server.address().port;
 let browser;
 try{
  browser=await chromium.launch({headless:true,...(process.env.RD_CHROMIUM?{executablePath:process.env.RD_CHROMIUM}:{})});
  for(const width of [1440,390,320]){
   for(const locale of ["zh-CN","en-US"]){
    const p=await browser.newPage({locale,viewport:{width,height:800},deviceScaleFactor:1,isMobile:width<500,hasTouch:width<500,serviceWorkers:"block"});
    const external=[],errors=[];
    p.on("pageerror",e=>errors.push(e.message));
    await p.route("**/*",r=>new URL(r.request().url()).origin===origin?r.continue():(external.push("blocked"),r.abort()));
    try{
     await p.goto(origin+"/webclient2/");
     await p.getByRole("heading",{name:"远程连接",exact:true}).waitFor();
     assert.equal(await p.locator("html").getAttribute("lang"),"zh-CN");
     assert.equal(await p.evaluate(()=>navigator.language),locale);
     assert.deepEqual(await p.locator(".section-caption").allTextContents(),["连接工作台","设备共享"]);
     assert.match(await p.locator(".brand").textContent(),/RustDesk WebClient v2/);
     await p.getByRole("link",{name:"在控制台使用通行密钥登录",exact:true}).waitFor();
     await p.getByText("密码登录已关闭，请在控制台使用通行密钥登录。",{exact:true}).waitFor();
     assert.equal(await p.getByRole("link",{name:"在控制台使用通行密钥登录",exact:true}).getAttribute("href"),"/_admin/#/login?return=webclient2");
     assert.equal(await p.locator("#v2-empty-session").textContent(),"选择设备并连接，远程会话将在这里显示。");
     await p.locator("#v2-connect").click();
     assert.equal(await p.locator("#v2-message").textContent(),"请填写服务器和设备 ID");
     await p.locator("#v2-search-device").click();
     assert.equal(await p.locator("#v2-device-results").textContent(),"请至少输入两个字符以搜索设备。");
     await p.locator("#v2-device-query").fill("测试");
     await p.locator("#v2-search-device").click();
     assert.equal(await p.locator("#v2-device-results").textContent(),"登录后可搜索名下设备及共享设备。");
     assert.equal(await p.locator("#v2-native-client").getAttribute("src"),"about:blank");
     assert(await p.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1));
     // Exercise only the rendering branch. This is an inert value in a
     // loopback-only fixture; there is no sign-in or actual authorization.
     await p.evaluate(()=>localStorage.setItem("rustdesk.console.token","fixture-ui-state"));
     await p.reload();
     await p.getByText("暂无共享设备",{exact:true}).waitFor();
     failShared=true;
     await p.locator("#v2-refresh").click();
     await p.getByText("读取共享设备失败：HTTP 500",{exact:true}).waitFor();
     failShared=false;
     await p.locator("#v2-refresh").click();
     await p.getByText("暂无共享设备",{exact:true}).waitFor();
     assert.deepEqual(external,[]);assert.deepEqual(errors,[]);
     process.stdout.write("PASS "+width+" "+locale+" localized labels, signed-out validation, empty/error/retry\n");
    }finally{failShared=false;await p.close();}
   }
  }
  assert(languageHeaders.length>0&&languageHeaders.every(x=>x==="zh-CN"));
  assert.deepEqual(unexpected,[]);
 }finally{await browser?.close();server.closeAllConnections();await new Promise(resolve=>server.close(resolve));}
})().catch(e=>{console.error(e);process.exitCode=1});
