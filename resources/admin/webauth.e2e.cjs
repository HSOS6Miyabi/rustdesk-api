"use strict";
const test=require("node:test");
const assert=require("node:assert/strict");
const http=require("node:http");
const fs=require("node:fs");
const path=require("node:path");
const {chromium}=require(process.env.PLAYWRIGHT_MODULE||"playwright");
const code="ClientWebAuth12345";
const screenshotDir=process.env.RUSTDESK_WEBAUTH_SCREENSHOTS||path.join(__dirname,"test-screenshots","webauth");
let server,browser,origin;

test.before(async()=>{
  fs.mkdirSync(screenshotDir,{recursive:true});
  server=http.createServer((req,res)=>{
    const target=new URL(req.url,"http://localhost").pathname;
    let filename;
    if(target.startsWith("/_admin/"))filename=path.join(__dirname,target.slice("/_admin/".length)||"index.html");
    else if(target.startsWith("/results/")&&process.env.RUSTDESK_OAUTH_RENDER_DIR)
      filename=path.join(process.env.RUSTDESK_OAUTH_RENDER_DIR,path.basename(target));
    if(!filename||!fs.existsSync(filename)){res.writeHead(404);res.end();return;}
    const type=filename.endsWith(".css")?"text/css":filename.endsWith(".js")?"application/javascript":filename.endsWith(".svg")?"image/svg+xml":"text/html";
    res.writeHead(200,{"Content-Type":type+"; charset=utf-8"});res.end(fs.readFileSync(filename));
  });
  await new Promise(resolve=>server.listen(0,"127.0.0.1",resolve));
  origin="http://127.0.0.1:"+server.address().port;
  browser=await chromium.launch({headless:true,...(process.env.CHROMIUM_EXECUTABLE?{executablePath:process.env.CHROMIUM_EXECUTABLE}:{})});
});
test.after(async()=>{await browser?.close();await new Promise(resolve=>server?.close(resolve));});

async function openConsent(t,options={}){
  const context=await browser.newContext({viewport:options.viewport||{width:1440,height:960},locale:"zh-CN",colorScheme:options.dark?"dark":"light"});
  t.after(()=>context.close());
  await context.addInitScript(({signedIn,dark})=>{
    if(signedIn)localStorage.setItem("rustdesk.console.token","browser-session");
    localStorage.setItem("rustdesk.console.theme",dark?"dark":"light");
  },{signedIn:options.signedIn!==false,dark:!!options.dark});
  const page=await context.newPage(),calls=[],errors=[];
  page.on("pageerror",error=>errors.push(error.message));
  const user={id:17,username:"miyabi",nickname:"星见雅",route_names:[],token:"browser-session"};
  await page.route("**/api/admin/**",async route=>{
    const req=route.request(),url=new URL(req.url()),endpoint=url.pathname.slice("/api/admin".length);
    const body=req.postDataJSON();calls.push({endpoint,body,query:url.search});
    let data={};
    if(endpoint==="/config/admin")data={title:"RustDesk API"};
    else if(endpoint==="/user/current")data=user;
    else if(endpoint==="/login-options")data={ops:["company"],provider_names:{company:"企业账户"}};
    else if(endpoint==="/login")data=options.mfa&&!body.type?{type:"tfa_check",secret:"test-challenge",user:{name:"miyabi"}}:user;
    else if(endpoint==="/passkey/login/begin")data={session_id:"test-passkey",options:{}};
    else if(endpoint==="/passkey/login/finish")data=user;
    else if(endpoint==="/oidc/auth-query")data=user;
    else if(endpoint==="/oauth/info"){
      if(options.expired){await route.fulfill({json:{code:101,message:"授权过期，请重新授权。"}});return;}
      data={action:"login",op:options.bind?"company":"webauth",can_bind:!!options.bind,
        id:"587 932 164",device_name:options.longName?"Workstation-"+"A".repeat(180):"办公室工作站",device_os:"Windows 11 · x64",
        device_type:"desktop",name:"miyabi@example.test",authorized:false};
    }else if(endpoint==="/oauth/confirm"||endpoint==="/oauth/bindConfirm"){
      if(options.confirmDelay)await new Promise(resolve=>setTimeout(resolve,options.confirmDelay));
      if(options.confirmError){await route.fulfill({json:{code:101,message:"授权过期，请重新授权。"}});return;}
      data={device_type:"desktop"};
    }else if(endpoint==="/oidc/auth")data={code:"BrowserOAuth12345",url:origin+"/_admin/index.html#/oidc/complete?code=BrowserOAuth12345&return=authorization&authorization="+encodeURIComponent("/oauth/"+code)};
    else if(endpoint.endsWith("/list"))data={list:[],total:0};
    await route.fulfill({json:{code:0,data}});
  });
  const hash=options.callback?"#/oidc/complete?code=BrowserOAuth12345&return=authorization&authorization="+encodeURIComponent("/oauth/"+code):"#/oauth/"+(options.bind?"bind/":"")+code;
  await page.goto(origin+"/_admin/"+hash);
  await page.locator(options.signedIn===false&&!options.callback?"#login-form":"#authorization-title").waitFor();
  if(options.signedIn!==false&&!options.expired)await page.locator('[data-action="authorization-confirm"]').waitFor();
  return {page,calls,errors,context};
}

async function screenshot(page,name){
  await page.evaluate(()=>document.fonts.ready);
  await page.screenshot({path:path.join(screenshotDir,name+".png"),fullPage:true});
  assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth>innerWidth),false,"page must not scroll horizontally");
}

test("client consent and completion fit desktop, tablet and phone layouts",async t=>{
  for(const [name,viewport,dark] of [["desktop",{width:1440,height:960},false],["tablet",{width:768,height:1024},false],["mobile",{width:390,height:844},false],["mobile-dark",{width:390,height:844},true]]){
    await t.test(name,async t=>{
      const {page,calls,errors}=await openConsent(t,{viewport,dark});
      const layout=await page.locator(".authorization-account > .user-identity").evaluate(node=>{
        const avatar=node.querySelector(":scope > .user-avatar").getBoundingClientRect();
        const name=node.querySelector(".user-identity-name").getBoundingClientRect();
        const username=node.querySelector(".user-identity-secondary").getBoundingClientRect();
        return {width:avatar.width,height:avatar.height,avatarRight:avatar.right,
          textLeft:name.x,usernameLeft:username.x,textCenter:(name.y+username.bottom)/2,avatarCenter:avatar.y+avatar.height/2};
      });
      assert.equal(layout.width,32);assert.equal(layout.height,32);
      assert.ok(layout.textLeft>=layout.avatarRight+5&&Math.abs(layout.textLeft-layout.usernameLeft)<=1);
      assert.ok(Math.abs(layout.textCenter-layout.avatarCenter)<=2,JSON.stringify(layout));
      await screenshot(page,name+"-consent");
      assert.equal(calls.some(x=>x.endpoint==="/oauth/confirm"),false);
      await page.getByRole("button",{name:"确认授权",exact:true}).focus();
      await page.keyboard.press("Enter");
      await page.getByRole("heading",{name:"客户端已获授权"}).waitFor();
      await screenshot(page,name+"-complete");
      assert.equal(calls.filter(x=>x.endpoint==="/oauth/confirm").length,1);
      assert.equal(calls.some(x=>x.endpoint==="/oidc/auth-query"),false);
      assert.deepEqual(errors,[]);
    });
  }
});

test("password and second-factor login both resume client consent",async t=>{
  for(const mfa of [false,true])await t.test(mfa?"second factor":"password",async t=>{
    const {page,calls,errors}=await openConsent(t,{signedIn:false,mfa});
    assert.match(await page.locator("#app").innerText(),/继续 RustDesk 客户端登录/);
    await screenshot(page,mfa?"login-second-factor-entry":"login-password-entry");
    await page.getByLabel("用户名或邮箱",{exact:true}).fill("miyabi");
    await page.getByLabel("密码",{exact:true}).fill("ExamplePassword123");
    await page.locator('#login-form button[type="submit"]').click();
    if(mfa){
      await page.locator("#mfa-login-code").fill("123456");
      await page.getByRole("button",{name:"完成登录",exact:true}).click();
    }
    await page.getByRole("button",{name:"确认授权",exact:true}).waitFor();
    assert.equal(new URL(page.url()).hash,"#/oauth/"+code);
    assert.equal(calls.some(x=>x.endpoint==="/oauth/confirm"),false);
    assert.deepEqual(errors,[]);
  });
});

test("Passkey login resumes the pending client request",async t=>{
  const {page,errors}=await openConsent(t,{signedIn:false});
  await page.evaluate(()=>{window.RustDeskPasskeys={supported:()=>true,get:async()=>({id:"example-credential"})};});
  await page.getByRole("button",{name:"使用通行密钥登录",exact:true}).click();
  await page.getByRole("button",{name:"确认授权",exact:true}).waitFor();
  assert.equal(new URL(page.url()).hash,"#/oauth/"+code);assert.deepEqual(errors,[]);
});

test("external identity login and a callback in a new tab preserve client consent",async t=>{
  const {page,calls,errors}=await openConsent(t,{signedIn:false});
  await page.getByRole("button",{name:/使用 企业账户 登录/}).click();
  await page.getByRole("button",{name:"确认授权",exact:true}).waitFor();
  assert.equal(calls.find(x=>x.endpoint==="/oidc/auth").body.return_to,"/_admin/#/oauth/"+code);
  assert.ok(calls.filter(x=>x.endpoint==="/oidc/auth-query").every(x=>x.query.includes("BrowserOAuth12345")));
  const fresh=await openConsent(t,{signedIn:false,callback:true});
  await fresh.page.getByRole("button",{name:"确认授权",exact:true}).waitFor();
  assert.deepEqual(errors.concat(fresh.errors),[]);
});

test("expiry, cancellation, provider association and long device names remain readable",async t=>{
  const expired=await openConsent(t,{expired:true,viewport:{width:360,height:780}});
  await expired.page.getByText("授权过期，请重新授权。",{exact:true}).waitFor();
  await screenshot(expired.page,"expired-mobile");
  const cancelled=await openConsent(t);
  await cancelled.page.getByRole("button",{name:"取消",exact:true}).click();
  await cancelled.page.getByRole("heading",{name:"已取消授权"}).waitFor();
  await screenshot(cancelled.page,"cancelled-desktop");
  const binding=await openConsent(t,{bind:true});await screenshot(binding.page,"provider-association");
  await binding.page.getByRole("button",{name:"关联并继续登录"}).click();
  await binding.page.getByRole("heading",{name:"客户端已获授权"}).waitFor();
  assert.ok(binding.calls.some(x=>x.endpoint==="/oauth/bindConfirm"));
  const long=await openConsent(t,{longName:true,viewport:{width:320,height:740}});
  const longValue=long.page.locator(".authorization-details dd").first();
  assert.equal(await longValue.evaluate(el=>el.scrollHeight>el.clientHeight&&el.clientHeight<=parseFloat(getComputedStyle(el).lineHeight)*3+1),true,"long device names must scroll inside a three-line field");
  assert.equal(await longValue.getAttribute("tabindex"),"0","long device names must be keyboard-accessible");
  assert.equal(await longValue.getAttribute("title"),await longValue.textContent(),"full device name must remain available");
  await screenshot(long.page,"long-device-name-mobile");
  for(const result of [expired,cancelled,binding,long])assert.deepEqual(result.errors,[]);
});

test("confirmation remains single submission and errors keep the authorization visible",async t=>{
  const {page,calls,errors}=await openConsent(t,{confirmDelay:250,confirmError:true});
  await page.locator('[data-action="authorization-confirm"]').evaluate(el=>{el.click();el.click();});
  await page.getByText("授权过期，请重新授权。",{exact:true}).waitFor();
  assert.equal(calls.filter(x=>x.endpoint==="/oauth/confirm").length,1);
  await screenshot(page,"confirmation-error");assert.deepEqual(errors,[]);
});

test("rendered OAuth results display success, error, translations and close fallback",{skip:!process.env.RUSTDESK_OAUTH_RENDER_DIR},async t=>{
  for(const [language,viewport,dark] of [["zh-CN",{width:1440,height:960},false],["zh-CN",{width:390,height:844},true],["en",{width:390,height:844},false]]){
    for(const status of ["success","failure","linked"]){
      const context=await browser.newContext({viewport,colorScheme:dark?"dark":"light",locale:language});
      t.after(()=>context.close());
      const page=await context.newPage(),errors=[];page.on("pageerror",err=>errors.push(err.message));
      await page.goto(origin+"/results/"+status+"-"+language+".html");
      await page.locator("#result-title").waitFor();
      const contrast = () => page.locator(".authorization-actions .btn").evaluateAll(buttons => {
        const luminance = color => {
          const channels = color.match(/[\d.]+/g).slice(0,3).map(value => {
            const channel = Number(value)/255;
            return channel <= 0.04045 ? channel/12.92 : ((channel+0.055)/1.055)**2.4;
          });
          return channels[0]*0.2126 + channels[1]*0.7152 + channels[2]*0.0722;
        };
        return buttons.map(button => {
          const style=getComputedStyle(button),text=luminance(style.color),background=luminance(style.backgroundColor);
          return (Math.max(text,background)+0.05)/(Math.min(text,background)+0.05);
        });
      });
      assert.ok((await contrast()).every(ratio=>ratio>=4.5),"Result buttons must have readable text immediately");
      await page.locator(".authorization-actions a.btn").hover();
      assert.ok((await contrast()).every(ratio=>ratio>=4.5),"Result buttons must remain readable on hover");
      await page.mouse.move(0,0);
      await screenshot(page,`oauth-${status}-${language}-${viewport.width}-${dark?"dark":"light"}`);
      await page.evaluate(()=>{window.close=()=>{};});
      await page.locator("#close-result").click();
      assert.equal(await page.locator("#close-hint").isVisible(),true);
      assert.deepEqual(errors,[]);
    }
  }
});
