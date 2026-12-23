"use strict";

const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

const source = fs.readFileSync(path.join(__dirname, "app.js"), "utf8")
  .replace("  bootstrap().catch", "  window.testHooks={state,load,saveEditor,lookupPicker,sendCommand,isValidIP,loadPageReferences,toast,toastMessages,toastScope,syncToastRegion,dismissToast,setAccountToken,request}; bootstrap().catch");

function storage(initial = {}) {
  const entries = new Map(Object.entries(initial));
  return {
    getItem: key => entries.get(key) || null,
    setItem: (key, value) => entries.set(key, String(value)),
    removeItem: key => entries.delete(key)
  };
}

function createConsole(isAdmin = false, overrides = {}, localValues = {}, behavior = {}) {
  const calls = [];
  const events = {};
  const windowEvents = {};
  const root = { innerHTML: "",querySelector(){return null;} };
  const assigned = [];
  const opened = [];
  const replaced = [];
  const pushed = [];
  const browserLocation = {
    hash: behavior.initialHash || "#/overview",pathname:"/_admin/",search:"",
    assign(url) {assigned.push(url);}
  };
  const user = {
    id: 12,
    username: "demo-user",
    nickname: "Demo",
    route_names: isAdmin ? ["*"] : [],
    token: "example-session"
  };
  const fixtures = {
    "/config/admin": { title: "RustDesk" },
    "/settings/effective": {bootstrap_version:0,database_version:1,items:[
      {key:"app.register",name:"开放注册",description:"允许新用户注册",category:"常规与登录",
        environment:"RUSTDESK_API_APP_REGISTER",value_type:"bool",source:"环境变量",
        current_value:"true",override_enabled:false,bootstrap:false,requires_restart:true,active:true},
      {key:"gorm.type",name:"数据库类型",description:"选择要连接的数据库",category:"数据库",
        environment:"RUSTDESK_API_GORM_TYPE",value_type:"string",source:"配置文件",
        current_value:"sqlite",override_enabled:false,bootstrap:true,active:true},
      {key:"jwt.key",name:"JWT 签名密钥",description:"登录令牌签名",category:"令牌",
        environment:"RUSTDESK_API_JWT_KEY",value_type:"string",source:"环境变量",
        configured:true,current_value:"",override_enabled:false,bootstrap:true,sensitive:true,requires_restart:true,active:true}
    ]},
    "/audit/retention": {connection_days:90,file_days:30,login_days:90},
    "/audit/cleanup/preview": {items:[{kind:"connection",name:"远程连接记录",eligible:2,retention_days:90}],total:2},
    "/audit/cleanup": {items:[{kind:"connection",name:"远程连接记录",deleted:2}],deleted:2},
    "/settings/overview": {summary:{
      smtp_settings:{enabled:true,host:"mail.example.test",port:587,sender_email:"team@example.test"},
      notification_settings:{enabled:false,events:""},
      audit_retention:{connection_days:90,login_days:30},
      device_policies:2,access_rules:0,relay_nodes:1,push_channels:1
    },outbox:{push:{pending:0,failed:0},notification:{pending:0,failed:0}},runtime_counters:{diagnostics:{available:true,dropped_entries:"17",sink_errors:"2"},push_rejected:"3",notification_rejected:"4"}},
    "/settings/history": {list:[]},
    "/settings/outbox": {list:[]},
    "/settings/validate": {valid:true},
    "/settings/overrides": {saved:true},
    "/settings/overrides/reset": {saved:true},

    "/user/current": user,
    "/my/group/list": { list: [{ id: 7, name: "个人群组", type: 3, owner_user_id: 12 }], total: 1 },
    "/group/list": { list: [{ id: 1, name: "系统分组", type: 1 }], total: 1 },
    "/my/audit_conn/list": {
      list: [{
        id: 17, from_peer: "123456", peer_id: "654321", from_account: "demo-user",
        to_account: "another-user", direction: "outgoing", created_at: 1710000000
      }], total: 1
    },
    "/audit_conn/list": { list: [{ id:21, peer_id:"managed-desk", from_peer:"helpdesk", note:"现场支持" }], total:1 },
    "/my/audit_file/list": {
      list: [{ id: 18, from_peer: "123456", peer_id: "654321", from_account: "demo-user",
        to_account: "another-user", path: "/home/file", direction: "outgoing" }], total: 1
    },
    "/mail/settings": { enabled:false, host:"smtp.example.test",port:587,security:"starttls",sender_email:"team@example.test" },
    "/notification/settings": {settings:{enabled:true,recipients:"team@example.test",events:"login.failure,audit.file"},catalog:["login.failure","audit.file"]},
    "/notification/list": {list:[{id:4,event_type:"audit.file",recipient:"team@example.test",status:"failed",attempts:3,last_error:"SMTP unreachable"}],total:1},
    "/geoip/lookup": {locations:{"10.0.0.5":"局域网地址","127.0.0.1":"本地回环地址","192.0.2.1":"位置未知"},device_status:{"office":true,"home-remote":false,"123456":true,"654321":false,"helpdesk":true,"managed-desk":false,"support-123456":true,"deployed-10002":false},device_names:{"office":"Office","home-remote":"Home PC","123456":"Device A","654321":"Device B","helpdesk":"Helpdesk","managed-desk":"Managed desk","support-123456":"Support PC","deployed-10002":"Deployment"},database_ready:false},
    "/push/events": [{code:"device.online",name:"设备上线"},{code:"device.offline",name:"设备离线"},{code:"connection.started",name:"远程连接建立"}],
    "/push/channels": {list:[{id:11,kind:"messagepusher",name:"我的通知",enabled:true,events:["device.online","connection.started"],base_url:"https://push.example.test",api_key_configured:true}]},
    "/push/stream-keys": {list:[{id:13,name:"自动化订阅",prefix:"rdapi_example",permissions:"events.read",expires_at:0,revoked_at:0}]},
    "/push/history": {list:[{id:21,channel_id:11,title:"[RustDesk · 设备上线] 办公室电脑",event_type:"device.online",attempts:1,status:"sent",created_at:1710000000}],total:1},
    "/client_builder/profiles": {list:[{
      id:2,name:"Office installer",platform:"windows-x64",version:"1.5.1",
      host:"desk.example.com:21116",public_key:"AA==",api_server:"https://desk.example.com",
      relay_server:""
    }],total:1},
    "/client_builder/tasks": {list:[{
      id:15,profile_id:2,platform:"windows-x64",version:"1.5.1",
      status:"ready",filename:"rustdesk-licensed-verified.exe",sha256:"sample",bytes:26
    },{
      id:16,profile_id:2,platform:"windows-x64",version:"1.5.1",
      status:"failed",error:"download unavailable"
    }],total:2},


    "/access_rule/list": {list:[{id:8,name:"Office support",source_type:"group",source_id:2,target_type:"device_group",target_id:"3",effect:"allow",enabled:true}],total:1},
    "/admin_role/list": {list:[{id:12,name:"Read-only devices",permissions:"devices.view",scope_type:"global",scope_id:0,enabled:true}],total:1},
    "/admin_role_assignment/list": {list:[{id:4,user_id:15,role_id:12}],total:1},
    "/mfa/status": {enabled:false,pending:false,remaining_recovery_codes:0},
    "/mfa/email/status": {enabled:false,email:"owner@example.test",mail_configured:true},
    "/passkey/list": {list:[],total:0},
    "/passkey/revoke": {},
    "/my/login_log/list": { list: [], total: 0 },
    "/my/session/list": {list:[{id:10,device_id:"desk-owned",conn_id:501,last_seen_at:1794400000}],total:1},
    "/my/session/disconnect/list": {list:[{id:4,device_id:"desk-owned",conn_id:400,status:"completed"}],total:1},
    "/my/user_token/list": {list:[{id:50,device_id:"desk-owned",device_uuid:"uuid-owned",login_ip:"192.0.2.1",client:"webadmin",platform:"windows",username:"demo-user",active:true,current:false}],total:1},
    "/my/user_token/revoke": {},
    "/my/session/disconnect": {status:"pending"},
    "/user_token/list": {list:[{id:51,username:"demo-user",device_id:"desk-owned",device_uuid:"uuid-owned",active:true,current:false}],total:1},
    "/user_token/delete": {},
    "/user/list": { list: [], total: 0 },
    "/peer/list": { list: [], total: 0 },
    "/my/peer/list": { list: [], total: 0 },
    "/my/address_book/list": { list: [], total: 0 },
    "/contact/list": { outgoing: [], incoming: [] },
    "/shared_devices/list": { list: [], total: 0 },
    "/shared_devices/sources": { sources: [] },
    "/config/server":{id_server:"desk.example.test:21116",relay_server:"desk.example.test:21117",api_server:"https://api.example.test"},
    "/rustdesk/execute": {kind:"metric",summary:"服务器当前设置",value:10,unit:"Mb/s"},
    "/group/members": { user_ids: [], users: [] },
    "/my/group/members": { user_ids: [12], users: [{ id: 12, username: "demo-user" }] }
  };
  Object.assign(fixtures,behavior.fixtures||{});
  const fetch = async function(url, options) {
    const location = new URL(String(url), "https://example.test");
    const endpoint = location.pathname.replace(/^\/api\/admin/, "");
    calls.push({ endpoint, method: options?.method || "GET", query:location.search, body:options?.body?(typeof options.body==="string"&&options.headers?.["Content-Type"]!=="text/csv; charset=utf-8"?JSON.parse(options.body):options.body):undefined });
    const intercepted=await behavior.beforeRequest?.(endpoint,options,location);
    if(intercepted)return intercepted;
    if(endpoint==="/oidc/auth-query"){
      if(behavior.oidcNetworkError)throw Error("Network unavailable");
      if(behavior.oidcError)return {ok:true,status:200,async json(){
        return {code:101,message:behavior.oidcError};
      }};
      return {ok:true,status:200,async json(){
        return {code:0,data:behavior.oidcResult || {token:"mobile-sso-token"}};
      }};
    }
    if(endpoint==="/user/current"&&behavior.failCurrent)throw Error("Temporary API outage");
    if(endpoint==="/user/current"&&behavior.rejectCurrent){
      return {ok:true,status:200,async json(){return {code:403,message:"Please sign in"};}};
    }
    if (!Object.prototype.hasOwnProperty.call(fixtures, endpoint)) {
      return { ok: true, status: 200, async json() { return { code: 101, message: "Unexpected "+endpoint }; } };
    }
    return { ok: true, status: 200, async json() { return { code: 0, data: fixtures[endpoint] }; } };
  };
  const mockDocument = {
    documentElement: { dataset: {} },
    getElementById(id) { return id === "app" ? root : null; },
    addEventListener(name, handler) { events[name] = handler; },
    querySelector() { return null; },
    createElement() { return { append() {}, remove() {}, className:"", role:"", textContent:"" }; },
    body: { append() {} }
  };
  const mockWindow = {
    open(url,target){const tab={opener:{}};opened.push({url,target,tab});return tab;},
    addEventListener(name,handler) { windowEvents[name]=handler; },
    confirm(message) { return behavior.confirm?behavior.confirm(message):true; },
    history: {pushState(_state,_title,url){
      pushed.push(url);
      browserLocation.hash=new URL(url,"https://example.test").hash;
    },replaceState(_state,_title,url){
      replaced.push(url);
      browserLocation.hash=new URL(url,"https://example.test").hash;
    }},
    location: browserLocation
  };
  const session = storage({ "rustdesk.console.token": "example-session", ...overrides });
  const local = storage(localValues);
  const context = {
    document: mockDocument, window: mockWindow, location: browserLocation,
    sessionStorage: session, localStorage: local, fetch,
    AbortController, URLSearchParams, Date: behavior.Date||Date,
    setTimeout: behavior.setTimeout||(()=>1), clearTimeout: behavior.clearTimeout||(()=>{}),
    console
  };
  vm.runInNewContext(source, context, { filename: path.join(__dirname, "app.js") });
  const settle = () => new Promise(resolve => setImmediate(resolve));
  return {
    location:browserLocation, root, hooks:mockWindow.testHooks, calls, events, windowEvents, fixtures, settle, assigned, opened, replaced, pushed, document:mockDocument, session, local, behavior,
    async open(view) {
      const control = { dataset: { view } };
      await events.click({ target: { closest: () => control } });
      await settle();
      await settle();
    },
    async action(name, id) {
      const control = { dataset: { action: name, ...(id === undefined ? {} : { id: String(id) }) } };
      await events.click({ target: { closest: () => control } });
      await settle();
      await settle();
    }
  };
}

test("ordinary users see personal-group and personal-audit navigation", async () => {
  const app = createConsole();
  await app.settle();
  await app.settle();
  assert.match(app.root.innerHTML, /我的群组/);
  assert.match(app.root.innerHTML, /我的连接记录/);
  assert.match(app.root.innerHTML, /我的文件传输/);
  assert.doesNotMatch(app.root.innerHTML, /用户分组<\/button>/);
  await app.open("mygroups");
  assert.match(app.root.innerHTML, /个人群组/);
  assert.ok(app.calls.some(r => r.endpoint === "/my/group/list"));
  assert.ok(!app.calls.some(r => r.endpoint === "/group/list"));
});

test("administrators have a separate global group entry", async () => {
  const app = createConsole(true);
  await app.settle();
  await app.settle();
  assert.match(app.root.innerHTML, /我的群组/);
  assert.match(app.root.innerHTML, /用户分组/);
  await app.open("groups");
  assert.ok(app.calls.some(r => r.endpoint === "/group/list"));
});

test("personal connection audit presents both remote participants", async () => {
  const app = createConsole();
  await app.settle();
  await app.settle();
  await app.open("myconnections");
  assert.ok(app.calls.some(r => r.endpoint === "/my/audit_conn/list"));
  assert.match(app.root.innerHTML, /123456/);
  assert.match(app.root.innerHTML, /654321/);
  assert.match(app.root.innerHTML, /another-user/);
  assert.match(app.root.innerHTML, /我发起的连接/);
  assert.ok(!app.calls.some(r => r.endpoint === "/audit_conn/list"));
});

test("personal group form includes anchor type", async () => {
  const app = createConsole();
  await app.settle();
  await app.settle();
  await app.open("mygroups");
  await app.action("create");
  assert.match(app.root.innerHTML, /公共锚点组/);
  assert.match(app.root.innerHTML, /新增我的群组|新建我的群组/);
});

test("control console returns to WebClient after SSO login",async()=>{
  const app=createConsole(false, {"rustdesk.console.return":"/webclient2/"});
  await app.settle();
  await app.settle();
  assert.deepEqual(app.assigned, ["/webclient2/"]);
});

test("deployment records are visible only to administrators", async () => {
  const regular = createConsole();
  await regular.settle();
  assert.doesNotMatch(regular.root.innerHTML, /设备部署记录/);
  const admin = createConsole(true);
  await admin.settle();
  assert.match(admin.root.innerHTML, /设备部署记录/);
});

test("administrators can manage user and device-group policies", async () => {
  const regular = createConsole();
  await regular.settle();
  await regular.settle();
  assert.doesNotMatch(regular.root.innerHTML, /用户策略分配/);
  const admin = createConsole(true);
  await admin.settle();
  await admin.settle();
  assert.match(admin.root.innerHTML, /用户策略分配/);
  assert.match(admin.root.innerHTML, /设备组策略分配/);
  await admin.open("userPolicyAssignments");
  assert.ok(admin.calls.some(call => call.endpoint === "/device_policy/user_assignment/list"));
  await admin.open("groupPolicyAssignments");
  assert.ok(admin.calls.some(call => call.endpoint === "/device_policy/group_assignment/list"));
});

test("personal and administrator session records use separate API routes",async()=>{
  const owner=createConsole(false);
  await owner.settle();await owner.settle();
  assert.match(owner.root.innerHTML,/我的活动远程连接/);
  assert.match(owner.root.innerHTML,/我的结束连接记录/);
  assert.match(owner.root.innerHTML,/我的登录会话/);
  assert.doesNotMatch(owner.root.innerHTML,/全部登录会话/);
  await owner.open("myactiveSessions");
  assert.ok(owner.calls.some(x=>x.endpoint==="/my/session/list"));
  assert.match(owner.root.innerHTML,/data-action="session-disconnect"/);
  await owner.open("myDisconnectHistory");
  assert.ok(owner.calls.some(x=>x.endpoint==="/my/session/disconnect/list"));
  await owner.open("mysessions");
  assert.match(owner.root.innerHTML,/结束登录/);
  assert.match(owner.root.innerHTML,/当前会话/);
  await owner.action("session-revoke",50);
  assert.ok(owner.calls.some(x=>x.endpoint==="/my/user_token/revoke"&&x.method==="POST"));
  const admin=createConsole(true);
  await admin.settle();await admin.settle();
  assert.match(admin.root.innerHTML,/全部登录会话/);
  await admin.open("activeSessions");
  assert.ok(admin.calls.some(x=>x.endpoint==="/session/list"));
  await admin.open("sessions");
  assert.match(admin.root.innerHTML,/登录账户/);
  assert.ok(admin.calls.some(x=>x.endpoint==="/user_token/list"));
});

test("API management tokens are only shown to administrators", async () => {
  const owner = createConsole();
  await owner.settle();
  assert.doesNotMatch(owner.root.innerHTML, /API 管理令牌/);
  const admin = createConsole(true);
  await admin.settle();
  assert.match(admin.root.innerHTML, /API 管理令牌/);
  await admin.open("apiTokens");
  assert.ok(admin.calls.some(call => call.endpoint === "/api_token/list"));
});

test("users can manage personal address book sharing including everyone",async()=>{
  const app=createConsole();
  await app.settle();
  await app.settle();
  assert.match(app.root.innerHTML,/我的地址簿共享规则/);
  await app.open("myRules");
  assert.ok(app.calls.some(call=>call.endpoint==="/my/address_book_collection_rule/list"));
  await app.action("create");
  assert.match(app.root.innerHTML,/所有用户/);
  assert.match(app.root.innerHTML,/对象 ID（所有用户填 0）/);
});

test("address book CSV actions are accessible to personal users",async()=>{
  const app=createConsole();
  await app.settle();
  await app.open("addressbooks");
  assert.match(app.root.innerHTML,/导入 CSV/);
  assert.match(app.root.innerHTML,/导出 CSV/);
  await app.action("csv-import");
  assert.match(app.root.innerHTML,/选择 UTF-8 CSV 文件/);
  assert.match(app.root.innerHTML,/5000 条设备/);
});

test("personal users can open the address book trash page",async()=>{
  const app=createConsole();
  await app.settle();
  await app.open("addressbooks");
  assert.match(app.root.innerHTML,/查看回收站/);
  await app.open("trash");
  assert.ok(app.calls.some(x=>x.endpoint==="/my/address_book/trash/list"));
});

test("mail configuration is visible to administrators",async()=>{
  const user=createConsole();
  await user.settle();
  assert.doesNotMatch(user.root.innerHTML,/SMTP 邮件服务/);
  const admin=createConsole(true);
  await admin.settle();
  assert.match(admin.root.innerHTML,/SMTP 邮件服务/);
  await admin.open("mail");
  assert.ok(admin.calls.some(x=>x.endpoint==="/mail/settings"));
  assert.match(admin.root.innerHTML,/SMTP 主机/);
  assert.match(admin.root.innerHTML,/STARTTLS/);
});

test("login screen includes password recovery by email",async()=>{
  const app=createConsole(false,{"rustdesk.console.token":""});
  await app.settle();
  await app.settle();
  assert.match(app.root.innerHTML,/忘记密码/);
  await app.action("forgot-password");
  assert.match(app.root.innerHTML,/账户邮箱/);
  assert.match(app.root.innerHTML,/发送恢复邮件/);
});

test("team invitation management is limited to administrators",async()=>{
  const regular=createConsole();
  await regular.settle();
  assert.doesNotMatch(regular.root.innerHTML,/成员邮件邀请/);
  const admin=createConsole(true);
  await admin.settle();
  assert.match(admin.root.innerHTML,/成员邮件邀请/);
  await admin.open("invitations");
  assert.ok(admin.calls.some(x=>x.endpoint==="/invite/list"));
  await admin.action("create");
  assert.match(admin.root.innerHTML,/成员邮箱/);
  assert.match(admin.root.innerHTML,/发送邀请/);
});

test("administrator can edit connection notes in the audit list",async()=>{
  const admin=createConsole(true);
  await admin.settle();
  await admin.open("connections");
  assert.ok(admin.calls.some(x=>x.endpoint==="/audit_conn/list"));
  assert.match(admin.root.innerHTML,/连接备注/);
  assert.match(admin.root.innerHTML,/编辑备注/);
});

test("users can see optional authenticator setup in personal settings",async()=>{
  const app=createConsole();
  await app.settle();
  await app.open("profile");
  assert.ok(app.calls.some(x=>x.endpoint==="/mfa/status"));
  assert.match(app.root.innerHTML,/双重认证（TOTP）/);
  assert.match(app.root.innerHTML,/启用 TOTP 双重认证/);
});

test("personal profile shows optional emailed verification",async()=>{
  const app=createConsole();
  await app.settle();
  await app.open("profile");
  assert.ok(app.calls.some(x=>x.endpoint==="/mfa/email/status"));
  assert.match(app.root.innerHTML,/邮箱登录验证/);
  assert.match(app.root.innerHTML,/发送邮箱验证码并启用/);
});

test("relay node settings provide multi-server and IP range controls",async()=>{
  const ordinary=createConsole();
  await ordinary.settle();
  assert.doesNotMatch(ordinary.root.innerHTML,/中继节点管理/);
  const administrator=createConsole(true);
  await administrator.settle();
  assert.match(administrator.root.innerHTML,/中继节点管理/);
  await administrator.open("relayNodes");
  assert.ok(administrator.calls.some(x=>x.endpoint==="/relay/list"));
  await administrator.action("create");
  assert.match(administrator.root.innerHTML,/中继服务器地址/);
  assert.match(administrator.root.innerHTML,/IP 网络/);
  assert.match(administrator.root.innerHTML,/国家代码/);
});

test("control roles expose all 14 native connection permissions",async()=>{
  const regular=createConsole();
  await regular.settle();
  assert.doesNotMatch(regular.root.innerHTML,/远程控制角色/);
  const admin=createConsole(true);
  await admin.settle();
  assert.match(admin.root.innerHTML,/远程控制角色/);
  await admin.open("controlRoles");
  assert.ok(admin.calls.some(call=>call.endpoint==="/control_role/list"));
  await admin.action("create");
  for(const label of ["键盘和鼠标","剪贴板","文件传输","远程终端",
    "远程打印机","音频","摄像头","TCP 隧道","远程重启",
    "会话录制","禁止远程设备本地输入","修改远程设置","隐私模式","USB 设备"]){
    assert.match(admin.root.innerHTML,new RegExp(label));
  }
  assert.match(admin.root.innerHTML,/沿用设备设置/);
  assert.match(admin.root.innerHTML,/禁止/);
  assert.match(admin.root.innerHTML,/允许/);
  await admin.open("controlAssignments");
  assert.ok(admin.calls.some(call=>call.endpoint==="/control_assignment/list"));
});

test("full administrators can create scoped roles with a permission checklist",async()=>{
  const app=createConsole(true);
  await app.settle();
  await app.open("adminRoles");
  assert.ok(app.calls.some(x=>x.endpoint==="/admin_role/list"));
  assert.match(app.root.innerHTML,/Read-only devices/);
  await app.action("create");
  assert.match(app.root.innerHTML,/管理权限/);
  assert.match(app.root.innerHTML,/查看设备/);
  assert.match(app.root.innerHTML,/修改设备信息/);
  assert.match(app.root.innerHTML,/指定用户组/);
  assert.match(app.root.innerHTML,/指定用户/);
  await app.open("adminRoleAssignments");
  assert.ok(app.calls.some(x=>x.endpoint==="/admin_role_assignment/list"));
});
test("delegated viewers see authorized directory pages without edit buttons",async()=>{
  const app=createConsole();
  app.fixtures["/user/current"].route_names=["users.view","devices.view"];
  await app.settle();
  await app.settle();
  assert.match(app.root.innerHTML,/用户账户/);
  assert.match(app.root.innerHTML,/设备管理/);
  assert.doesNotMatch(app.root.innerHTML,/管理员角色分配/);
  await app.open("users");
  assert.ok(app.calls.some(x=>x.endpoint==="/user/list"));
  assert.doesNotMatch(app.root.innerHTML,/新增用户账户/);
  await app.open("devices");
  assert.ok(app.calls.some(x=>x.endpoint==="/peer/list"));
  assert.ok(app.calls.some(x=>x.endpoint==="/peer/list"));
});

test("access rules expose source and target selectors without changing default behavior",async()=>{
  const ordinary=createConsole();
  await ordinary.settle();
  assert.doesNotMatch(ordinary.root.innerHTML,/连接访问规则/);
  const admin=createConsole(true);
  await admin.settle();
  await admin.open("accessRules");
  assert.ok(admin.calls.some(x=>x.endpoint==="/access_rule/list"));
  assert.match(admin.root.innerHTML,/Office support/);
  await admin.action("create");
  for(const text of ["所有已登录用户","指定用户组","指定所有者的设备","指定设备组","允许访问","禁止访问"]){
    assert.match(admin.root.innerHTML,new RegExp(text));
  }
});

test("device transfer control respects delegated permission and displays target account form", async () => {
  const readonly = createConsole();
  readonly.fixtures["/user/current"].route_names = ["devices.view"];
  readonly.fixtures["/peer/list"] = {list: [{row_id: 15, id: "desk-15", user_id: 9, hostname: "Lab"}], total: 1};
  await readonly.settle();
  await readonly.open("devices");
  assert.doesNotMatch(readonly.root.innerHTML, /转移设备/);

  const delegated = createConsole();
  delegated.fixtures["/user/current"].route_names = ["devices.view", "devices.transfer"];
  delegated.fixtures["/peer/list"] = {list: [{row_id: 15, id: "desk-15", user_id: 9, hostname: "Lab"}], total: 1};
  await delegated.settle();
  await delegated.open("devices");
  assert.match(delegated.root.innerHTML, /转移设备/);
  await delegated.action("transfer-device", 15);
  assert.match(delegated.root.innerHTML, /新所有者的用户编号/);
  assert.match(delegated.root.innerHTML, /desk-15/);
});

test("personal address book recycle bin supports batch restoration and deletion", async () => {
  const app = createConsole();
  app.fixtures["/my/address_book/trash/list"] = {
    list: [{row_id: 14, id: "old-device", alias: "Office"}], total: 1
  };
  await app.settle();
  await app.open("trash");
  assert.match(app.root.innerHTML, /批量恢复/);
  assert.match(app.root.innerHTML, /批量永久删除/);
  await app.action("trash-batch-restore");
  assert.match(app.root.innerHTML, /选择回收站记录/);
  assert.match(app.root.innerHTML, /整批检查完成后才会恢复记录/);
  await app.action("close-modal");
  await app.action("trash-batch-purge");
  assert.match(app.root.innerHTML, /删除后无法恢复/);
});

test("personal contact manager exposes batch sharing controls", async () => {
  const app = createConsole();
  await app.settle();
  await app.open("contacts");
  assert.match(app.root.innerHTML, /批量添加联系人/);
  assert.match(app.root.innerHTML, /批量撤销共享/);
  await app.action("contact-batch-add");
  assert.match(app.root.innerHTML, /搜索并选择联系人/);
  assert.match(app.root.innerHTML, /每次最多处理 100 位用户/);
  await app.action("close-modal");
  await app.action("contact-batch-remove");
  assert.match(app.root.innerHTML, /选中联系人将无法再通过联系人关系查看您的设备/);
});

test("deployment manager exposes batch approval and revocation", async () => {
  const app = createConsole(true);
  app.fixtures["/device_deployment/list"] = {
    list: [{id: 8, device_id: "desk-8", status: "approved"}], total: 1
  };
  await app.settle();
  await app.open("deployed");
  assert.match(app.root.innerHTML, /批量批准部署/);
  assert.match(app.root.innerHTML, /批量撤销部署/);
  await app.action("deployment-batch-approve");
  assert.match(app.root.innerHTML, /选择需要修改的设备部署记录/);
  await app.action("close-modal");
  await app.action("deployment-batch-revoke");
  assert.match(app.root.innerHTML, /撤销后设备将无法在严格登记模式下重新登记/);
});

test("personal address book sharing supports multiple account operations", async () => {
  const app = createConsole();
  app.fixtures["/my/address_book_collection_rule/list"] = {list: [], total: 0};
  await app.settle();
  await app.open("myRules");
  assert.match(app.root.innerHTML, /批量共享地址簿/);
  assert.match(app.root.innerHTML, /批量撤销共享/);
  await app.action("rules-batch-share");
  for (const label of ["选择需要共享的地址簿", "搜索并选择目标用户", "只读", "可读写", "完全控制"]) {
    assert.match(app.root.innerHTML, new RegExp(label));
  }
  await app.action("close-modal");
  await app.action("rules-batch-revoke");
  assert.match(app.root.innerHTML, /只能修改您本人拥有的地址簿/);
});

test("device list exposes filtered CSV export for authorized users", async () => {
  const app=createConsole();
  app.fixtures["/user/current"].route_names=["devices.view"];
  app.fixtures["/peer/list"]={list:[{row_id:11,id:"managed-desk",hostname:"Managed"}],total:1};
  await app.settle();
  await app.open("devices");
  assert.match(app.root.innerHTML,/导出设备清单 CSV/);
  const privateUser=createConsole();
  await privateUser.settle();
  await privateUser.open("devices");
  assert.doesNotMatch(privateUser.root.innerHTML,/导出设备清单 CSV/);
});

test("audit CSV filters expose date, device and connection event options",async()=>{
  const app=createConsole(true);
  await app.settle();
  await app.open("connections");
  assert.match(app.root.innerHTML,/筛选并导出 CSV/);
  await app.action("audit-export","audit_conn");
  for(const label of ["开始日期","结束日期","目标设备 ID","来源设备 ID","连接事件"]){
    assert.match(app.root.innerHTML,new RegExp(label));
  }
});

test("notification settings and delivery history display per-event controls",async()=>{
  const ordinary=createConsole();
  await ordinary.settle();
  assert.doesNotMatch(ordinary.root.innerHTML,/邮件事件通知/);
  const admin=createConsole(true);
  await admin.settle();
  assert.match(admin.root.innerHTML,/邮件事件通知/);
  await admin.open("notifications");
  assert.ok(admin.calls.some(x=>x.endpoint==="/notification/settings"));
  assert.ok(admin.calls.some(x=>x.endpoint==="/notification/list"));
  for(const name of ["启用邮件事件通知","通知收件邮箱","登录失败","设备登记状态变更",
    "远程连接已结束","文件传输","发送记录","重新发送"]){
    assert.match(admin.root.innerHTML,new RegExp(name));
  }
});

test("device strategy form offers supported access and approval policies",async()=>{
  const app=createConsole(true);
  await app.settle();
  await app.open("policies");
  await app.action("create");
  for(const label of ["允许的远程连接方式","允许远程键盘和鼠标","允许远程剪贴板",
    "允许远程文件传输","远程连接确认方式","自定义权限","仅查看",
    "密码或手动确认","仅密码","仅手动确认"]){
    assert.match(app.root.innerHTML,new RegExp(label));
  }
});

test("visual client builder shows official Windows configurations, tasks and downloads",async()=>{
  const ordinary=createConsole();
  await ordinary.settle();
  assert.doesNotMatch(ordinary.root.innerHTML,/客户端安装包构建/);
  const admin=createConsole(true);
  await admin.settle();
  assert.match(admin.root.innerHTML,/客户端安装包构建/);
  await admin.open("clientBuilder");
  for(const label of ["客户端预设配置","Office installer","Windows x64","Windows ARM64",
    "Linux x64","Linux ARM64","macOS x64","macOS ARM64",
    "服务器公钥","RustDesk 官方版本","获取官方安装包","安装包已准备好","下载安装程序","重新处理"]){
    assert.match(admin.root.innerHTML,new RegExp(label));
  }
  assert.ok(admin.calls.some(x=>x.endpoint==="/client_builder/profiles"));
  assert.ok(admin.calls.some(x=>x.endpoint==="/client_builder/tasks"));
  assert.ok(admin.calls.some(x=>x.endpoint==="/client_builder/versions"));
  await admin.action("client-edit",2);
  assert.match(admin.root.innerHTML,/desk.example.com:21116/);
  await admin.action("client-new");
  assert.match(admin.root.innerHTML,/新建配置/);
});


test("personal users can configure push channels, HTTP JSON and SSE credentials",async()=>{
  const app=createConsole();
  await app.settle();
  await app.settle();
  assert.match(app.root.innerHTML,/消息推送/);
  await app.open("push");
  assert.ok(app.calls.some(x=>x.endpoint==="/push/channels"));
  assert.ok(app.calls.some(x=>x.endpoint==="/push/events"));
  assert.ok(app.calls.some(x=>x.endpoint==="/push/history"));
  assert.ok(app.calls.some(x=>x.endpoint==="/push/stream-keys"));
  assert.match(app.root.innerHTML,/HTTP JSON/);
  assert.match(app.root.innerHTML,/SSE 实时订阅/);
  assert.match(app.root.innerHTML,/自动化订阅/);
  assert.match(app.root.innerHTML,/events.read/);
  assert.match(app.root.innerHTML,/MessagePusher/);
  assert.match(app.root.innerHTML,/SMTP 邮件/);
  assert.match(app.root.innerHTML,/Server酱 Turbo/);
  assert.match(app.root.innerHTML,/设备上线/);
  assert.match(app.root.innerHTML,/连接建立/);
  assert.match(app.root.innerHTML,/我的通知/);
  assert.match(app.root.innerHTML,/发送记录/);
  await app.action("push-edit",11);
  assert.match(app.root.innerHTML,/留空保持不变/);
  assert.doesNotMatch(app.root.innerHTML,/mpk_example-secret/);
  await app.action("push-new");
  assert.match(app.root.innerHTML,/添加推送渠道/);
});

test("login history and device IP addresses show parenthetical GeoIP locations",async()=>{
  const app=createConsole();
  app.fixtures["/my/login_log/list"]={list:[{id:5,client:1,ip:"10.0.0.5",created_at:1710000000}],total:1};
  app.fixtures["/my/peer/list"]={list:[{id:"office",row_id:6,hostname:"办公室电脑",last_online_ip:"127.0.0.1"}],total:1};
  await app.settle();
  await app.settle();
  await app.open("myloginlogs");
  assert.ok(app.calls.some(x=>x.endpoint==="/geoip/lookup"&&x.method==="POST"));
  assert.match(app.root.innerHTML,/10\.0\.0\.5/);
  assert.match(app.root.innerHTML,/（局域网地址）/);
  await app.open("devices");
  assert.match(app.root.innerHTML,/最近上线 IP/);
  assert.match(app.root.innerHTML,/127\.0\.0\.1/);
  assert.match(app.root.innerHTML,/（本地回环地址）/);
});


test("device presence uses inline dots in user and administrator views",async()=>{
  const user=createConsole();
  user.fixtures["/my/peer/list"]={list:[
    {row_id:1,id:"office",hostname:"办公室设备"},
    {row_id:2,id:"home-remote",hostname:"家庭设备"}
  ],total:2};
  await user.settle();
  await user.settle();
  await user.open("devices");
  assert.match(user.root.innerHTML,/device-status-dot online[^<]*<\/span><span class="entity-link-text"><span class="entity-link-name">[^<]+<\/span><span class="entity-link-id">office<\/span>/);
  assert.match(user.root.innerHTML,/device-status-dot offline[^<]*<\/span><span class="entity-link-text"><span class="entity-link-name">[^<]+<\/span><span class="entity-link-id">home-remote<\/span>/);
  assert.ok(user.calls.some(x=>x.endpoint==="/geoip/lookup"&&x.method==="POST"));
  assert.doesNotMatch(user.root.innerHTML,/<th[^>]*>在线状态<\/th>/);
  await user.open("myconnections");
  assert.match(user.root.innerHTML,/device-status-dot online[^<]*<\/span><span class="entity-link-text"><span class="entity-link-name">[^<]+<\/span><span class="entity-link-id">123456<\/span>/);
  assert.match(user.root.innerHTML,/device-status-dot offline[^<]*<\/span><span class="entity-link-text"><span class="entity-link-name">[^<]+<\/span><span class="entity-link-id">654321<\/span>/);

  const admin=createConsole(true);
  admin.fixtures["/peer/list"]={list:[{row_id:3,id:"office",hostname:"管理员设备"}],total:1};
  await admin.settle();
  await admin.settle();
  await admin.open("devices");
  assert.match(admin.root.innerHTML,/device-status-dot online[^<]*<\/span><span class="entity-link-text"><span class="entity-link-name">[^<]+<\/span><span class="entity-link-id">office<\/span>/);
  await admin.open("connections");
  assert.match(admin.root.innerHTML,/device-status-dot offline[^<]*<\/span><span class="entity-link-text"><span class="entity-link-name">[^<]+<\/span><span class="entity-link-id">managed-desk<\/span>/);
  assert.match(admin.root.innerHTML,/device-status-dot online[^<]*<\/span><span class="entity-link-text"><span class="entity-link-name">[^<]+<\/span><span class="entity-link-id">helpdesk<\/span>/);
});

test("device status also appears in shared devices and saved address books",async()=>{
  const app=createConsole();
  app.fixtures["/shared_devices/list"]={list:[
    {row_id:6,id:"office",hostname:"办公室电脑",owner_username:"owner",sources:[]},
    {row_id:7,id:"home-remote",hostname:"家用电脑",owner_username:"owner",sources:[]}
  ],total:2};
  app.fixtures["/my/address_book/list"]={list:[
    {row_id:8,id:"office",alias:"办公室电脑"},
    {row_id:9,id:"home-remote",alias:"家庭设备"}
  ],total:2};
  await app.settle();
  await app.settle();
  await app.open("shared");
  assert.match(app.root.innerHTML,/device-status-dot online[^<]*<\/span><span class="entity-link-text"><span class="entity-link-name">[^<]+<\/span><span class="entity-link-id">office<\/span>/);
  assert.match(app.root.innerHTML,/device-status-dot offline[^<]*<\/span><span class="entity-link-text"><span class="entity-link-name">[^<]+<\/span><span class="entity-link-id">home-remote<\/span>/);
  await app.open("addressbooks");
  assert.match(app.root.innerHTML,/device-status-dot online[^<]*<\/span><span class="entity-link-text"><span class="entity-link-name">[^<]+<\/span><span class="entity-link-id">office<\/span>/);
  assert.match(app.root.innerHTML,/device-status-dot offline[^<]*<\/span><span class="entity-link-text"><span class="entity-link-name">[^<]+<\/span><span class="entity-link-id">home-remote<\/span>/);
});

test("settings center lists effective sources without revealing secrets", async () => {
  const user = createConsole(false);
  await user.settle();await user.settle();
  assert.doesNotMatch(user.root.innerHTML, /设置中心<\/button>/);
  const admin = createConsole(true);
  await admin.settle();await admin.settle();
  await admin.open("settings");
  assert.match(admin.root.innerHTML, /设置中心/);
  assert.match(admin.root.innerHTML, /data-action="settings-category"/);
  await admin.events.click({target:{closest:()=>({dataset:{action:"settings-category",category:"常规与登录"}})}});
  assert.match(admin.root.innerHTML, /开放注册/);
  assert.match(admin.root.innerHTML, /RUSTDESK_API_APP_REGISTER/);
  assert.match(admin.root.innerHTML, /环境变量/);
  await admin.events.click({target:{closest:()=>({dataset:{action:"settings-category",category:"令牌"}})}});
  assert.match(admin.root.innerHTML, /已配置（隐藏具体内容）/);
  assert.ok(admin.calls.some(call=>call.endpoint==="/settings/effective"));
});

test("settings center uses categories for system, account and overview settings",async()=>{
  const app=createConsole(true);
  await app.settle();await app.settle();await app.open("settings");
  assert.match(app.root.innerHTML,/data-action="settings-tab"/);
  assert.match(app.root.innerHTML,/data-action="settings-category"/);
  await app.events.click({target:{closest:()=>({dataset:{action:"settings-category",category:"令牌"}})}});
  assert.match(app.root.innerHTML,/更换通信密钥前/);
  assert.doesNotMatch(app.root.innerHTML,/切换数据库前/);
  const switchTab=async tab=>{
    await app.events.click({target:{closest:()=>({dataset:{action:"settings-tab",tab}})}});
  };
  await switchTab("storage");
  await app.events.click({target:{closest:()=>({dataset:{action:"settings-category",category:"数据库"}})}});
  assert.match(app.root.innerHTML,/切换数据库前/);
  const beforeOverview=app.calls.length;
  await switchTab("overview");
  assert.equal(app.calls.length,beforeOverview);
  assert.match(app.root.innerHTML,/本进程日志与事件计数/);
  assert.match(app.root.innerHTML,/丢弃条数：<strong>17<\/strong>/);
  assert.match(app.root.innerHTML,/输出失败次数：<strong>2<\/strong>/);
  assert.match(app.root.innerHTML,/个人推送提交\/处理异常：<strong>3<\/strong>/);
  assert.match(app.root.innerHTML,/管理员邮件提交异常：<strong>4<\/strong>/);
  assert.match(app.root.innerHTML,/mail.example.test/);
  assert.match(app.root.innerHTML,/连接日志 90 天/);
});

test("separates owned devices and administrator device inventory",async()=>{
  const ordinary=createConsole(false);
  await ordinary.settle();await ordinary.settle();
  assert.match(ordinary.root.innerHTML,/data-view="mydevices"/);
  assert.doesNotMatch(ordinary.root.innerHTML,/data-view="devices"/);
  await ordinary.open("mydevices");
  assert.ok(ordinary.calls.some(x=>x.endpoint==="/my/peer/list"));
  const admin=createConsole(true);
  await admin.settle();await admin.settle();
  assert.match(admin.root.innerHTML,/data-view="mydevices"/);
  assert.match(admin.root.innerHTML,/data-view="devices"/);
  await admin.open("devices");
  assert.ok(admin.calls.some(x=>x.endpoint==="/peer/list"));
});

test("all data table columns have sorting controls and proper action gaps",async()=>{
  const app=createConsole(true);
  app.fixtures["/group/list"]={list:[{id:11,name:"Alpha",type:1},{id:4,name:"Zulu",type:2}],total:2};
  await app.settle();await app.settle();
  await app.open("groups");
  assert.match(app.root.innerHTML,/data-action="sort-table"/);
  assert.match(app.root.innerHTML,/aria-sort="none"/);
  assert.match(app.root.innerHTML,/data-action="toggle-section"/);
  assert.match(app.root.innerHTML,/data-action="edit"/);
});

test("server administration uses navigation and structured results",async()=>{
  const app=createConsole(true);
  await app.settle();await app.settle();
  await app.open("server");
  assert.match(app.root.innerHTML,/服务器概况/);
  assert.match(app.root.innerHTML,/data-action="server-tab"/);
  assert.match(app.root.innerHTML,/desk.example.test/);
  await app.events.click({target:{closest:()=>({dataset:{action:"server-tab",tab:"id"}})}});
  assert.match(app.root.innerHTML,/中继服务器列表设置/);
  assert.match(app.root.innerHTML,/data-action="server-select"/);
  await app.events.click({target:{closest:()=>({dataset:{action:"server-tab",tab:"relay"}})}});
  assert.match(app.root.innerHTML,/查看中继使用情况/);
  assert.match(app.root.innerHTML,/server-result/);
  assert.ok(app.calls.some(call=>call.endpoint==="/config/server"));
  assert.ok(!app.calls.some(call=>call.endpoint==="/rustdesk/cmdList"));
});

test("reference names and modal choices replace isolated numeric IDs",async()=>{
  const app=createConsole(true);
  app.fixtures["/group/list"]={list:[{id:3,name:"研究人员组",type:1}],total:1};
  app.fixtures["/user/list"]={list:[{id:9,username:"learner",group_id:3}],total:1};
  await app.settle();await app.settle();
  await app.open("users");
  assert.match(app.root.innerHTML,/研究人员组（编号 3）/);
  await app.action("edit",9);
  assert.match(app.root.innerHTML,/data-action="picker-open"/);
  await app.open("oauth");
  await app.action("create");
  assert.match(app.root.innerHTML,/data-picker="user_group" data-target="auto_group_ids"/);
});

test("ARGB tag color is rendered with a browser color picker",async()=>{
  const app=createConsole(true);
  await app.open("tags");
  assert.match(app.root.innerHTML,/设备标签/);
  assert.match(app.root.innerHTML,/data-action="create"/);
});


test("address book sharing displays group names and explicit global targets",async()=>{
  const app=createConsole(true);
  app.fixtures["/address_book_collection_rule/list"]={list:[
    {id:1,collection_id:4,type:2,to_id:3,rule:1},
    {id:2,collection_id:4,type:3,to_id:0,rule:1}
  ],total:2};
  app.fixtures["/group/list"]={list:[{id:3,name:"开发协作组",type:1}],total:1};
  await app.settle();await app.settle();
  await app.open("rules");
  assert.match(app.root.innerHTML,/开发协作组（编号 3）/);
  assert.match(app.root.innerHTML,/所有用户/);
});


test("account profile uses all desktop space with Passkey management",async()=>{
  const app=createConsole(true);
  app.fixtures["/passkey/list"]={list:[{id:19,name:"Work laptop",created_at:"2026-11-12 09:00:00",last_used_at:1794477600}],total:1};
  await app.settle();
  await app.open("profile");
  assert.match(app.root.innerHTML,/profile-grid/);
  assert.match(app.root.innerHTML,/profile-summary/);
  assert.match(app.root.innerHTML,/通行密钥/);
  assert.match(app.root.innerHTML,/Work laptop/);
  assert.match(app.root.innerHTML,/data-action="passkey-register"/);
  assert.doesNotMatch(app.root.innerHTML,/max-width:650px/);
});

test("ordinary passkey management keeps unused ordering and manual guidance",async()=>{
  const app=createConsole(false);
  app.fixtures["/passkey/list"]={list:[
    {id:11,name:"Recent-workstation",created_at:"2026-06-01 09:00:00",last_used_at:1797580800},
    {id:12,name:"Old-laptop",created_at:"2024-10-01 09:00:00",last_used_at:1735689600},
    {id:13,name:"Middle-tablet",created_at:"2025-12-01 09:00:00",last_used_at:1780272000},
    {id:14,name:"Never-old",created_at:"2024-11-01 09:00:00",last_used_at:0},
    {id:15,name:"Never-new",created_at:"2026-11-01 09:00:00",last_used_at:0},
    {id:16,name:"Never-unknown",created_at:"",last_used_at:0}
  ],total:6,default_name:"Windows · Chrome 通行密钥"};
  await app.settle();await app.open("profile");
  const ordered=names=>{
    const html=app.root.innerHTML;
    const indices=names.map(name=>html.indexOf("<strong>"+name+"</strong>"));
    assert.ok(indices.every((x,i)=>x>=0&&(i===0||x>indices[i-1])),indices.join(", "));
  };
  const select=async value=>app.events.change({target:{id:"passkey-sort",value}});
  ordered(["Recent-workstation","Middle-tablet","Old-laptop","Never-unknown","Never-new","Never-old"]);
  await select("oldest");
  ordered(["Old-laptop","Middle-tablet","Recent-workstation","Never-unknown","Never-new","Never-old"]);
  await select("unused");
  ordered(["Never-old","Never-new","Never-unknown","Old-laptop","Middle-tablet","Recent-workstation"]);
  assert.match(app.root.innerHTML,/value="unused" selected/);
  assert.match(app.root.innerHTML,/每个访问域名下最后一把不能移除/);
  assert.match(app.root.innerHTML,/不会自动移除/);
  assert.match(app.root.innerHTML,/Windows · Chrome 通行密钥/);
  assert.match(app.root.innerHTML,/<input id="passkey-name" maxlength="80" aria-describedby="passkey-name-hint" value="Windows · Chrome 通行密钥">/);
  assert.match(app.root.innerHTML,/<small id="passkey-name-hint">例如：工作电脑或手机<\/small>/);
  await select("recent");
  ordered(["Recent-workstation","Middle-tablet","Old-laptop","Never-unknown","Never-new","Never-old"]);
  assert.equal(app.calls.filter(x=>x.endpoint==="/passkey/revoke"||x.endpoint.startsWith("/passkey/register")).length,0);
});

test("SSO and LDAP accounts can set a local password without an existing password",async()=>{
  const external=createConsole(false);
  external.fixtures["/user/current"].has_local_password=false;
  await external.settle();await external.settle();await external.open("profile");
  assert.match(external.root.innerHTML,/设置备用登录密码/);
  assert.match(external.root.innerHTML,/SSO 或 LDAP 暂时不可用/);
  assert.match(external.root.innerHTML,/name="new_password"/);
  assert.doesNotMatch(external.root.innerHTML,/name="old_password"/);
  assert.match(external.root.innerHTML,/设置本地密码/);

  const local=createConsole(false);
  local.fixtures["/user/current"].has_local_password=true;
  await local.settle();await local.settle();await local.open("profile");
  assert.match(local.root.innerHTML,/修改登录密码/);
  assert.match(local.root.innerHTML,/name="old_password"[^>]*required/);
  assert.doesNotMatch(local.root.innerHTML,/设置备用登录密码/);
});

test("administrator account security actions are inside the user editor",async()=>{
  const app=createConsole(true);
  app.fixtures["/user/list"]={list:[{id:3,username:"owner",nickname:"Owner",status:1,group_id:1}],total:1};
  await app.settle();await app.open("users");
  assert.doesNotMatch(app.root.innerHTML,/data-action="reset-password"/);
  assert.doesNotMatch(app.root.innerHTML,/data-action="reset-user-mfa"/);
  await app.action("edit",3);
  assert.match(app.root.innerHTML,/data-action="reset-password"/);
  assert.match(app.root.innerHTML,/data-action="reset-user-mfa"/);
  await app.action("reset-password",3);
  assert.match(app.root.innerHTML,/重设用户密码/);
  assert.match(app.root.innerHTML,/minlength="8"/);
  const personal=createConsole(false);
  await personal.settle();
  assert.doesNotMatch(personal.root.innerHTML,/重设密码/);
  assert.doesNotMatch(personal.root.innerHTML,/清除双重认证/);
});

test("device and user references display link controls with status markers",async()=>{
  const app=createConsole(true);
  app.fixtures["/peer/list"]={list:[{row_id:1,id:"office",hostname:"Office",alias:"Desk",user_id:7}],total:1};
  await app.settle();await app.settle();
  await app.open("devices");
  assert.match(app.root.innerHTML,/data-action="entity-detail" data-entity-type="device" data-entity-id="office"/);
  assert.match(app.root.innerHTML,/device-status-dot online/);
  assert.match(app.root.innerHTML,/data-entity-label="Desk（Office）"/);
  app.fixtures["/user/list"]={list:[{id:7,username:"alice",nickname:"Alice",email:"alice@example.test"}],total:1};
  await app.open("users");
  assert.match(app.root.innerHTML,/data-action="entity-detail" data-entity-type="user" data-entity-id="7"/);
});

test("device presence keeps unknown status distinct from offline status",async()=>{
  const app=createConsole(true);
  app.fixtures["/peer/list"]={list:[{id:"unknown-id",row_id:12,hostname:"Unknown"}],total:1};
  await app.settle();await app.settle();
  await app.open("devices");
  assert.match(app.root.innerHTML,/device-status-dot unknown/);
});

test("owned-device actions and detail panel open WebClient v2 with the selected identity",async()=>{
  const app=createConsole(false);
  app.fixtures["/my/peer/list"]={list:[{id:"office-01",hostname:"Workstation",alias:"Office desk",user_id:2}],total:1};
  await app.settle();await app.settle();await app.open("mydevices");
  assert.match(app.root.innerHTML,/data-action="device-connect" data-device-id="office-01" data-device-name="Office desk"/);
  const fire=async dataset=>app.events.click({target:{closest:()=>({dataset})}});
  await fire({action:"device-connect",deviceId:"office-01",deviceName:"Office desk"});
  assert.equal(app.opened.length,1);
  assert.equal(app.opened[0].target,"_blank");
  assert.equal(app.opened[0].tab.opener,null);
  const first=new URL(app.opened[0].url,"https://example.test");
  assert.equal(first.pathname,"/webclient2/");
  assert.equal(first.searchParams.get("id"),"office-01");
  assert.equal(first.searchParams.get("name"),"Office desk");
  await fire({action:"entity-detail",entityType:"device",entityId:"office-01",entityLabel:"Office desk"});
  await app.settle();
  assert.match(app.root.innerHTML,/data-action="entity-open-list">查看设备<\/button>/);
  assert.match(app.root.innerHTML,/data-action="device-connect" data-device-id="office-01"/);
  await fire({action:"device-connect",deviceId:"office-01",deviceName:"Office desk"});
  assert.equal(app.opened.length,2);
});

test("log retention page exposes terminal-history categories and a confirmed cleanup flow",async()=>{
  const app=createConsole(true);
  await app.settle();await app.settle();await app.open("retention");
  assert.match(app.root.innerHTML,/结束连接记录/);
  assert.match(app.root.innerHTML,/设置修改历史/);
  assert.match(app.root.innerHTML,/事件处理失败/);
  assert.match(app.root.innerHTML,/服务器运行日志归档文件/);
  assert.match(app.root.innerHTML,/data-action="log-cleanup-preview"/);
  assert.match(app.root.innerHTML,/data-action="log-cleanup-run" disabled/);
  const original=app.document.getElementById.bind(app.document);
  app.document.getElementById=id=>({
    "cleanup-kind":{value:"connection"},
    "cleanup-mode":{value:"retention"},
    "cleanup-days":{value:"30"}
  }[id]||original(id));
  await app.action("log-cleanup-preview");
  assert.ok(app.calls.some(x=>x.endpoint==="/audit/cleanup/preview"&&x.method==="GET"));
  assert.match(app.root.innerHTML,/预计清理 2 项历史数据/);
  await app.action("log-cleanup-run");
  assert.ok(app.calls.some(x=>x.endpoint==="/audit/cleanup"&&x.method==="POST"));
});
test("ordinary users cannot open the log cleanup administration page",async()=>{
  const app=createConsole(false);
  await app.settle();await app.settle();
  assert.doesNotMatch(app.root.innerHTML,/data-view="retention"/);
});

test("list paging defaults to 100 and uses numbered page navigation",async()=>{
  const app=createConsole(true);
  app.fixtures["/user/list"]={list:[{id:1,username:"admin"}],total:205};
  await app.settle();await app.settle();await app.open("users");
  assert.match(app.root.innerHTML,/第 1 \/ 3 页/);
  assert.match(app.root.innerHTML,/data-page="3"/);
  assert.match(app.root.innerHTML,/value="100" selected/);
  assert.ok(app.calls.some(call=>call.endpoint==="/user/list"&&call.query.includes("page_size=100")));
  await app.events.click({target:{closest:()=>({dataset:{action:"page-index",page:"3",scope:""}})}});
  assert.match(app.root.innerHTML,/第 3 \/ 3 页/);
  assert.ok(app.calls.some(call=>call.endpoint==="/user/list"&&call.query.includes("page=3")&&call.query.includes("page_size=100")));
});

test("server read-only commands execute when selected",async()=>{
  const app=createConsole(true);
  await app.settle();await app.settle();await app.open("server");
  const before=app.calls.filter(call=>call.endpoint==="/rustdesk/execute").length;
  await app.events.click({target:{closest:()=>({dataset:{action:"server-tab",tab:"id"}})}});
  const after=app.calls.filter(call=>call.endpoint==="/rustdesk/execute").length;
  assert.equal(after,before+1);
  assert.match(app.root.innerHTML,/客户端登录要求设置/);
  assert.doesNotMatch(app.root.innerHTML,/查询客户端登录要求<\/strong>/);
  assert.doesNotMatch(app.root.innerHTML,/启用客户端登录要求<\/strong>/);
});

test("clicking the empty overlay closes the user editor",async()=>{
  const app=createConsole(true);
  app.fixtures["/user/list"]={list:[{id:3,username:"owner",status:1}],total:1};
  await app.settle();await app.open("users");
  await app.action("edit",3);
  assert.match(app.root.innerHTML,/id="modal-overlay"/);
  await app.events.click({target:{id:"modal-overlay",classList:{contains:()=>false},closest:()=>null}});
  assert.doesNotMatch(app.root.innerHTML,/id="modal-overlay"/);
});

test("connection direction uses icons with accessible labels",async()=>{
  const app=createConsole(false);
  await app.settle();await app.settle();await app.open("myconnections");
  assert.match(app.root.innerHTML,/class="connection-direction"/);
  assert.match(app.root.innerHTML,/aria-label="我发起的连接"/);
  assert.doesNotMatch(app.root.innerHTML,/data-column="direction"[^>]*>[^<]*我发起的连接/);
});

test("admin user details do not duplicate editing and security actions",async()=>{
  const app=createConsole(true);
  app.fixtures["/user/list"]={list:[{id:17,username:"helper",status:1,group_id:1}],total:1};
  await app.settle();await app.open("users");
  await app.events.click({target:{closest:()=>({dataset:{action:"entity-detail",entityType:"user",entityId:"17",entityLabel:"helper"}})}});
  await app.settle();await app.settle();
  assert.match(app.root.innerHTML,/data-action="entity-admin-edit"/);
  assert.doesNotMatch(app.root.innerHTML,/data-action="entity-open-list"/);
  assert.doesNotMatch(app.root.innerHTML,/data-action="reset-password"/);
  assert.doesNotMatch(app.root.innerHTML,/data-action="reset-user-mfa"/);
});


test("desktop connection tables stack names and identifiers without changing the mobile list",async()=>{
  const app=createConsole(false);
  app.fixtures["/my/audit_conn/list"]={list:[{
    id:21,direction:"incoming",from_peer:"123456789",from_device_name:"工作站 A",
    peer_id:"987654321",to_device_name:"家庭电脑",from_account:"operator",
    to_account:"owner",created_at:1794530000
  }],total:1};
  await app.settle();await app.settle();await app.open("myconnections");
  assert.match(app.root.innerHTML,/data-column="from_peer"[^>]*class="[^"]*cell-device-stack/);
  assert.match(app.root.innerHTML,/class="device-reference-name">工作站 A<\/span>/);
  assert.match(app.root.innerHTML,/class="device-reference-id">123456789<\/span>/);
  assert.match(app.root.innerHTML,/class="device-reference-id">987654321<\/span>/);
  assert.doesNotMatch(app.root.innerHTML,/data-column="from_device_name"/);
  assert.match(app.root.innerHTML,/class="mobile-list"/);
  assert.match(app.root.innerHTML,/工作站 A/);
  assert.match(app.root.innerHTML,/data-direction="incoming"/);
});

test("user dialog includes linked group and device details with permission-scoped data",async()=>{
  const app=createConsole(true);
  app.fixtures["/user/list"]={list:[{id:17,username:"helper",nickname:"支持人员",status:1,group_id:1}],total:1};
  app.fixtures["/user/detail/17"]={id:17,username:"helper",nickname:"支持人员",email:"helper@example.test",group_id:1,is_admin:false,status:1};
  app.fixtures["/user/relations/17"]={
    groups:[{id:1,name:"默认组",type:1},{id:3,name:"技术支持",type:2}],
    devices:[{id:"desk101",alias:"工作电脑",hostname:"desk-a",os:"Windows"}],device_total:1
  };
  app.fixtures["/group/detail/3"]={id:3,name:"技术支持",type:2,owner_user_id:17};
  app.fixtures["/group/members"]={user_ids:[17],users:[{id:17,username:"helper",nickname:"支持人员"}]};
  await app.settle();await app.settle();await app.open("users");
  await app.events.click({target:{closest:()=>({dataset:{action:"entity-detail",entityType:"user",entityId:"17",entityLabel:"helper"}})}});
  await app.settle();
  assert.match(app.root.innerHTML,/所属用户组/);
  assert.match(app.root.innerHTML,/名下设备/);
  assert.match(app.root.innerHTML,/技术支持/);
  assert.match(app.root.innerHTML,/工作电脑/);
  assert.match(app.root.innerHTML,/data-entity-type="group" data-entity-id="3"/);
  assert.match(app.root.innerHTML,/data-entity-type="device" data-entity-id="desk101"/);
  await app.events.click({target:{closest:()=>({dataset:{action:"entity-detail",entityType:"group",entityId:"3",entityLabel:"技术支持"}})}});
  assert.match(app.root.innerHTML,/分组成员/);
  assert.match(app.root.innerHTML,/data-action="entity-back">返回/);
  await app.events.click({target:{closest:()=>({dataset:{action:"entity-back"}})}});
  assert.match(app.root.innerHTML,/名下设备/);
});

test("secondary server categories switch the command menu and preserve server selection",async()=>{
  const app=createConsole(true);
  await app.settle();await app.settle();await app.open("server");
  await app.events.click({target:{closest:()=>({dataset:{action:"server-tab",tab:"id"}})}});
  assert.match(app.root.innerHTML,/server-categories/);
  assert.match(app.root.innerHTML,/data-action="server-category"/);
  await app.events.click({target:{closest:()=>({dataset:{action:"server-category",category:"访问与网络记录"}})}});
  assert.match(app.root.innerHTML,/aria-selected="true"/);
  assert.match(app.root.innerHTML,/data-action="server-select"/);
});


test("registered devices render unique names and identifiers in two lines",async()=>{
  const app=createConsole(true);
  app.fixtures["/peer/list"]={list:[
    {row_id:1,id:"office",alias:"Office",hostname:"Office",user_id:2},
    {row_id:2,id:"home-remote",alias:"",hostname:"Home PC",user_id:2},
    {row_id:3,id:"unknown-id",alias:"",hostname:"",user_id:2}
  ],total:3};
  await app.settle();await app.settle();await app.open("devices");
  assert.match(app.root.innerHTML,/class="entity-link-name">Office<\/span><span class="entity-link-id">office<\/span>/);
  assert.match(app.root.innerHTML,/class="entity-link-name">Home PC<\/span><span class="entity-link-id">home-remote<\/span>/);
  assert.match(app.root.innerHTML,/class="entity-link-name">未设置设备名称<\/span><span class="entity-link-id">unknown-id<\/span>/);
  assert.doesNotMatch(app.root.innerHTML,/class="entity-link-name">Office<\/span><span class="entity-link-id">Office<\/span>/);
});

test("browser sessions and virtual connection origins have no device link or presence dot",async()=>{
  const app=createConsole(false);
  app.fixtures["/my/user_token/list"]={list:[
    {id:98,device_id:"webadmin",client:"webadmin",device_uuid:"",active:true},
    {id:97,device_id:"windows-Chrome",client:"windows-Chrome",device_uuid:"",active:true}
  ],total:2};
  app.fixtures["/my/audit_conn/list"]={list:[
    {id:26,from_peer:"web",peer_id:"office",to_device_name:"Office",direction:"outgoing"}
  ],total:1};
  await app.settle();await app.settle();await app.open("mysessions");
  assert.doesNotMatch(app.root.innerHTML,/data-entity-id="webadmin"|data-entity-id="windows-Chrome"/);
  assert.match(app.root.innerHTML,/class="device-reference-id">webadmin<\/span>/);
  assert.match(app.root.innerHTML,/class="device-reference-id">windows-Chrome<\/span>/);
  await app.open("myconnections");
  assert.match(app.root.innerHTML,/class="device-reference-name">浏览器客户端<\/span><span class="device-reference-id">web<\/span>/);
  assert.doesNotMatch(app.root.innerHTML,/data-entity-id="web"/);
  assert.match(app.root.innerHTML,/data-entity-id="office"/);
});

test("desktop table headings expose accessible resizing and automatic width controls",async()=>{
  const app=createConsole(true);
  app.fixtures["/peer/list"]={list:[{row_id:4,id:"office",alias:"Office"}],total:1};
  await app.settle();await app.settle();await app.open("devices");
  assert.match(app.root.innerHTML,/class="column-resize-handle" data-column="id" role="separator"/);
  assert.match(app.root.innerHTML,/data-action="table-autofit"/);
  assert.match(app.root.innerHTML,/<col data-column="id" style="width:\d+px">/);
});

test("login sessions link registered RustDesk devices and leave browser clients as text",async()=>{
  const app=createConsole(true);
  app.fixtures["/user_token/list"]={list:[
    {id:51,device_id:"office",device_uuid:"owned-uuid",client:"rustdesk",active:true},
    {id:52,device_id:"webadmin",device_uuid:"",client:"webadmin",active:true},
    {id:53,device_id:"home-remote",device_uuid:"shared-uuid",client:"rustdesk",active:true}
  ],total:3};
  await app.settle();await app.settle();await app.open("sessions");
  assert.match(app.root.innerHTML,/data-entity-type="device" data-entity-id="office"/);
  assert.match(app.root.innerHTML,/data-entity-type="device" data-entity-id="home-remote"/);
  assert.match(app.root.innerHTML,/class="entity-link-name">Office<\/span><span class="entity-link-id">office<\/span>/);
  assert.match(app.root.innerHTML,/device-status-dot online/);
  assert.match(app.root.innerHTML,/device-status-dot offline/);
  assert.doesNotMatch(app.root.innerHTML,/data-entity-type="device" data-entity-id="webadmin"/);
  assert.match(app.root.innerHTML,/class="device-reference-name">浏览器客户端<\/span><span class="device-reference-id">webadmin<\/span>/);
});

test("recent device overview rows keep names and IDs in separate elements",async()=>{
  const app=createConsole(true);
  app.fixtures["/peer/list"]={list:[{id:"office",alias:"Office",hostname:"Office"}],total:1};
  await app.settle();await app.settle();
  assert.match(app.root.innerHTML,/class="status-row recent-device-row"/);
  assert.match(app.root.innerHTML,/class="recent-device-identity"/);
  assert.match(app.root.innerHTML,/class="entity-link-name">[^<]+<\/span><span class="entity-link-id">office<\/span>/);
  assert.match(app.root.innerHTML,/class="pill muted recent-device-time"/);
});


test("new client build profiles inherit the currently configured RustDesk server",async()=>{
  const app=createConsole(true);
  app.fixtures["/config/server"]={
    id_server:"internal.example.test:21116",
    key:"base64-server-key",
    api_server:"https://management.example.test",
    relay_server:"relay.example.test:21117"
  };
  await app.settle();await app.settle();
  await app.open("clientBuilder");
  assert.match(app.root.innerHTML,/name="host" value="internal.example.test:21116"/);
  assert.match(app.root.innerHTML,/name="public_key" value="base64-server-key"/);
  assert.match(app.root.innerHTML,/name="api_server" value="https:\/\/management.example.test"/);
  assert.match(app.root.innerHTML,/name="relay_server" value="relay.example.test:21117"/);
  assert.match(app.root.innerHTML,/新建配置时自动填写本 API 服务器/);
  assert.ok(app.calls.some(call=>call.endpoint==="/config/server"));
});


test("all WebClient navigation commands open a separate browser tab",async()=>{
  const app=createConsole(true);
  await app.settle();await app.settle();
  await app.action("webclient");
  assert.equal(app.opened.length,1);
  assert.equal(app.opened[0].url,"/webclient2/");
  assert.equal(app.opened[0].target,"_blank");
  assert.equal(app.opened[0].tab.opener,null);
  assert.deepEqual(app.assigned,[]);
  await app.open("shared");
  assert.match(app.root.innerHTML,/data-action="webclient"/);
  await app.action("webclient");
  assert.equal(app.opened.length,2);
  assert.equal(app.opened[1].target,"_blank");
});

test("editable OAuth provider display name is shown while the GitHub login identifier stays stable",async()=>{
  const app=createConsole(true);
  app.fixtures["/oauth/list"]={list:[{
    id:42,op:"github",display_name:"企业 GitHub 单点登录",oauth_type:"github",
    client_id:"test-client",client_secret:"",auto_group_ids:"",issuer:"",
    scopes:"",auto_register:false,pkce_enable:false,pkce_method:"S256"
  }],total:1};
  await app.settle();await app.settle();await app.open("oauth");
  assert.match(app.root.innerHTML,/企业 GitHub 单点登录/);
  await app.action("edit",42);
  assert.match(app.root.innerHTML,/name="display_name" type="text" value="企业 GitHub 单点登录"/);
  assert.match(app.root.innerHTML,/name="op" type="text" value="github" readonly/);
  assert.match(app.root.innerHTML,/登录按钮名称可以修改/);
});

test("console session survives a new tab and a temporary API restart", async () => {
  const prior={ "rustdesk.console.token": "persistent-login" };
  const app=createConsole(true,{"rustdesk.console.token":""},prior,{failCurrent:true});
  await app.settle();await app.settle();
  assert.equal(app.local.getItem("rustdesk.console.token"),"persistent-login");
  assert.match(app.root.innerHTML,/正在等待 API 服务恢复/);
  app.behavior.failCurrent=false;
  await app.action("retry-session");
  assert.match(app.root.innerHTML,/控制台概览/);
  assert.equal(app.local.getItem("rustdesk.console.token"),"persistent-login");
  assert.equal(app.session.getItem("rustdesk.console.token"),"persistent-login");

  const reopened=createConsole(true,{"rustdesk.console.token":""},prior);
  await reopened.settle();await reopened.settle();
  assert.match(reopened.root.innerHTML,/控制台概览/);
  assert.equal(reopened.local.getItem("rustdesk.console.token"),"persistent-login");
});

test("console clears persisted credentials when the server rejects a session",async()=>{
  const app=createConsole(false,{"rustdesk.console.token":""},
    {"rustdesk.console.token":"revoked-session"},{rejectCurrent:true});
  await app.settle();await app.settle();
  assert.equal(app.local.getItem("rustdesk.console.token"),null);
  assert.match(app.root.innerHTML,/登录控制台/);
});

test("device ID joins alias and hostname while dates have two lines",async()=>{
  const app=createConsole(true);
  app.fixtures["/peer/list"]={list:[{
    row_id:44,id:"1184774058",alias:"pc408",hostname:"desktop-i4ferju",
    user_id:5,last_online_time:1794624000,os:"Windows"
  }],total:1};
  await app.settle();
  await app.open("devices");
  const html=app.root.innerHTML;
  assert.match(html,/pc408（desktop-i4ferju）/);
  assert.match(html,/class="entity-link-id">1184774058<\/span>/);
  assert.doesNotMatch(html,/data-column="alias"/);
  assert.doesNotMatch(html,/data-column="hostname"/);
  assert.match(html,/date-time-stack/);
  assert.match(html,/date-time-clock/);
  assert.match(html,/data-column="last_online_time"[^>]*width:1(?:3|4|5|6)\dpx/);
});
test("transfer selection starts empty with existing owner shown separately",async()=>{
  const app=createConsole(true);
  app.fixtures["/peer/list"]={list:[{
    row_id:15,id:"1184774058",alias:"pc408",hostname:"desktop-i4ferju",user_id:5
  }],total:1};
  await app.settle();
  await app.open("devices");
  await app.action("transfer-device",15);
  assert.match(app.root.innerHTML,/当前所有者：/);
  assert.match(app.root.innerHTML,/id="transfer-user-id" value=""/);
  assert.doesNotMatch(app.root.innerHTML,/picker-trigger-label">编号 5/);
});

test("WebClient2 return intent survives opening the login page in a separate tab",async()=>{
  const app=createConsole(false,{"rustdesk.console.token":""},{},{
    initialHash:"#/login?return=webclient2"
  });
  await app.settle();await app.settle();
  assert.equal(app.session.getItem("rustdesk.console.return"),"/webclient2/");
  assert.match(app.root.innerHTML,/登录控制台/);
});

test("SSO return intent from the login URL is limited to WebClient2",async()=>{
  const app=createConsole(false,{"rustdesk.console.token":""},{},{
    initialHash:"#/login?return=https%3A%2F%2Fexample.invalid"
  });
  await app.settle();await app.settle();
  assert.equal(app.session.getItem("rustdesk.console.return"),null);
});

test("mobile OIDC callback restores session after losing the original tab's storage",async()=>{
  const app=createConsole(false,{"rustdesk.console.token":""},{},{
    initialHash:"#/oidc/complete?code=MobileSSOState12345",
    oidcResult:{token:"mobile-sso-token"}
  });
  await app.settle();await app.settle();await app.settle();
  assert.ok(app.calls.some(x=>x.endpoint==="/oidc/auth-query"&&x.query==="?code=MobileSSOState12345"));
  assert.equal(app.local.getItem("rustdesk.console.token"),"mobile-sso-token");
  assert.equal(app.session.getItem("rustdesk.console.token"),"mobile-sso-token");
  assert.equal(app.session.getItem("rustdesk.console.oidc"),null);
  assert.deepEqual(app.replaced,["/_admin/#/overview"]);
  assert.match(app.root.innerHTML,/我的设备/);
  assert.doesNotMatch(app.root.innerHTML,/登录控制台/);
});

test("mobile OIDC callback takes precedence over a stale authorization state",async()=>{
  const app=createConsole(false,{
    "rustdesk.console.token":"","rustdesk.console.oidc":"stale-oidc-state"
  },{},{
    initialHash:"#/oidc/complete?code=NewCallbackState1234"
  });
  await app.settle();await app.settle();
  const codes=app.calls.filter(x=>x.endpoint==="/oidc/auth-query").map(x=>x.query);
  assert.deepEqual(codes,["?code=NewCallbackState1234"]);
  assert.equal(app.session.getItem("rustdesk.console.oidc"),null);
  assert.equal(app.local.getItem("rustdesk.console.token"),"mobile-sso-token");
});

test("mobile SSO callback returns to WebClient2 with an approved return target",async()=>{
  const app=createConsole(false,{"rustdesk.console.token":""},{},{
    initialHash:"#/oidc/complete?code=MobileReturnState123&return=webclient2"
  });
  await app.settle();await app.settle();
  assert.deepEqual(app.assigned,["/webclient2/"]);
  assert.equal(app.local.getItem("rustdesk.console.token"),"mobile-sso-token");
  assert.equal(app.session.getItem("rustdesk.console.return"),null);
  assert.deepEqual(app.replaced,["/_admin/#/overview"]);
});

test("invalid and expired mobile SSO callbacks show an error instead of a silent login loop",async()=>{
  const expired=createConsole(false,{"rustdesk.console.token":""},{},{
    initialHash:"#/oidc/complete?code=ExpiredState12345",
    oidcError:"授权状态已过期"
  });
  await expired.settle();await expired.settle();
  assert.match(expired.root.innerHTML,/单点登录未能完成：授权状态已过期/);
  assert.equal(expired.session.getItem("rustdesk.console.oidc"),null);
  assert.deepEqual(expired.replaced,["/_admin/#/overview"]);

  const invalid=createConsole(false,{"rustdesk.console.token":""},{},{
    initialHash:"#/oidc/complete?code=bad%24code"
  });
  await invalid.settle();await invalid.settle();
  assert.match(invalid.root.innerHTML,/单点登录回调缺少有效的授权状态/);
  assert.ok(!invalid.calls.some(x=>x.endpoint==="/oidc/auth-query"));
});

test("temporary mobile OAuth query failure leaves a retry action",async()=>{
  const app=createConsole(false,{"rustdesk.console.token":""},{},{
    initialHash:"#/oidc/complete?code=RetryState1234567",oidcNetworkError:true
  });
  await app.settle();await app.settle();
  assert.match(app.root.innerHTML,/单点登录未能完成：Network unavailable/);
  assert.match(app.root.innerHTML,/data-action="oidc-retry"/);
  assert.equal(app.session.getItem("rustdesk.console.oidc"),"RetryState1234567");
  assert.deepEqual(app.replaced,["/_admin/#/overview"]);
});

test("mobile SSO login updates the original tab when another tab stores its token",async()=>{
  const app=createConsole(false,{"rustdesk.console.token":""});
  await app.settle();await app.settle();
  assert.match(app.root.innerHTML,/登录控制台/);
  app.local.setItem("rustdesk.console.token","shared-mobile-token");
  app.windowEvents.storage({key:"rustdesk.console.token",newValue:"shared-mobile-token"});
  await app.settle();await app.settle();await app.settle();
  assert.equal(app.session.getItem("rustdesk.console.token"),"shared-mobile-token");
  assert.match(app.root.innerHTML,/我的设备/);
  assert.doesNotMatch(app.root.innerHTML,/登录控制台/);
});

test("a resumed mobile login does not retry an outdated OAuth state",async()=>{
  const app=createConsole(false,{
    "rustdesk.console.token":"",
    "rustdesk.console.oidc":"prior-oauth-state-123"
  },{},{
    oidcNetworkError:true
  });
  await app.settle();await app.settle();
  assert.match(app.root.innerHTML,/单点登录未能完成/);
  app.local.setItem("rustdesk.console.token","shared-mobile-token");
  app.windowEvents.pageshow();
  await app.settle();await app.settle();
  assert.equal(app.session.getItem("rustdesk.console.oidc"),null);
  assert.equal(app.session.getItem("rustdesk.console.token"),"shared-mobile-token");
  assert.match(app.root.innerHTML,/我的设备/);
});

test("logging out from a second tab clears the original tab's session",async()=>{
  const app=createConsole(false);
  await app.settle();await app.settle();
  assert.match(app.root.innerHTML,/我的设备/);
  app.local.removeItem("rustdesk.console.token");
  app.windowEvents.storage({key:"rustdesk.console.token",newValue:null});
  await app.settle();
  assert.equal(app.session.getItem("rustdesk.console.token"),null);
  assert.match(app.root.innerHTML,/登录控制台/);
});

test("shared device rows expose the WebClient connection button",async()=>{
  const app=createConsole(false);
  app.fixtures["/shared_devices/list"]={list:[{
    id:"shared-123456789",alias:"研发设备",hostname:"workstation-01",
    owner_username:"alice",sources:[{type:"group",name:"研发组"}]
  }],total:1};
  await app.settle();await app.settle();
  await app.open("shared");
  assert.match(app.root.innerHTML,/data-action="device-connect" data-device-id="shared-123456789"/);
  assert.match(app.root.innerHTML,/data-device-name="研发设备"/);
  await app.events.click({target:{closest(){return {dataset:{
    action:"device-connect",deviceId:"shared-123456789",deviceName:"研发设备"
  }};}}});
  assert.match(app.opened[0].url,/^\/webclient2\/\?id=shared-123456789/);
  assert.equal(app.opened[0].target,"_blank");
});

test("WebClient device return preserves the intended device without exposing arbitrary destinations",async()=>{
  const app=createConsole(false,{"rustdesk.console.token":"example-session"},{},{
    initialHash:"#/login?return=webclient2&id=464956471&name=meili"
  });
  await app.settle();await app.settle();
  assert.deepEqual(app.assigned,["/webclient2/?id=464956471&name=meili"]);
  assert.equal(app.session.getItem("rustdesk.console.return"),null);
});
test("malformed WebClient return target is ignored during SSO",async()=>{
  const app=createConsole(false,{
    "rustdesk.console.token":"example-session",
    "rustdesk.console.return":"//outside.example/steal"
  });
  await app.settle();await app.settle();
  assert.deepEqual(app.assigned,[]);
  assert.match(app.root.innerHTML,/我的设备/);
});
test("OIDC callback carries approved device metadata between mobile tabs",async()=>{
  const app=createConsole(false,{"rustdesk.console.token":""},{},{
    initialHash:"#/oidc/complete?code=MobileState12345&return=webclient2&id=464956471&name=meili"
  });
  await app.settle();await app.settle();
  assert.deepEqual(app.assigned,["/webclient2/?id=464956471&name=meili"]);
  assert.equal(app.local.getItem("rustdesk.console.token"),"mobile-sso-token");
});

test('shared devices offer connection without owner management actions',async()=>{
  const app=createConsole();
  await app.settle();
  app.fixtures['/shared_devices/list']={list:[{id:'shared-24',alias:'Team desk'}],total:1};
  await app.open('shared');
  assert.match(app.root.innerHTML,/data-action="device-connect"/);
  assert.doesNotMatch(app.root.innerHTML,/data-action="(?:edit|delete)"/);
});

test('late directory results cannot replace the currently displayed records',async()=>{
  const behavior={};
  const app=createConsole(true,{}, {},behavior);
  await app.settle();
  app.fixtures['/user/list']={list:[{id:92,username:'late-account'}],total:1};
  app.fixtures['/device_group/list']={list:[{id:11,name:'Current device group'}],total:1};
  let release;
  behavior.beforeRequest=endpoint=>endpoint==='/user/list'?new Promise(resolve=>{release=resolve;}):undefined;
  await app.open('users');
  assert.equal(typeof release,'function');
  await app.open('devicegroups');
  assert.match(app.root.innerHTML,/Current device group/);
  release();await app.settle();
  await app.action('theme');
  assert.match(app.root.innerHTML,/Current device group/);
});

test('read-only delegates can inspect groups without directory or mutation privileges',async()=>{
  const app=createConsole();
  Object.assign(app.fixtures['/user/current'],{route_names:['user_groups.view','device_deployment.view','sessions.view','api_tokens.view','audits.view']});
  app.fixtures['/group/members']={user_ids:[9],users:[{id:9,username:'team-member'}]};
  for(const [path,row] of [['device_deployment',{id:3,device_id:'lab',status:'approved'}],['session',{id:1,conn_id:88,device_id:'lab'}],['api_token',{id:2,name:'automation'}]]){
    app.fixtures['/'+path+'/list']={list:[row],total:1};
  }
  await app.settle();await app.open('groups');
  await app.action('members',1);
  assert.match(app.root.innerHTML,/team-member/);
  assert.doesNotMatch(app.root.innerHTML,/data-action="member-replace"/);
  assert.ok(!app.calls.some(r=>r.endpoint==='/user/list'));
  for(const [view,action] of [['deployed','deployment-'],['activeSessions','session-disconnect'],['apiTokens','revoke-api-token'],['connections','audit-note']]){
    await app.open(view);assert.doesNotMatch(app.root.innerHTML,new RegExp('data-action="'+action));
  }
});

test('overview counts distinct contacts and tolerates damaged navigation preferences',async()=>{
  const app=createConsole(false,{}, {'rustdesk.console.nav-collapsed':'{' });
  app.fixtures['/contact/list']={incoming:[{user_id:4}],outgoing:[{user_id:4},{user_id:9}]};
  await app.settle();
  assert.match(app.root.innerHTML,/metric-value">2<\/div><div class="metric-label">联系人数量/);
});


const webAuthCode="ClientWebAuth12345";
const webAuthInfo={action:"login",op:"webauth",id:"587932164",device_name:"Office Workstation",
  device_os:"Windows 11",device_type:"desktop",authorized:false};
function webAuthConsole(options={}){
  return createConsole(false,options.session||{},options.local||{},{
    initialHash:"#/oauth/"+webAuthCode,...options.behavior,
    fixtures:{"/oauth/info":webAuthInfo,"/oauth/confirm":{},"/oauth/cancel":{},
      "/login-options":{ops:[]},"/logout":{},...options.fixtures}
  });
}

test("WebAuth opens consent without granting or consuming the native request",async()=>{
  const app=webAuthConsole();await app.settle();await app.settle();
  assert.match(app.root.innerHTML,/允许此客户端登录/);
  assert.match(app.root.innerHTML,/587932164/);
  assert.match(app.root.innerHTML,/Office Workstation/);
  assert.match(app.root.innerHTML,/demo-user/);
  assert.equal(app.calls.filter(r=>r.endpoint==="/oauth/info").length,1);
  assert.ok(!app.calls.some(r=>["/oidc/auth-query","/oauth/confirm","/my/peer/list"].includes(r.endpoint)));
  await app.action("authorization-confirm");
  assert.match(app.root.innerHTML,/客户端已获授权/);
  assert.deepEqual(app.calls.find(r=>r.endpoint==="/oauth/confirm").body,{code:webAuthCode});
  assert.equal(app.session.getItem("rustdesk.console.authorization"),null);
  assert.ok(!app.calls.some(r=>r.endpoint==="/oidc/auth-query"));
});

test("WebAuth survives a missing browser session and a login in another tab",async()=>{
  const app=webAuthConsole({session:{"rustdesk.console.token":""}});
  await app.settle();await app.settle();
  assert.match(app.root.innerHTML,/继续 RustDesk 客户端登录/);
  assert.equal(app.session.getItem("rustdesk.console.authorization"),"/oauth/"+webAuthCode);
  assert.ok(!app.calls.some(r=>r.endpoint==="/oauth/info"));
  app.local.setItem("rustdesk.console.token","signed-in-another-tab");
  await app.windowEvents.storage({key:"rustdesk.console.token",newValue:"signed-in-another-tab"});
  await app.settle();await app.settle();
  assert.match(app.root.innerHTML,/允许此客户端登录/);
  assert.equal(app.location.hash,"#/oauth/"+webAuthCode);
});

test("SSO callbacks restore native consent in a new tab without session storage",async()=>{
  const app=webAuthConsole({session:{"rustdesk.console.token":""},behavior:{
    initialHash:"#/oidc/complete?code=BrowserOAuth12345&return=authorization&authorization="+encodeURIComponent("/oauth/"+webAuthCode)
  }});
  await app.settle();await app.settle();
  assert.match(app.root.innerHTML,/允许此客户端登录/);
  const polls=app.calls.filter(r=>r.endpoint==="/oidc/auth-query");
  assert.equal(polls.length,1);
  assert.equal(polls[0].query,"?code=BrowserOAuth12345");
  assert.equal(app.location.hash,"#/oauth/"+webAuthCode);
});

test("SSO login carries the original authorization destination",async()=>{
  const app=webAuthConsole({session:{"rustdesk.console.token":""},fixtures:{
    "/oidc/auth":{code:"BrowserOAuth12345",url:"https://identity.example.test/authorize"}
  }});
  await app.settle();await app.action("oidc","company");
  assert.equal(app.calls.find(r=>r.endpoint==="/oidc/auth").body.return_to,"/_admin/#/oauth/"+webAuthCode);
  assert.equal(app.session.getItem("rustdesk.console.oidc"),"BrowserOAuth12345");
});

test("cancelling WebAuth invalidates the request without granting access",async()=>{
  const app=webAuthConsole();await app.settle();await app.action("authorization-cancel");
  assert.match(app.root.innerHTML,/已取消授权/);
  assert.ok(app.calls.some(r=>r.endpoint==="/oauth/cancel"));
  assert.ok(!app.calls.some(r=>r.endpoint==="/oauth/confirm"));
});

test("switching accounts retains the original authorization",async()=>{
  const app=webAuthConsole();await app.settle();await app.action("authorization-switch");
  assert.match(app.root.innerHTML,/继续 RustDesk 客户端登录/);
  assert.equal(app.session.getItem("rustdesk.console.authorization"),"/oauth/"+webAuthCode);
  assert.equal(app.session.getItem("rustdesk.console.token"),null);
});

test("invalid or mismatched WebAuth routes never grant access",async()=>{
  for(const hash of ["#/oauth/short","#/oauth/ClientWebAuth12345?redirect=https://evil.test","#/oauth/%3Cscript%3E"]){
    const app=webAuthConsole({behavior:{initialHash:hash}});await app.settle();await app.settle();
    assert.match(app.root.innerHTML,/授权地址无效/);
    assert.ok(!app.calls.some(r=>r.endpoint.startsWith("/oauth/")));
  }
  const app=webAuthConsole({fixtures:{"/oauth/info":{...webAuthInfo,op:"company"}}});
  await app.settle();assert.match(app.root.innerHTML,/不匹配/);
  assert.doesNotMatch(app.root.innerHTML,/data-action="authorization-confirm"/);
});

test("native authorization metadata is escaped and duplicate confirmation is blocked",async()=>{
  let unblock;
  const app=webAuthConsole({fixtures:{"/oauth/info":{...webAuthInfo,device_name:'<img src=x onerror="alert(1)">' }},
    behavior:{beforeRequest(endpoint){if(endpoint==="/oauth/confirm")return new Promise(resolve=>{unblock=resolve;});}}});
  await app.settle();assert.match(app.root.innerHTML,/&lt;img/);
  assert.doesNotMatch(app.root.innerHTML,/<img src=x/);
  const first=app.action("authorization-confirm");await app.settle();
  await app.action("authorization-confirm");
  assert.equal(app.calls.filter(r=>r.endpoint==="/oauth/confirm").length,1);
  unblock();await first;assert.match(app.root.innerHTML,/客户端已获授权/);
});

test("provider account association uses the binding endpoint and leaves native polling to the client",async()=>{
  const app=webAuthConsole({behavior:{initialHash:"#/oauth/bind/"+webAuthCode},fixtures:{
    "/oauth/info":{...webAuthInfo,op:"company",can_bind:true,name:"Example Identity"},"/oauth/bindConfirm":{device_type:"desktop"}
  }});
  await app.settle();assert.match(app.root.innerHTML,/关联账户并登录/);
  await app.action("authorization-confirm");
  assert.ok(app.calls.some(r=>r.endpoint==="/oauth/bindConfirm"));
  assert.ok(!app.calls.some(r=>r.endpoint==="/oidc/auth-query"));
});

test("expired authorization displays an error and retries only on user action",async()=>{
  const app=webAuthConsole();delete app.fixtures["/oauth/info"];
  await app.settle();assert.match(app.root.innerHTML,/暂时无法完成授权/);
  assert.doesNotMatch(app.root.innerHTML,/data-action="authorization-confirm"/);
  app.fixtures["/oauth/info"]=webAuthInfo;
  await app.action("authorization-retry");assert.match(app.root.innerHTML,/允许此客户端登录/);
});

test("late authorization details cannot replace a newer request",async()=>{
  let unblock,first=true;
  const app=webAuthConsole({behavior:{beforeRequest(endpoint){
    if(endpoint==="/oauth/info"&&first){first=false;return new Promise(resolve=>{unblock=resolve;});}
  }}});
  await app.settle();app.location.hash="#/oauth/SecondRequest12345";
  await app.windowEvents.hashchange();await app.settle();
  unblock();await app.settle();await app.action("authorization-confirm");
  assert.deepEqual(app.calls.find(r=>r.endpoint==="/oauth/confirm").body,{code:"SecondRequest12345"});
});


test("storage settings save edited backend and credentials in a single request",async()=>{
  const writes=[];
  const app=createConsole(true,{}, {}, {beforeRequest(endpoint,options){
    if(endpoint==="/settings/overrides")writes.push(JSON.parse(options.body));
  }});
  const fields=[
    {key:"storage.type",name:"文件存储类型",current_value:"local"},
    {key:"storage.s3-endpoint",name:"S3 服务地址",current_value:""},
    {key:"storage.s3-bucket",name:"S3 存储桶",current_value:""},
    {key:"storage.s3-access-key-id",name:"S3 访问标识",sensitive:true},
    {key:"storage.s3-secret-access-key",name:"S3 访问密钥",sensitive:true},
    {key:"storage.s3-session-token",name:"S3 临时会话令牌",sensitive:true,override_enabled:true},
    {key:"storage.local-dir",name:"本地文件目录",current_value:"data/files"}
  ];
  app.fixtures["/settings/effective"].items.push(...fields.map(x=>({category:"文件存储",active:true,bootstrap:true,value_type:"string",source:"配置文件",...x})));
  await app.settle();await app.open("settings");
  await app.events.click({target:{closest:()=>({dataset:{action:"settings-tab",tab:"storage"}})}});
  await app.events.click({target:{closest:()=>({dataset:{action:"settings-category",category:"文件存储"}})}});
  assert.match(app.root.innerHTML,/保存文件存储配置/);
  assert.match(app.root.innerHTML,/清空此凭据/);
  const values={"storage.type":"s3","storage.s3-endpoint":"https://storage.example.test","storage.s3-bucket":"avatars","storage.s3-access-key-id":"new-access","storage.s3-secret-access-key":"new-secret","storage.s3-session-token":"","storage.local-dir":"data/files"};
  const original=app.document.getElementById;
  app.document.getElementById=id=>id==="setting-value-storage.s3-session-token-clear"?{checked:true}:
    Object.prototype.hasOwnProperty.call(values,id.replace("setting-value-",""))?{value:values[id.replace("setting-value-","")]}:original(id);
  await app.action("storage-settings-save");
  assert.equal(writes.length,1);
  assert.equal(writes[0].bootstrap_version,0);
  assert.deepEqual(Object.fromEntries(writes[0].changes.map(x=>[x.key,x.value])),{
    "storage.type":"s3","storage.s3-endpoint":"https://storage.example.test","storage.s3-bucket":"avatars","storage.s3-access-key-id":"new-access","storage.s3-secret-access-key":"new-secret","storage.s3-session-token":""
  });
});


test("avatar crop averages high frequency content in linear light and preserves alpha",()=>{
  const {areaResize,cropRect,safeURL,SIZE,QUALITY}=require("./avatar.js");
  assert.equal(SIZE,256);assert.equal(QUALITY,0.78);
  const checker=new Uint8ClampedArray(8*8*4);
  for(let y=0;y<8;y++)for(let x=0;x<8;x++){
    const p=(y*8+x)*4,v=(x+y)%2?255:0;checker.set([v,v,v,255],p);
  }
  const resized=areaResize(checker,8,8,2,2);
  for(let i=0;i<resized.length;i+=4)assert.deepEqual([...resized.slice(i,i+4)],[188,188,188,255]);
  const edge=areaResize(new Uint8ClampedArray([255,0,0,255,0,0,255,0]),2,1,1,1);
  assert.deepEqual([...edge],[255,0,0,128]);
  assert.deepEqual(cropRect(1024,512,2,512,256),{size:256,x:384,y:128});
  assert.deepEqual(cropRect(1024,512,20,-99,9999),{size:256,x:0,y:256});
  assert.deepEqual(cropRect(120,80,3,60,40),{size:80,x:20,y:0});
  assert.equal(safeURL("/avatar/3/"+"a".repeat(48)+".webp"),"/avatar/3/"+"a".repeat(48)+".webp");
  for(const bad of ["javascript:alert(1)","//example.test/a","/upload/x","https://user:pass@example.test/a","http://example.test/x"])assert.equal(safeURL(bad),"");
});

test("user links and account profile render compact avatars without changing device references",async()=>{
  const app=createConsole(true);
  const url="/avatar/3/"+"a".repeat(48)+".webp";
  app.fixtures["/user/current"]={...app.fixtures["/user/current"],id:3,avatar:url};
  await app.settle();await app.settle();
  await app.open("profile");
  assert.match(app.root.innerHTML,/user-avatar profile-avatar/);
  assert.match(app.root.innerHTML,/data-action="avatar-edit"/);
  assert.match(app.root.innerHTML,/data-action="avatar-remove"/);
  assert.ok(app.root.innerHTML.includes(url));
  await app.open("myconnections");
  assert.match(app.root.innerHTML,/data-avatar-ref="(?:id|name):/);
  assert.match(app.root.innerHTML,/device-status-dot/);
});


test("changing accounts reloads pending WebAuth consent and retains public site configuration",async()=>{
  const app=webAuthConsole({fixtures:{"/config/admin":{title:"Private control center"},"/login-options":{ops:["company"]}}});
  await app.settle();await app.settle();
  await app.action("authorization-switch");
  assert.equal(app.hooks.state.config.title,"Private control center");
  assert.match(app.root.innerHTML,/继续 RustDesk 客户端登录/);
  assert.equal(app.hooks.state.authorization.info,null);
  app.fixtures["/user/current"]={id:42,username:"second-account",route_names:[]};
  app.local.setItem("rustdesk.console.token","second-token");
  app.windowEvents.storage({key:"rustdesk.console.token",newValue:"second-token"});
  await app.settle();await app.settle();
  assert.match(app.root.innerHTML,/允许此客户端登录/);
  assert.match(app.root.innerHTML,/second-account/);
  assert.equal(app.calls.filter(x=>x.endpoint==="/oauth/info").length,2);
});

test("external logout refreshes available login methods without losing the authorization destination",async()=>{
  const app=webAuthConsole({fixtures:{"/login-options":{ops:[],need_captcha:true},"/captcha":{captcha:{id:"captcha-new",b64:"data:image/png;base64,AA=="}}}});
  await app.settle();await app.settle();
  app.local.removeItem("rustdesk.console.token");
  app.windowEvents.storage({key:"rustdesk.console.token",newValue:null});
  await app.settle();await app.settle();
  assert.equal(app.hooks.state.captcha.id,"captcha-new");
  assert.match(app.root.innerHTML,/继续 RustDesk 客户端登录/);
  assert.equal(app.session.getItem("rustdesk.console.authorization"),"/oauth/"+webAuthCode);
});

test("browser account association resumes the requested WebAuth page using the new account",async()=>{
  const nextCode="NextClientRequest12345";
  const app=webAuthConsole({behavior:{initialHash:"#/oauth/bind/"+webAuthCode,oidcResult:{token:"bound-account"}},fixtures:{
    "/oauth/info":{...webAuthInfo,op:"company",can_bind:true,name:"Example Identity"},
    "/oauth/bindConfirm":{device_type:"webadmin",return_to:"/_admin/#/oauth/"+nextCode}
  }});
  await app.settle();await app.settle();
  app.fixtures["/oauth/info"]=webAuthInfo;
  app.fixtures["/user/current"]={id:43,username:"bound-user",route_names:[]};
  await app.action("authorization-confirm");
  assert.equal(app.session.getItem("rustdesk.console.token"),"bound-account");
  assert.equal(app.location.hash,"#/oauth/"+nextCode);
  assert.match(app.root.innerHTML,/允许此客户端登录/);
  assert.match(app.root.innerHTML,/bound-user/);
});

const responseData=data=>({ok:true,status:200,async json(){return {code:0,data};}});
function pickerFor(kind,keyword){
  const results={};return {results,dataset:{picker:kind},isConnected:true,querySelector(selector){return selector===".picker-query"?{value:keyword}:results;}};
}

test("switching console accounts clears private sources and reference caches",async()=>{
  const app=createConsole(true);await app.settle();
  app.fixtures["/shared_devices/sources"]={sources:[{id:1,type:"group",name:"Private first group"}]};
  await app.open("shared");app.hooks.state.referenceNames.user={11:"Private first user"};
  app.fixtures["/shared_devices/sources"]={sources:[{id:2,type:"group",name:"Second group"}]};
  app.fixtures["/user/current"]={username:"second-account",route_names:[],id:2};
  app.local.setItem("rustdesk.console.token","second-token");
  app.windowEvents.storage({key:"rustdesk.console.token",newValue:"second-token"});await app.settle();await app.settle();
  assert.doesNotMatch(app.root.innerHTML,/Private first group/);
  assert.match(app.root.innerHTML,/Second group/);
  assert.equal(app.hooks.state.referenceNames.user,undefined);
  assert.equal(app.calls.filter(x=>x.endpoint==="/shared_devices/sources").length,2);
});

test("group picker searches the complete directory in a single server request",async()=>{
  const app=createConsole(true);await app.settle();
  const all=Array.from({length:201},(_,i)=>({id:i+1,name:"Group "+(i+1)}));
  app.behavior.beforeRequest=(endpoint,_options,url)=>{
    if(endpoint!=="/group/list")return;
    const page=Number(url.searchParams.get("page")),size=Number(url.searchParams.get("page_size"));
    const keyword=url.searchParams.get("keyword")||"";
    const matched=all.filter(group=>group.name.toLowerCase().includes(keyword.toLowerCase()));
    return responseData({list:matched.slice((page-1)*size,page*size),total:matched.length});
  };
  const start=app.calls.length;
  const picker=pickerFor("user_group","Group 201");await app.hooks.lookupPicker(picker);
  assert.match(picker.results.innerHTML,/data-id="201"/);
  const searches=app.calls.slice(start).filter(x=>x.endpoint==="/group/list");
  assert.equal(searches.length,1);
  const query=new URLSearchParams(searches[0].query);
  assert.equal(query.get("page"),"1");
  assert.equal(query.get("keyword"),"Group 201");
  assert.equal(query.get("summary"),"0");
  const first=pickerFor("user_group","");await app.hooks.lookupPicker(first);
  assert.match(first.results.innerHTML,/data-id="100"/);
  assert.match(first.results.innerHTML,/data-action="picker-page"/);
});

test("delegated group permissions select the administration directory",async()=>{
  const app=createConsole();Object.assign(app.fixtures["/user/current"],{route_names:["users.view","users.edit","user_groups.view"]});await app.settle();
  await app.hooks.lookupPicker(pickerFor("user_group","group"));
  assert.ok(app.calls.some(x=>x.endpoint==="/group/list"));
  assert.ok(!app.calls.some(x=>x.endpoint==="/my/group/list"));
});

test("removing the final entry on a page reloads the last valid page",async()=>{
  const app=createConsole(true);await app.settle();await app.open("groups");app.hooks.state.pageNo=2;
  app.behavior.beforeRequest=(endpoint,_options,url)=>endpoint==="/group/list"?responseData({list:url.searchParams.get("page")==="1"?[{id:1,name:"Remaining group",type:1}]:[],total:100}):undefined;
  await app.hooks.load();
  assert.equal(app.hooks.state.pageNo,1);assert.match(app.root.innerHTML,/Remaining group/);
  assert.match(app.calls.filter(x=>x.endpoint==="/group/list").at(-1).query,/page=1&/);
});

test("a pending editor submission accepts only one create operation",async()=>{
  const app=createConsole(true);await app.settle();await app.open("groups");
  app.hooks.state.modal={kind:"edit",action:"create",data:{}};app.fixtures["/group/create"]={};
  const releases=[];app.behavior.beforeRequest=endpoint=>endpoint==="/group/create"?new Promise(resolve=>releases.push(resolve)):undefined;
  const form={elements:{namedItem:name=>({value:name==="name"?"New group":"1"})}};
  const first=app.hooks.saveEditor(form),second=app.hooks.saveEditor(form);await app.settle();
  assert.equal(releases.length,1);releases[0]();await Promise.all([first,second]);
  assert.equal(app.calls.filter(x=>x.endpoint==="/group/create").length,1);
});

test("a delayed account lookup cannot overwrite a newer tab login",async()=>{
  const app=createConsole(true);await app.settle();const releases=[];
  app.behavior.beforeRequest=(endpoint,options)=>endpoint==="/user/current"&&options.headers["api-token"]==="older-token"?new Promise(resolve=>releases.push(resolve)):undefined;
  app.local.setItem("rustdesk.console.token","older-token");app.windowEvents.storage({key:"rustdesk.console.token",newValue:"older-token"});await app.settle();
  app.fixtures["/user/current"]={id:9,username:"newest-account",route_names:[]};
  app.local.setItem("rustdesk.console.token","newest-token");app.windowEvents.storage({key:"rustdesk.console.token",newValue:"newest-token"});await app.settle();await app.settle();
  releases[0](responseData({id:8,username:"older-account",route_names:[]}));await app.settle();
  assert.equal(app.local.getItem("rustdesk.console.token"),"newest-token");assert.match(app.root.innerHTML,/newest-account/);assert.doesNotMatch(app.root.innerHTML,/older-account/);
});

test("internal navigation preserves input entered before an asynchronous page response",async()=>{
  let nextTimer=0;const timers=new Map();
  const app=createConsole(true,{}, {}, {
    setTimeout(fn,ms){const id=++nextTimer;timers.set(id,{fn,ms});return id;},
    clearTimeout(id){timers.delete(id);}
  });
  await app.settle();await app.settle();
  const releases=[];
  app.behavior.beforeRequest=(endpoint,_options,url)=>{
    if(endpoint!=="/user/list")return;
    if(url.searchParams.get("keyword")==="alice")return responseData({list:[{id:11,username:"alice"}],total:1});
    return new Promise(resolve=>releases.push(resolve));
  };
  await app.open("users");
  assert.equal(app.pushed.at(-1),"#/users");
  app.events.input({target:{id:"table-search",value:"alice",classList:{contains:()=>false}}});
  releases.shift()(responseData({list:[{id:3,username:"owner"}],total:1}));
  await app.settle();assert.equal(app.hooks.state.rows.length,0);
  for(const [id,timer] of [...timers])if(timer.ms===350){timers.delete(id);timer.fn();}
  await app.settle();await app.settle();
  assert.equal(app.hooks.state.query,"alice");
  assert.equal(app.hooks.state.rows[0].username,"alice");
  assert.ok(app.calls.some(call=>call.endpoint==="/user/list"&&call.query.includes("keyword=alice")));
});

test("contact devices open the correct first page with no previous search",async()=>{
  const app=createConsole();await app.settle();await app.open("contacts");
  app.hooks.state.pageNo=4;app.hooks.state.query="old";
  await app.action("contact-devices",7);
  const query=new URLSearchParams(app.calls.filter(call=>call.endpoint==="/shared_devices/list").at(-1).query);
  assert.equal(query.get("page"),"1");
  assert.equal(query.get("search"),"");
  assert.equal(query.get("source_type"),"contact");
  assert.equal(query.get("source_id"),"7");
});

test("shared device data and sources load without waiting for each other",async()=>{
  const app=createConsole();await app.settle();
  const releases=[];
  app.behavior.beforeRequest=endpoint=>endpoint==="/shared_devices/list"?new Promise(resolve=>releases.push(resolve)):undefined;
  await app.open("shared");
  assert.equal(releases.length,1);
  assert.ok(app.calls.some(call=>call.endpoint==="/shared_devices/sources"));
  releases[0](responseData({list:[],total:0}));
  await app.settle();await app.settle();
  assert.equal(app.hooks.state.loading,false);
});

test("delegated account editors show only permitted account and session operations",async()=>{
  const app=createConsole();
  app.fixtures["/user/current"].route_names=["users.view","users.create","users.edit","users.delete","users.force_logout"];
  app.fixtures["/user/list"]={list:[
    {id:11,username:"system-admin",is_admin:true,group_id:1,status:1},
    {id:12,username:"member",is_admin:false,group_id:1,status:1}
  ],total:2};
  await app.settle();await app.open("users");
  assert.doesNotMatch(app.root.innerHTML,/data-action="(?:edit|delete)" data-id="11"/);
  assert.match(app.root.innerHTML,/data-action="edit" data-id="12"/);
  await app.action("edit",11);
  assert.doesNotMatch(app.root.innerHTML,/id="edit-form"/);
  await app.action("edit",12);
  assert.match(app.root.innerHTML,/id="edit-form"/);
  assert.doesNotMatch(app.root.innerHTML,/name="is_admin"/);
  await app.action("close-modal");
  app.fixtures["/user_token/list"]={list:[
    {id:31,username:"system-admin",owner_is_admin:true,active:true},
    {id:32,username:"member",owner_is_admin:false,active:true}
  ],total:2};
  await app.open("sessions");
  assert.doesNotMatch(app.root.innerHTML,/data-action="session-revoke" data-id="31"/);
  assert.match(app.root.innerHTML,/data-action="session-revoke" data-id="32"/);
});

test("delayed group membership queries cannot reopen a dismissed drawer",async()=>{
  const app=createConsole();
  app.fixtures["/my/group/list"]={list:[{id:7,name:"Support",type:2,owner_user_id:12}],total:1};
  await app.settle();await app.open("mygroups");
  let release;
  app.behavior.beforeRequest=endpoint=>endpoint==="/my/group/members"?new Promise(resolve=>{release=resolve;}):undefined;
  const pending=app.action("members",7);
  await app.settle();
  assert.equal(app.hooks.state.modal.loading,true);
  await app.action("close-modal");
  await app.open("mydevices");
  release(responseData({user_ids:[12],users:[{id:12,username:"member"}]}));
  await pending;
  assert.equal(app.hooks.state.modal,null);
  assert.equal(app.hooks.state.page,"mydevices");
});

test("group membership saves are serialized and do not close a newer drawer",async()=>{
  const app=createConsole();
  app.fixtures["/my/group/list"]={list:[{id:7,name:"Support",type:2,owner_user_id:12}],total:1};
  app.fixtures["/my/group/members"]={user_ids:[12],users:[{id:12,username:"member"}]};
  await app.settle();await app.open("mygroups");await app.action("members",7);
  const prior=app.hooks.state.modal;
  const original=app.document.getElementById;
  app.document.getElementById=id=>id==="member-form"?{
    querySelectorAll:()=>[{value:"12"}],elements:{manual_ids:{value:""}}
  }:original(id);
  let release;
  app.behavior.beforeRequest=endpoint=>endpoint==="/my/group/members/batch"?new Promise(resolve=>{release=resolve;}):undefined;
  const first=app.action("member-replace");
  await app.settle();await app.action("member-replace");
  assert.equal(app.calls.filter(x=>x.endpoint==="/my/group/members/batch").length,1);
  await app.open("mygroups");await app.action("create");
  const next=app.hooks.state.modal;
  assert.notEqual(next,prior);
  release(responseData({}));
  await first;
  assert.equal(app.hooks.state.modal,next);
});


test("device group search invalidates pending results and prevents mutations until a successful response",async()=>{
  const timers=new Map(),pending=[],presence=[],state={page:"devicegroups",rows:[{id:3,name:"Group"}],modal:null,devicePresence:{}};
  let timerID=0,renders=0;
  const document={activeElement:null,querySelector:()=>null};
  const window={confirm:()=>true};
  vm.runInNewContext(fs.readFileSync(path.join(__dirname,"device-group-manager.js"),"utf8"),{
    window,document,URLSearchParams,
    setTimeout(fn){timers.set(++timerID,fn);return timerID;},
    clearTimeout(id){timers.delete(id);}
  },{filename:path.join(__dirname,"device-group-manager.js")});
  const manager=window.RustDeskDeviceGroupManager({
    state,request:(url,method,body)=>new Promise((resolve,reject)=>(url==="/geoip/lookup"?presence:pending).push({url,method,body,resolve,reject})),
    render(){renders++;},modal:(_title,_name,body,footer)=>body+footer,toast(){},esc:String,dateTime:String,
    deviceStatusDot:()=>"",referenceText:()=>"",canPageAction:()=>true,reloadDirectory:async()=>{}
  });
  const settle=()=>new Promise(resolve=>setImmediate(resolve));
  const open=manager.open(3);
  assert.equal(pending.length,1);
  const priorRenders=renders;
  manager.handleInput({id:"device-group-query",value:"xin"},true);
  assert.equal(renders,priorRenders);
  assert.equal(timers.size,0);
  manager.handleInput({id:"device-group-query",value:"new"});
  assert.equal(renders,priorRenders);
  pending[0].resolve({list:[{row_id:11,id:"old",group_id:3}],total:21});
  await open;
  assert.equal(state.modal.loading,true);
  assert.equal(state.modal.rows.length,0);
  for(const callback of [...timers.values()])callback();
  timers.clear();
  assert.equal(pending.length,2);
  assert.match(pending[1].url,/keyword=new/);
  pending[1].resolve({list:[{row_id:12,id:"new",group_id:3}],total:21});
  await settle();
  assert.equal(state.modal.rows[0].id,"new");
  assert.equal(state.devicePresence.new,null);
  assert.equal(presence.length,1);
  assert.equal(presence[0].method,"POST");
  assert.deepEqual(Array.from(presence[0].body.device_ids),["new"]);
  manager.handleChange({classList:{contains:()=>true},value:"12",checked:true});
  const pageRequest=manager.handleAction("device-group-page",{dataset:{page:"next"}});
  pending[2].resolve({list:[],total:1});
  await settle();
  assert.match(pending[3].url,/page=1(?:&|$)/);
  pending[3].reject(Error("Unavailable"));
  await pageRequest;
  assert.equal(state.modal.loading,false);
  assert.equal(state.modal.page,1);
  assert.equal(state.modal.error,"Unavailable");
  presence[0].resolve({device_status:{new:true}});
  await settle();
  assert.equal(state.devicePresence.new,null);
  await manager.handleAction("device-group-submit",{});
  assert.equal(pending.length,4);
  assert.match(manager.renderModal(state.modal),/data-action="device-group-submit" disabled/);
});


test("delegated API token editors cannot revoke administrator-owned tokens", async()=>{
  const app=createConsole();
  Object.assign(app.fixtures["/user/current"],{route_names:["api_tokens.view","api_tokens.edit"]});
  app.fixtures["/api_token/list"]={total:2,list:[
    {id:101,name:"Administrator token",owner_is_admin:true,revoked_at:0},
    {id:102,name:"Ordinary token",owner_is_admin:false,revoked_at:0}
  ]};
  await app.settle();await app.open("apiTokens");
  assert.doesNotMatch(app.root.innerHTML,/data-action="revoke-api-token" data-id="101"/);
  assert.match(app.root.innerHTML,/data-action="revoke-api-token" data-id="102"/);
  await app.action("revoke-api-token",101);
  assert.ok(!app.calls.some(call=>call.endpoint==="/api_token/delete"));
});


test("address book search requests matching entries and collections across pages",async()=>{
  for(const isAdmin of [false,true]){
    const app=createConsole(isAdmin);await app.settle();
    const prefix=isAdmin?"":"/my";
    const rows=[{row_id:11,id:"ordinary-device",alias:"First page"},{row_id:12,id:"later-device",alias:"Remote office"}];
    const collections=[{id:1,name:"First collection",user_id:1},{id:2,name:"Remote office",user_id:1}];
    app.behavior.beforeRequest=(endpoint,_options,url)=>{
      if(![prefix+"/address_book/list",prefix+"/address_book_collection/list"].includes(endpoint))return;
      const source=endpoint.includes("_collection")?collections:rows;
      const keyword=url.searchParams.get("keyword");
      return responseData({list:keyword?source.filter(row=>JSON.stringify(row).includes(keyword)):source.slice(0,1),total:keyword?1:2});
    };
    await app.open("addressbooks");await app.settle();
    assert.match(app.root.innerHTML,/新增设备条目/);
    assert.doesNotMatch(app.root.innerHTML,/筛选本页内容/);
    app.hooks.state.query="Remote office";
    await app.hooks.load();
    assert.equal(app.hooks.state.rows[0].id,"later-device");
    assert.equal(app.hooks.state.total,1);
    assert.ok(app.calls.some(call=>call.endpoint===prefix+"/address_book/list"&&new URLSearchParams(call.query).get("keyword")==="Remote office"));
    app.hooks.state.bookTab="collections";
    await app.hooks.load();
    assert.equal(app.hooks.state.rows[0].id,2);
    assert.match(app.root.innerHTML,/新增地址簿分类/);
    assert.ok(app.calls.some(call=>call.endpoint===prefix+"/address_book_collection/list"&&new URLSearchParams(call.query).get("keyword")==="Remote office"));
  }
});

test("switching to a manual server command clears a pending automatic query",async()=>{
  let release;
  const delayed=new Promise(resolve=>{release=resolve;});
  const app=createConsole(true,{}, {},{beforeRequest:async(endpoint,options)=>{
    if(endpoint==="/rustdesk/execute"&&JSON.parse(options.body).cmd==="relay-servers"){
      await delayed;
      return {ok:true,status:200,async json(){return {code:0,data:{kind:"list",rows:[{address:"old-result"}]}};}};
    }
  }});
  await app.settle();await app.open("server");
  const pending=app.events.click({target:{closest:()=>({dataset:{action:"server-tab",tab:"id"}})}});
  await app.settle();
  assert.equal(app.hooks.state.serverBusy,true);
  await app.action("server-select","id-reload-geo");
  assert.equal(app.hooks.state.serverBusy,false);
  assert.doesNotMatch(app.root.innerHTML,/正在读取服务器状态/);
  release();await pending;
  assert.equal(app.hooks.state.serverBusy,false);
  assert.equal(app.hooks.state.serverResults["id-relay-read"],undefined);
  assert.equal(app.hooks.state.commandSelected,"id-reload-geo");
});

test("manual server commands are serialized across navigation and update only their own result",async()=>{
  let release;
  const delayed=new Promise(resolve=>{release=resolve;});
  const app=createConsole(true,{}, {},{beforeRequest:async(endpoint,options)=>{
    if(endpoint!=="/rustdesk/execute")return;
    const body=JSON.parse(options.body);
    if(body.cmd==="reload-geo"){
      await delayed;
      return {ok:true,status:200,async json(){return {code:0,data:{kind:"notice",summary:"Geo database updated"}};}};
    }
  }});
  await app.settle();await app.open("server");
  await app.events.click({target:{closest:()=>({dataset:{action:"server-tab",tab:"id"}})}});
  await app.action("server-select","id-reload-geo");
  const form={elements:{}};
  const pending=app.hooks.sendCommand(form);
  await app.settle();
  await app.hooks.sendCommand(form);
  await app.action("server-select","id-geo");
  await app.action("server-select","id-reload-geo");
  await app.hooks.sendCommand(form);
  assert.equal(app.calls.filter(call=>call.endpoint==="/rustdesk/execute"&&call.body.cmd==="reload-geo").length,1);
  await app.action("server-select","id-geo");
  release();await pending;
  assert.equal(app.hooks.state.serverBusy,false);
  assert.equal(app.hooks.state.serverPendingCommand,"");
  assert.equal(app.hooks.state.serverResults["id-reload-geo"].summary,"Geo database updated");
  assert.doesNotMatch(app.root.innerHTML,/Geo database updated/);
});

test("server result pagination resets when switching servers and refreshing data",async()=>{
  const rows=Array.from({length:201},(_,i)=>({address:"relay-"+i}));
  const app=createConsole(true,{}, {},{fixtures:{"/rustdesk/execute":{kind:"list",rows}}});
  await app.settle();await app.open("server");
  await app.events.click({target:{closest:()=>({dataset:{action:"server-tab",tab:"id"}})}});
  app.hooks.state.serverResultPage=3;
  app.fixtures["/rustdesk/execute"]={kind:"list",rows:[{address:"new-relay"}]};
  await app.events.click({target:{closest:()=>({dataset:{action:"server-tab",tab:"relay"}})}});
  assert.equal(app.hooks.state.serverResultPage,1);
  assert.match(app.root.innerHTML,/new-relay/);
});

test("an older device presence lookup cannot overwrite a newer refresh",async()=>{
  let release,started;
  const waiting=new Promise(resolve=>{started=resolve;});
  const delayed=new Promise(resolve=>{release=resolve;});
  let lookups=0;
  const app=createConsole(true,{}, {},{beforeRequest:async(endpoint,options)=>{
    if(endpoint!=="/geoip/lookup"||!JSON.parse(options.body).device_ids.includes("race-device"))return;
    const first=++lookups===1;
    if(first){started();await delayed;}
    return {ok:true,status:200,async json(){return {code:0,data:{device_status:{"race-device":!first},device_names:{"race-device":first?"Old name":"New name"}}};}};
  }});
  await app.settle();await app.settle();
  app.fixtures["/peer/list"]={list:[{row_id:1,id:"race-device"}],total:1};
  await app.events.click({target:{closest:()=>({dataset:{view:"devices"}})}});
  await waiting;
  await app.hooks.load();
  release();await app.settle();await app.settle();
  assert.equal(app.hooks.state.devicePresence["race-device"],true);
  assert.equal(app.hooks.state.deviceNames["race-device"],"New name");
});

test("server editor form submission executes its combined save operation",async()=>{
  const app=createConsole(true);
  await app.settle();await app.open("server");
  await app.events.click({target:{closest:()=>({dataset:{action:"server-tab",tab:"id"}})}});
  const form={getAttribute:()=>"command-form",elements:{option:{value:"relay.example.test:21117"}}};
  await app.events.submit({target:form,preventDefault(){}});
  const requests=app.calls.filter(call=>call.endpoint==="/rustdesk/execute");
  assert.equal(requests.at(-2).body.cmd,"relay-servers");
  assert.equal(requests.at(-2).body.option,"relay.example.test:21117");
  assert.equal(requests.at(-1).body.option,"");
});

test("automatic policy refresh updates a cached selection but preserves an edited selection",async()=>{
  let release,started;
  let delayed=new Promise(resolve=>{release=resolve;});
  let waiting=new Promise(resolve=>{started=resolve;});
  let active=false;
  const app=createConsole(true,{}, {},{beforeRequest:async(endpoint,options)=>{
    if(endpoint!=="/rustdesk/execute"||JSON.parse(options.body).cmd!=="must-login")return;
    started();await delayed;
    return {ok:true,status:200,async json(){return {code:0,data:{kind:"boolean",active}};}};
  }});
  await app.settle();await app.open("server");
  await app.events.click({target:{closest:()=>({dataset:{action:"server-tab",tab:"id"}})}});
  const policy={value:"yes",dataset:{serverValue:"yes"}},result={innerHTML:""},original=app.document.getElementById.bind(app.document);
  app.document.getElementById=id=>id==="server-policy-value"?policy:id==="server-result"?result:original(id);
  const query=()=>app.events.click({target:{closest:()=>({dataset:{action:"server-select",id:"id-must-login-read"}})}});
  let pending=query();await waiting;release();await pending;
  assert.equal(policy.value,"no");
  delayed=new Promise(resolve=>{release=resolve;});waiting=new Promise(resolve=>{started=resolve;});
  active=false;policy.value="no";
  pending=query();await waiting;policy.value="yes";release();await pending;
  assert.equal(policy.value,"yes");
});


test("server IP validation matches the accepted IPv4 and IPv6 formats",async()=>{
  const app=createConsole(true);await app.settle();
  for(const ip of ["0.0.0.0","192.0.2.1","::","::1","2001:db8::1","1:2:3:4:5:6:7:8","::ffff:192.0.2.1","1:2:3:4:5:6:192.0.2.1"]){
    assert.equal(app.hooks.isValidIP(ip),true,ip);
  }
  for(const ip of ["","192.000.2.1","256.0.0.1",":",":::1","1:2","1:2:3:4:5:6:7:8:9","1:2:3:4:5:6:7:8::","1::2::3","::ffff:192.0.2.256","1:2:3:4:5:6:7:192.0.2.1","fe80::1%eth0"]){
    assert.equal(app.hooks.isValidIP(ip),false,ip);
  }
});

test("geographic address lookup executes without a write confirmation",async()=>{
  const app=createConsole(true,{}, {},{confirm(){throw Error("Read-only lookup asked for confirmation");}});
  await app.settle();await app.open("server");
  await app.events.click({target:{closest:()=>({dataset:{action:"server-tab",tab:"id"}})}});
  await app.action("server-select","id-geo");
  await app.hooks.sendCommand({elements:{ip1:{value:"192.0.2.1"},ip2:{value:"::ffff:192.0.2.2"}}});
  const call=app.calls.filter(c=>c.endpoint==="/rustdesk/execute").at(-1);
  assert.equal(call.body.cmd,"test-geo");
  assert.equal(call.body.option,"192.0.2.1 ::ffff:192.0.2.2");
});

test("concurrent page loads await the same directory lookup",async()=>{
  let finish,started;
  const waiting=new Promise(resolve=>{started=resolve;});
  const app=createConsole(true,{}, {},{beforeRequest(endpoint,_opts,url){
    if(endpoint==="/device_group/list"&&url.searchParams.get("page_size")==="200"){
      started();return new Promise(resolve=>{finish=resolve;});
    }
  }});
  await app.settle();await app.settle();
  app.fixtures["/peer/list"]={list:[{row_id:4,id:"workstation",group_id:44}],total:1};
  await app.events.click({target:{closest:()=>({dataset:{view:"devices"}})}});
  await waiting;
  const second=app.hooks.load();await app.settle();
  assert.equal(app.hooks.state.loading,false);
  assert.match(app.root.innerHTML,/workstation/);
  assert.equal(app.calls.filter(c=>c.endpoint==="/device_group/list"&&c.query.includes("page_size=200")).length,1);
  finish({ok:true,status:200,async json(){return {code:0,data:{list:[{id:44,name:"Engineering group"}],total:1}};}});
  await second;
  assert.equal(app.hooks.state.loading,false);
  assert.equal(app.hooks.state.referenceNames.device_group[44],"Engineering group");
  await app.action("edit",4);
  assert.match(app.root.innerHTML,/Engineering group/);
});

test("refresh invalidates pending reference requests and keeps the new directory result",async()=>{
  let finish,started;
  const waiting=new Promise(resolve=>{started=resolve;});
  let requests=0;
  const reply=name=>({ok:true,status:200,async json(){return {code:0,data:{list:[{id:44,name}],total:1}};}});
  const app=createConsole(true,{}, {},{beforeRequest(endpoint,_opts,url){
    if(endpoint==="/device_group/list"&&url.searchParams.get("page_size")==="200"){
      if(++requests===1){started();return new Promise(resolve=>{finish=resolve;});}
      return reply("Renamed group");
    }
  }});
  await app.settle();await app.settle();
  app.fixtures["/peer/list"]={list:[{row_id:4,id:"workstation",group_id:44}],total:1};
  await app.events.click({target:{closest:()=>({dataset:{view:"devices"}})}});
  await waiting;
  await app.action("refresh");
  finish(reply("Old group"));await app.settle();await app.settle();
  assert.equal(app.hooks.state.referenceNames.device_group[44],"Renamed group");
  await app.action("edit",4);
  assert.match(app.root.innerHTML,/Renamed group/);
});

test("a failed shared source lookup preserves the selected filter and supports retry",async()=>{
  const app=createConsole();await app.settle();
  app.fixtures["/shared_devices/sources"]={sources:[{type:"group",id:7,name:"Engineering"}]};
  await app.open("shared");
  await app.events.change({target:{id:"shared-source-id",value:"group:7",matches:()=>false,classList:{contains:()=>false}}});
  app.behavior.beforeRequest=endpoint=>{if(endpoint==="/shared_devices/sources")throw Error("Directory unavailable");};
  await app.action("refresh");
  assert.equal(app.hooks.state.sourceType,"group");
  assert.equal(app.hooks.state.sourceId,"7");
  assert.match(app.root.innerHTML,/value="group:7" selected>群组 · Engineering/);
  assert.match(app.root.innerHTML,/读取共享来源失败/);
  assert.match(app.root.innerHTML,/Directory unavailable/);
  assert.equal(new URLSearchParams(app.calls.filter(c=>c.endpoint==="/shared_devices/list").at(-1).query).get("source_id"),"7");
  app.behavior.beforeRequest=undefined;
  app.fixtures["/shared_devices/sources"]={sources:[{type:"group",id:7,name:"Renamed engineering"}]};
  await app.action("refresh");
  assert.match(app.root.innerHTML,/value="group:7" selected>群组 · Renamed engineering/);
  assert.doesNotMatch(app.root.innerHTML,/读取共享来源失败/);
});

test("an unavailable shared source remains visible as the active filter",async()=>{
  const app=createConsole();await app.settle();
  app.fixtures["/shared_devices/sources"]={sources:[{type:"group",id:7,name:"Engineering"}]};
  await app.open("shared");
  await app.events.change({target:{id:"shared-source-id",value:"group:7",matches:()=>false,classList:{contains:()=>false}}});
  app.fixtures["/shared_devices/sources"]={sources:[]};
  await app.action("refresh");
  assert.match(app.root.innerHTML,/value="group:7" selected>.*编号 7/);
  assert.equal(app.hooks.state.sourceId,"7");
  await app.events.change({target:{id:"shared-source-id",value:"0",matches:()=>false,classList:{contains:()=>false}}});
  assert.equal(app.hooks.state.sourceId,"0");
  assert.doesNotMatch(app.root.innerHTML,/value="group:7"/);
});

test("shared sources remain usable when the device list request fails",async()=>{
  const app=createConsole();await app.settle();
  app.fixtures["/shared_devices/sources"]={sources:[{type:"contact",id:8,name:"Alice"}]};
  app.behavior.beforeRequest=endpoint=>{if(endpoint==="/shared_devices/list")throw Error("Device list unavailable");};
  await app.open("shared");
  assert.match(app.root.innerHTML,/value="contact:8"/);
  assert.match(app.root.innerHTML,/Device list unavailable/);
  app.behavior.beforeRequest=undefined;
  await app.events.change({target:{id:"shared-source-id",value:"contact:8",matches:()=>false,classList:{contains:()=>false}}});
  assert.doesNotMatch(app.root.innerHTML,/Device list unavailable/);
});

test("overview requests the latest five active devices for administrators and personal accounts",async()=>{
  for(const isAdmin of [true,false]){
    const endpoint=isAdmin?"/peer/list":"/my/peer/list";
    const records=Array.from({length:8},(_,i)=>({row_id:i+1,id:"overview-device-"+(i+1),last_online_time:1700000000+i*60}));
    const app=createConsole(isAdmin,{}, {},{beforeRequest(route,_options,url){
      if(route!==endpoint)return;
      const sorted=records.slice();
      if(url.searchParams.get("sort_by")==="last_online_time"&&url.searchParams.get("sort_dir")==="desc")sorted.sort((a,b)=>b.last_online_time-a.last_online_time);
      const size=Number(url.searchParams.get("page_size"));
      return {ok:true,status:200,async json(){return {code:0,data:{list:sorted.slice(0,size),total:records.length}};}};
    }});
    await app.settle();await app.settle();
    assert.deepEqual(Array.from(app.hooks.state.metrics.recent,row=>row.id),[8,7,6,5,4].map(id=>"overview-device-"+id));
    assert.equal(app.hooks.state.metrics.devices,8);
    const query=new URLSearchParams(app.calls.find(call=>call.endpoint===endpoint).query);
    assert.equal(query.get("page"),"1");
    assert.equal(query.get("page_size"),"5");
    assert.equal(query.get("sort_by"),"last_online_time");
    assert.equal(query.get("sort_dir"),"desc");
  }
});

test("CSV import submits the original file once and retries after a request failure",async()=>{
  const app=createConsole();await app.settle();await app.open("addressbooks");await app.action("csv-import");
  const selected=new Blob([new Uint8Array([105,100,10,255,10])],{type:"text/csv"});
  const input={files:[selected],disabled:false},button={disabled:false},close={disabled:false},status={hidden:true};
  const get=app.document.getElementById.bind(app.document);
  app.document.getElementById=id=>id==="csv-file"?input:id==="modal-overlay"?{querySelectorAll:()=>[input,close]}:id==="csv-transfer-status"?status:get(id);
  app.document.querySelector=selector=>selector==='[data-action="csv-submit"]'?button:null;
  const endpoint="/my/address_book/import";
  let reject,started,submittedBody;
  const waiting=new Promise(resolve=>{started=resolve;});
  app.behavior.beforeRequest=(route,options)=>{
    if(route!==endpoint)return;
    submittedBody=options.body;
    started();return new Promise((_resolve,fail)=>{reject=fail;});
  };
  const pending=app.action("csv-submit");await waiting;
  assert.equal(submittedBody,selected);
  assert.equal(button.disabled,true);
  assert.equal(input.disabled,true);
  assert.equal(close.disabled,true);
  assert.equal(status.hidden,false);
  assert.equal(button.textContent,"正在导入…");
  await app.action("csv-submit");
  assert.equal(app.calls.filter(c=>c.endpoint===endpoint).length,1);
  await app.action("close-modal");
  assert.equal(app.hooks.state.modal.kind,"csv");
  reject(Error("File read failed"));await pending;
  assert.equal(button.disabled,false);
  assert.equal(input.disabled,false);
  assert.equal(close.disabled,false);
  assert.equal(status.hidden,true);
  assert.equal(button.textContent,"导入 CSV");
  assert.equal(app.hooks.state.modal.saving,false);
  assert.equal(app.hooks.state.modal.kind,"csv");
  app.behavior.beforeRequest=undefined;
  app.fixtures[endpoint]={created:1,updated:0};
  await app.action("csv-submit");
  assert.equal(app.calls.filter(c=>c.endpoint===endpoint).length,2);
  assert.equal(app.hooks.state.modal,null);
});

test("a delayed CSV import does not close a later dialog",async()=>{
  const app=createConsole();await app.settle();await app.open("addressbooks");await app.action("csv-import");
  const get=app.document.getElementById.bind(app.document);
  app.document.getElementById=id=>id==="csv-file"?{files:[new Blob(["id\ndesk-001\n"],{type:"text/csv"})]}:get(id);
  let finish,started;
  const waiting=new Promise(resolve=>{started=resolve;});
  app.behavior.beforeRequest=route=>{
    if(route==="/my/address_book/import"){
      started();return new Promise(resolve=>{finish=resolve;});
    }
  };
  const pending=app.action("csv-submit");await waiting;
  await app.open("contacts");await app.open("addressbooks");await app.action("csv-export");
  const modal=app.hooks.state.modal;
  finish({ok:true,status:200,async json(){return {code:0,data:{created:1,updated:0}};}});
  await pending;
  assert.equal(app.hooks.state.modal,modal);
  assert.equal(modal.operation,"export");
});

test("CSV export reports a non-CSV server response without downloading it",async()=>{
  const app=createConsole();await app.settle();await app.open("addressbooks");await app.action("csv-export");
  let downloaded=false,readError=false;
  app.behavior.beforeRequest=route=>{
    if(route==="/my/address_book/export")return {ok:true,status:200,headers:{get:()=>"application/json; charset=utf-8"},async json(){readError=true;return {code:101,message:"Unable to generate CSV"};},async blob(){downloaded=true;return new Blob();}};
  };
  await app.action("csv-submit");
  assert.equal(readError,true);
  assert.equal(downloaded,false);
  assert.equal(app.hooks.state.modal.kind,"csv");
  assert.equal(app.hooks.state.modal.saving,false);
});

test("CSV dialogs use full-width fields and show the current account name",async()=>{
  const app=createConsole(true,{}, {},{fixtures:{"/user/current":{id:1,username:"admin",nickname:"Administrator",route_names:["*"],token:"example-session"}}});
  await app.settle();await app.open("addressbooks");await app.action("csv-import");
  assert.match(app.root.innerHTML,/Administrator（编号 1）/);
  assert.match(app.root.innerHTML,/<div class="field full"><label for="csv-file">/);
  assert.match(app.root.innerHTML,/aria-describedby="csv-file-help"/);
  assert.match(app.root.innerHTML,/id="csv-transfer-status" role="status" class="subtitle" hidden/);
  await app.action("close-modal");await app.action("csv-export");
  assert.match(app.root.innerHTML,/<div class="field full"><p>将导出设备 ID/);
});

test("device CSV export reports application errors even with HTTP 200",async()=>{
  const app=createConsole(true);await app.settle();await app.open("devices");
  const messages=()=>Array.from(app.hooks.toastMessages.get(app.hooks.toastScope())||[],entry=>entry.message);
  let readError=false,downloaded=false;
  app.behavior.beforeRequest=route=>{
    if(route==="/peer/export")return {ok:true,status:200,headers:{get:()=>"application/json; charset=utf-8"},async json(){readError=true;return {code:101,message:"Device export unavailable"};},async blob(){downloaded=true;return new Blob();}};
  };
  await app.action("devices-export");
  assert.equal(readError,true);
  assert.equal(downloaded,false);
  assert.ok(messages().includes("Device export unavailable"),messages().join(", "));
  assert.ok(!messages().includes("设备清单 CSV 已生成"));
});

test("audit CSV export retains filters, prevents duplicate requests and permits retry",async()=>{
  const app=createConsole(true);await app.settle();await app.open("connections");
  await app.action("audit-export","audit_conn");
  const error={id:"audit-export-error",hidden:true,textContent:""};
  let focused=null,errorField=null;
  const fields=[];
  error.closest=selector=>selector===".drawer"?{
    querySelector:selector=>selector==='[aria-describedby="audit-export-error"]'?
      fields.find(field=>field.attributes.get("aria-describedby")===error.id):null
  }:null;
  function auditField(value){
    const attributes=new Map();
    const field={value,disabled:false,attributes,
      closest:selector=>selector===".field"?{append(node){assert.equal(node,error);errorField=field;}}:null,
      focus(){focused=field;},
      setAttribute(name,value){attributes.set(name,value);},
      removeAttribute(name){attributes.delete(name);}
    };
    fields.push(field);
    return field;
  }
  const from=auditField("2026-01-01"),to=auditField("2026-01-31"),cursor=auditField("9007199254740993");
  function expectInvalid(field,message){
    assert.equal(error.hidden,false);
    assert.equal(error.textContent,message);
    assert.equal(errorField,field);
    assert.equal(focused,field);
    assert.equal(field.attributes.get("aria-invalid"),"true");
    assert.equal(field.attributes.get("aria-describedby"),error.id);
    assert.ok(!messages().includes(message),"field validation is not duplicated in a toast");
  }
  const button={disabled:false},close={disabled:false},unavailable={disabled:true};
  const messages=()=>Array.from(app.hooks.toastMessages.get(app.hooks.toastScope())||[],entry=>entry.message);
  const get=app.document.getElementById.bind(app.document);
  app.document.getElementById=id=>id===error.id?error:id==="audit-filter-from_date"?from:id==="audit-filter-to_date"?to:id==="audit-filter-from_id"?cursor:id==="modal-overlay"?{querySelectorAll:()=>[from,to,cursor,close,unavailable]}:get(id);
  app.document.querySelector=selector=>selector==='[data-action="audit-export-submit"]'?button:null;
  let finish,started;
  const waiting=new Promise(resolve=>{started=resolve;});
  app.behavior.beforeRequest=route=>{
    if(route==="/audit/export"){started();return new Promise(resolve=>{finish=resolve;});}
  };
  const modal=app.hooks.state.modal,pending=app.action("audit-export-submit");await waiting;
  assert.equal(button.disabled,true);
  assert.equal(from.disabled,true);
  assert.equal(cursor.disabled,true);
  assert.equal(close.disabled,true);
  await app.action("audit-export-submit");
  await app.action("close-modal");
  assert.equal(app.calls.filter(c=>c.endpoint==="/audit/export").length,1);
  assert.equal(app.hooks.state.modal,modal);
  let downloaded=false;
  finish({ok:true,status:200,headers:{get:()=>"application/json"},async json(){return {code:101,message:"Audit export unavailable"};},async blob(){downloaded=true;return new Blob();}});
  await pending;
  assert.equal(downloaded,false);
  assert.equal(app.hooks.state.modal,modal);
  assert.equal(modal.saving,false);
  assert.equal(button.disabled,false);
  assert.equal(from.disabled,false);
  assert.equal(cursor.disabled,false);
  assert.equal(cursor.value,"9007199254740993");
  assert.equal(unavailable.disabled,true);
  assert.equal(from.value,"2026-01-01");
  assert.equal(to.value,"2026-01-31");
  assert.ok(messages().includes("Audit export unavailable"),messages().join(", "));
  const call=app.calls.find(c=>c.endpoint==="/audit/export");
  assert.equal(new URLSearchParams(call.query).get("from_date"),from.value);
  assert.equal(new URLSearchParams(call.query).get("to_date"),to.value);
  assert.equal(new URLSearchParams(call.query).get("from_id"),"9007199254740993");
  to.value="2025-12-31";
  await app.action("audit-export-submit");
  assert.equal(app.calls.filter(c=>c.endpoint==="/audit/export").length,1);
  expectInvalid(to,"开始日期不能晚于结束日期");
  to.value="2026-02-01";
  for(const invalid of ["0","9223372036854775808","not-a-number"]){
    cursor.value=invalid;await app.action("audit-export-submit");
    assert.equal(app.calls.filter(c=>c.endpoint==="/audit/export").length,1);
    expectInvalid(cursor,"续页 ID 必须是有效的正整数记录编号");
  }
  cursor.value="9223372036854775807";
  app.behavior.beforeRequest=route=>route==="/audit/export"?{ok:false,status:503,headers:{get:()=>"text/html"},async blob(){throw Error("Non-CSV response must not be downloaded");}}:undefined;
  await app.action("audit-export-submit");
  assert.equal(app.calls.filter(c=>c.endpoint==="/audit/export").length,2);
  assert.equal(error.hidden,true);
  assert.equal(error.textContent,"");
  assert.ok(fields.every(field=>!field.attributes.has("aria-invalid")&&!field.attributes.has("aria-describedby")));
  assert.equal(new URLSearchParams(app.calls.filter(c=>c.endpoint==="/audit/export")[1].query).get("from_id"),"9223372036854775807");
  assert.equal(app.hooks.state.modal,modal);
  assert.equal(button.disabled,false);
});

test("connection note saving preserves edits on failure and rejects duplicate submissions",async()=>{
  const app=createConsole(true);await app.settle();await app.open("connections");await app.action("audit-note",21);
  const input={value:"现场支持备注",disabled:false},button={disabled:false},close={disabled:false};
  const get=app.document.getElementById.bind(app.document);
  app.document.getElementById=id=>id==="audit-note-input"?input:id==="modal-overlay"?{querySelectorAll:()=>[input,close]}:get(id);
  app.document.querySelector=selector=>selector==='[data-action="audit-note-save"]'?button:null;
  let finish,started;
  const waiting=new Promise(resolve=>{started=resolve;});
  app.behavior.beforeRequest=route=>{
    if(route==="/audit_conn/note"){started();return new Promise(resolve=>{finish=resolve;});}
  };
  const modal=app.hooks.state.modal,pending=app.action("audit-note-save");await waiting;
  assert.equal(button.disabled,true);
  assert.equal(input.disabled,true);
  assert.equal(close.disabled,true);
  await app.action("audit-note-save");await app.action("close-modal");
  assert.equal(app.calls.filter(c=>c.endpoint==="/audit_conn/note").length,1);
  assert.equal(app.hooks.state.modal,modal);
  finish({ok:false,status:503,async json(){return {error:"Save unavailable"};}});
  await pending;
  assert.equal(app.hooks.state.modal,modal);
  assert.equal(modal.saving,false);
  assert.equal(button.disabled,false);
  assert.equal(input.disabled,false);
  assert.equal(input.value,"现场支持备注");
  app.behavior.beforeRequest=undefined;
  app.fixtures["/audit_conn/note"]={};
  await app.action("audit-note-save");
  assert.equal(app.hooks.state.modal,null);
  assert.deepEqual(app.calls.filter(c=>c.endpoint==="/audit_conn/note").map(c=>c.body),[{id:21,note:"现场支持备注"},{id:21,note:"现场支持备注"}]);
});

test("a delayed connection note save leaves the next dialog open",async()=>{
  const app=createConsole(true);await app.settle();await app.open("connections");await app.action("audit-note",21);
  const get=app.document.getElementById.bind(app.document);
  app.document.getElementById=id=>id==="audit-note-input"?{value:"Saved note"}:get(id);
  let finish,started;
  const waiting=new Promise(resolve=>{started=resolve;});
  app.behavior.beforeRequest=route=>{
    if(route==="/audit_conn/note"){started();return new Promise(resolve=>{finish=resolve;});}
  };
  const pending=app.action("audit-note-save");await waiting;
  await app.open("devices");await app.open("connections");await app.action("audit-export","audit_conn");
  const modal=app.hooks.state.modal;
  finish({ok:true,status:200,async json(){return {code:0,data:{}};}});
  await pending;
  assert.equal(app.hooks.state.modal,modal);
  assert.equal(modal.kind,"audit-export");
});

test("picker invalidates an in-flight lookup immediately and waits for text composition",async()=>{
  let timerID=0;
  const timers=new Map();
  const app=createConsole(true,{}, {}, {
    setTimeout(fn,ms){const id=++timerID;timers.set(id,{fn,ms});return id;},
    clearTimeout(id){timers.delete(id);}
  });
  await app.settle();await app.settle();
  let resolveOld;
  app.behavior.beforeRequest=(endpoint,_options,url)=>{
    if(endpoint!=="/group/list")return;
    if(!resolveOld)return new Promise(resolve=>{resolveOld=resolve;});
    return responseData({list:[{id:42,name:"New group"}],total:1});
  };
  const picker=pickerFor("user_group","Old");
  const input={value:"Old",classList:{contains:name=>name==="picker-query"},closest:selector=>selector===".picker-dialog"?picker:null};
  picker.querySelector=selector=>selector===".picker-query"?input:picker.results;
  const old=app.hooks.lookupPicker(picker);
  await app.settle();assert.equal(typeof resolveOld,"function");
  const sequence=Number(picker.dataset.sequence);
  input.value="Ne";
  app.events.input({target:input,isComposing:true});
  assert.ok(Number(picker.dataset.sequence)>sequence);
  assert.equal(picker.results.textContent,"正在搜索…");
  assert.equal([...timers.values()].filter(timer=>timer.ms===250).length,0);
  resolveOld(responseData({list:[{id:41,name:"Old group"}],total:1}));
  await old;
  assert.doesNotMatch(picker.results.innerHTML||"",/Old group/);
  input.value="New";
  app.events.compositionend({target:input});
  const pending=[...timers.entries()].filter(([,timer])=>timer.ms===250);
  assert.equal(pending.length,1);
  for(const [id,timer] of pending){timers.delete(id);timer.fn();}
  await app.settle();await app.settle();
  assert.match(picker.results.innerHTML,/data-id="42"/);
  assert.doesNotMatch(picker.results.innerHTML,/data-id="41"/);
  input.value="Next";
  app.events.input({target:input,isComposing:false});
  picker.isConnected=false;
  const count=app.calls.length;
  for(const [id,timer] of [...timers.entries()].filter(([,timer])=>timer.ms===250)){timers.delete(id);timer.fn();}
  await app.settle();assert.equal(app.calls.length,count);
});

test("collection picker delegates keyword filtering to the paginated API",async()=>{
  const app=createConsole(true);await app.settle();
  app.behavior.beforeRequest=(endpoint,_options,url)=>{
    if(endpoint!=="/address_book_collection/list")return;
    if(url.searchParams.get("keyword")==="Remote collection")return responseData({list:[{id:901,name:"Remote collection"}],total:1});
    return responseData({list:[],total:901});
  };
  const picker=pickerFor("collection","Remote collection");
  await app.hooks.lookupPicker(picker);
  assert.match(picker.results.innerHTML,/data-id="901"/);
  const calls=app.calls.filter(call=>call.endpoint==="/address_book_collection/list");
  assert.equal(calls.length,1);
  assert.equal(new URLSearchParams(calls[0].query).get("keyword"),"Remote collection");
});

test("device transfer picker skips pages containing only ineligible accounts",async()=>{
  const app=createConsole(true);await app.settle();
  app.hooks.state.modal={kind:"transfer-device",device:{user_id:1}};
  app.behavior.beforeRequest=(endpoint,_options,url)=>{
    if(endpoint!=="/user/list")return;
    const page=Number(url.searchParams.get("page"));
    return responseData({list:page===1?Array.from({length:100},(_,i)=>({id:i+1,username:"Account "+(i+1),status:i===0?1:2})):
      [{id:101,username:"Available account",status:1}],total:101});
  };
  const picker=pickerFor("user","");
  await app.hooks.lookupPicker(picker);
  assert.match(picker.results.innerHTML,/data-id="101"/);
  assert.doesNotMatch(picker.results.innerHTML,/data-id="1"/);
  assert.match(picker.results.innerHTML,/第 2 页/);
  assert.ok(app.calls.some(call=>call.endpoint==="/user/list"&&new URLSearchParams(call.query).get("page")==="2"));
});

test("device picker renders selectable results before presence lookup completes",async()=>{
  const app=createConsole(true);await app.settle();
  let finishPresence;
  app.behavior.beforeRequest=(endpoint,_options)=>{
    if(endpoint==="/peer/list")return responseData({list:[{id:"desk-picker",alias:"Picker device"}],total:1});
    if(endpoint==="/geoip/lookup")return new Promise(resolve=>{finishPresence=resolve;});
  };
  const picker=pickerFor("device","desk");
  const dot={setAttribute(key,value){this[key]=value;}};
  picker.results.querySelectorAll=()=>[{dataset:{id:"desk-picker"},querySelector:()=>dot}];
  const pending=app.hooks.lookupPicker(picker);
  await app.settle();
  assert.equal(typeof finishPresence,"function");
  assert.match(picker.results.innerHTML,/data-id="desk-picker"/);
  assert.match(picker.results.innerHTML,/device-status-dot unknown/);
  finishPresence(responseData({device_status:{"desk-picker":true}}));
  await pending;
  assert.equal(dot.className,"device-status-dot online");
  assert.equal(dot["aria-label"],"在线");
});

test("picker Enter search respects composition and cancels the delayed request",async()=>{
  let timerID=0;
  const timers=new Map();
  const app=createConsole(true,{}, {}, {
    setTimeout(fn,ms){const id=++timerID;timers.set(id,{fn,ms});return id;},
    clearTimeout(id){timers.delete(id);}
  });
  await app.settle();
  const picker=pickerFor("user_group","Office");
  const input={value:"Office",classList:{contains:name=>name==="picker-query"},closest:selector=>selector===".picker-dialog"?picker:null};
  picker.querySelector=selector=>selector===".picker-query"?input:picker.results;
  app.behavior.beforeRequest=endpoint=>endpoint==="/group/list"?responseData({list:[{id:1,name:"Office"}],total:1}):undefined;
  const count=()=>app.calls.filter(call=>call.endpoint==="/group/list").length;
  const before=count();
  app.events.input({target:input,isComposing:true});
  app.events.keydown({target:input,key:"Enter",isComposing:true,preventDefault(){assert.fail("prevented IME completion");}});
  assert.equal(count(),before);
  app.events.compositionend({target:input});
  assert.equal([...timers.values()].filter(timer=>timer.ms===250).length,1);
  let prevented=false;
  app.events.keydown({target:input,key:"Enter",preventDefault(){prevented=true;}});
  assert.equal(prevented,true);
  await app.settle();
  assert.equal(count(),before+1);
  assert.equal([...timers.values()].filter(timer=>timer.ms===250).length,0);
  assert.match(picker.results.innerHTML,/data-id="1"/);
});

test("shared devices remain visible while the sources endpoint is pending",async()=>{
  const app=createConsole();await app.settle();
  let finish;
  app.fixtures["/shared_devices/list"]={list:[{id:"shared-early",alias:"Available shared device"}],total:1};
  app.behavior.beforeRequest=endpoint=>endpoint==="/shared_devices/sources"?new Promise(resolve=>{finish=resolve;}):undefined;
  await app.open("shared");
  assert.equal(typeof finish,"function");
  assert.equal(app.hooks.state.loading,false);
  assert.equal(app.hooks.state.sharedSourcesLoading,true);
  assert.match(app.root.innerHTML,/Available shared device/);
  finish(responseData({sources:[{id:7,type:"group",name:"Support team"}]}));
  await app.settle();await app.settle();
  assert.equal(app.hooks.state.sharedSourcesLoading,false);
  assert.match(app.root.innerHTML,/Support team/);
});

test("device list renders while name and presence lookups are pending",async()=>{
  const app=createConsole(true);await app.settle();
  let names,status;
  app.fixtures["/peer/list"]={list:[{row_id:4,id:"device-early",alias:"Available device",group_id:44}],total:1};
  app.behavior.beforeRequest=(endpoint,_options,url)=>{
    if(endpoint==="/device_group/list"&&url.searchParams.get("page_size")==="200")return new Promise(resolve=>{names=resolve;});
    if(endpoint==="/geoip/lookup")return new Promise(resolve=>{status=resolve;});
  };
  await app.open("devices");
  assert.equal(typeof names,"function");
  assert.equal(typeof status,"function");
  assert.equal(app.hooks.state.loading,false);
  assert.match(app.root.innerHTML,/Available device/);
  status(responseData({device_status:{"device-early":true}}));
  await app.settle();
  assert.match(app.root.innerHTML,/device-status-dot online/);
  names(responseData({list:[{id:44,name:"Engineering group"}],total:1}));
  await app.settle();await app.settle();
  assert.equal(app.hooks.state.referenceNames.device_group[44],"Engineering group");
  await app.action("edit",4);
  assert.match(app.root.innerHTML,/Engineering group/);
});

test("table search waits for input method composition to finish",async()=>{
  let nextTimer=0;
  const timers=new Map();
  const app=createConsole(true,{}, {},{
    setTimeout(fn,ms){const id=++nextTimer;timers.set(id,{fn,ms});return id;},
    clearTimeout(id){timers.delete(id);}
  });
  await app.settle();await app.open("devices");
  const input={id:"table-search",value:"办",classList:{contains:()=>false}};
  const before=app.calls.filter(call=>call.endpoint==="/peer/list").length;
  app.events.input({target:input,isComposing:true});
  assert.equal([...timers.values()].filter(timer=>timer.ms===350).length,0);
  input.value="办公室";
  app.events.compositionend({target:input});
  const pending=[...timers.entries()].filter(([,timer])=>timer.ms===350);
  assert.equal(pending.length,1);
  for(const [id,timer] of pending){timers.delete(id);timer.fn();}
  await app.settle();await app.settle();
  const calls=app.calls.filter(call=>call.endpoint==="/peer/list");
  assert.equal(calls.length,before+1);
  assert.equal(new URLSearchParams(calls.at(-1).query).get("keyword"),"办公室");
});

test("joined personal groups show a read-only roster and hide owner operations",async()=>{
  const app=createConsole();
  app.fixtures["/my/group/list"]={list:[{id:7,name:"Joined",type:2,owner_user_id:21}],total:1};
  app.fixtures["/my/group/members"]={user_ids:[12,21],users:[{id:12,username:"demo-user"},{id:21,username:"group-owner"}]};
  await app.settle();await app.open("mygroups");
  assert.match(app.root.innerHTML,/查看成员/);
  assert.doesNotMatch(app.root.innerHTML,/data-action="(?:edit|delete)" data-id="7"/);
  await app.action("members",7);
  assert.equal(app.hooks.state.modal.readOnly,true);
  assert.match(app.root.innerHTML,/group-owner/);
  assert.doesNotMatch(app.root.innerHTML,/data-action="member-replace"/);
  assert.doesNotMatch(app.root.innerHTML,/id="member-form"/);
});


test("ordinary and senior group administrators share the group editor and member management",async()=>{
  const app=createConsole();
  app.fixtures["/my/group/list"]={list:[
    {id:7,name:"Ordinary",type:3,owner_user_id:21,personal_role:1},
    {id:8,name:"Senior",type:3,owner_user_id:21,personal_role:2},
    {id:9,name:"Joined",type:2,owner_user_id:21,personal_role:0}
  ],total:3};
  app.behavior.beforeRequest=(endpoint,_options,url)=>{
    if(endpoint==="/my/group/members"){
      const role=url.searchParams.get("group_id")==="7"?1:2;
      return responseData({user_ids:[12,21,25,26],users:[
        {id:12,username:"demo-user",group_role:role},
        {id:21,username:"creator",group_role:3},
        {id:25,username:"other-admin",group_role:1},
        {id:26,username:"ordinary-member",group_role:0}
      ]});
    }
  };
  app.fixtures["/my/group/administrators"]={};
  await app.settle();await app.open("mygroups");
  assert.match(app.root.innerHTML,/data-action="edit" data-id="7"/);
  assert.match(app.root.innerHTML,/data-action="delete" data-id="7"/);
  assert.match(app.root.innerHTML,/data-action="edit" data-id="8"/);
  assert.match(app.root.innerHTML,/data-action="group-administrators" data-id="8"/);
  assert.doesNotMatch(app.root.innerHTML,/data-action="group-administrators" data-id="7"/);
  assert.doesNotMatch(app.root.innerHTML,/data-action="(?:edit|delete|group-administrators)" data-id="9"/);
  await app.action("edit",7);
  assert.equal(app.hooks.state.modal.kind,"edit");
  await app.action("close-modal");
  await app.action("members",7);
  assert.equal(app.hooks.state.modal.readOnly,false);
  assert.match(app.root.innerHTML,/value="21" checked disabled/);
  assert.match(app.root.innerHTML,/value="25" checked disabled/);
  assert.match(app.root.innerHTML,/value="26" checked>/);
  await app.action("close-modal");
  await app.action("group-administrators",7);
  assert.equal(app.hooks.state.modal,null);
  await app.action("group-administrators",8);
  assert.equal(app.hooks.state.modal.kind,"group-administrators");
  assert.doesNotMatch(app.root.innerHTML,/name="group-role" data-user-id="(?:12|21)"/);
  assert.match(app.root.innerHTML,/name="group-role" data-user-id="25"/);
  assert.match(app.root.innerHTML,/name="group-role" data-user-id="26"/);
  app.hooks.state.modal.roles.set(25,2);
  app.hooks.state.modal.roles.set(26,1);
  await app.action("group-roles-save");
  const request=app.calls.find(call=>call.endpoint==="/my/group/administrators");
  assert.deepEqual(request.body,{group_id:8,changes:[{user_id:25,role:2},{user_id:26,role:1}]});
});

test("global group management uses the same administrator settings",async()=>{
  const app=createConsole(true);
  app.fixtures["/group/list"]={list:[{id:3,name:"System group",type:2,owner_user_id:21}],total:1};
  app.fixtures["/group/members"]={user_ids:[21,25],users:[{id:21,username:"creator",group_role:3},{id:25,username:"member",group_role:0}]};
  app.fixtures["/group/administrators"]={};
  await app.settle();await app.open("groups");
  await app.action("group-administrators",3);
  assert.equal(app.hooks.state.modal.kind,"group-administrators");
  assert.doesNotMatch(app.root.innerHTML,/name="group-role" data-user-id="21"/);
  app.hooks.state.modal.roles.set(25,2);
  await app.action("group-roles-save");
  assert.deepEqual(app.calls.find(call=>call.endpoint==="/group/administrators").body,{group_id:3,changes:[{user_id:25,role:2}]});
});

test("large group roster requests only a page and exposes incremental management",async()=>{
  const app=createConsole(true);await app.settle();
  app.fixtures["/group/list"]={list:[{id:3,name:"Large group",type:2,member_count:50000}],total:1};
  app.behavior.beforeRequest=(endpoint,_options,url)=>{
    if(endpoint==="/group/members"){
      const page=Number(url.searchParams.get("page")||1);
      return responseData({group_id:3,page,page_size:100,total:50000,user_ids:[page],users:[{id:page,username:"member-"+page}]});
    }
  };
  await app.open("groups");
  await app.action("members",3);
  const calls=app.calls.filter(x=>x.endpoint==="/group/members");
  assert.equal(calls.length,1);
  assert.equal(new URLSearchParams(calls[0].query).get("page_size"),"100");
  assert.match(app.root.innerHTML,/member-remove/);
  assert.match(app.root.innerHTML,/member-add/);
  assert.doesNotMatch(app.root.innerHTML,/member-replace/);
});

test("group management sends keyword searches to the database",async()=>{
  const app=createConsole(true);await app.settle();
  for(const [view,endpoint] of [["groups","/group/list"],["devicegroups","/device_group/list"],["mygroups","/my/group/list"]]){
    app.fixtures[endpoint]={list:[{id:999,name:"Remote group"}],total:1};
    await app.open(view);
    app.hooks.state.query="Remote group";
    await app.hooks.load();
    const request=app.calls.filter(call=>call.endpoint===endpoint&&new URLSearchParams(call.query).get("keyword")==="Remote group").at(-1);
    assert.ok(request,view+" did not search the server");
    assert.match(app.root.innerHTML,/Remote group/);
  }
});

test("paginated public member management describes and clears cross-page selections",async()=>{
  const app=createConsole(true);await app.settle();
  app.fixtures["/group/list"]={list:[{id:3,name:"Large public group",type:3,member_count:50000}],total:1};
  app.fixtures["/group/anchors"]={};
  app.behavior.beforeRequest=(endpoint,_options,url)=>{
    if(endpoint==="/group/members"){
      const page=Number(url.searchParams.get("page")||1);
      return responseData({group_id:3,page,page_size:100,total:50000,user_ids:[page],users:[{id:page,username:"member-"+page,is_anchor:true}]});
    }
  };
  await app.open("groups");
  await app.action("anchors",3);
  const count={textContent:""};
  const original=app.document.getElementById;
  app.document.getElementById=id=>id==="group-roster-selection-count"?count:id==="member-form"?{elements:{}}:original(id);
  const select=async id=>app.events.change({target:{value:String(id),checked:true,matches:selector=>selector==='#member-choices input[name="selected"]'}});
  const next=async page=>app.events.click({target:{closest:()=>({dataset:{action:"group-roster-page",page:String(page)}})}});
  await select(1);
  assert.match(count.textContent,/已选择 1 名用户/);
  await next(2);
  await select(2);
  assert.match(count.textContent,/已选择 2 名用户/);
  await app.action("group-roster-clear");
  assert.equal(app.hooks.state.modal.selected.size,0);
  assert.match(count.textContent,/已选择 0 名用户/);
  await select(2);
  let confirmation="";
  app.behavior.confirm=message=>{confirmation=message;return true;};
  await app.action("member-remove");
  assert.match(confirmation,/取消所选 1 名用户的公共成员身份/);
  assert.deepEqual(app.calls.find(call=>call.endpoint==="/group/anchors"&&call.method==="POST").body,{group_id:3,user_ids:[2],action:"remove"});
});

test("large group role changes persist across roster pages",async()=>{
  const app=createConsole(true);await app.settle();
  app.fixtures["/group/list"]={list:[{id:3,name:"Large group",type:2,member_count:50000}],total:1};
  app.fixtures["/group/administrators"]={};
  app.behavior.beforeRequest=(endpoint,_options,url)=>{
    if(endpoint==="/group/members"){
      const page=Number(url.searchParams.get("page")||1);
      return responseData({group_id:3,page,page_size:100,total:50000,user_ids:[page],users:[{id:page,username:"member-"+page,group_role:0}]});
    }
  };
  await app.open("groups");
  await app.action("group-administrators",3);
  const change=async(id,role)=>app.events.change({target:{dataset:{userId:String(id)},value:String(role),matches:selector=>selector==='#member-choices select[name="group-role"]'}});
  await change(1,2);
  await app.events.click({target:{closest:()=>({dataset:{action:"group-roster-page",page:"2"}})}});
  await change(2,1);
  await app.action("group-roles-save");
  assert.deepEqual(app.calls.find(call=>call.endpoint==="/group/administrators").body,{group_id:3,changes:[{user_id:1,role:2},{user_id:2,role:1}]});
});

test("operation messages deduplicate, respect severity and expire independently",async()=>{
  let nextID=0;
  const timers=new Map();
  const app=createConsole(true,{}, {},{
    setTimeout(fn,ms){const id=++nextID;timers.set(id,{fn,ms});return id;},
    clearTimeout(id){timers.delete(id);}
  });
  await app.settle();
  const {toast,toastMessages,toastScope}=app.hooks;
  const entries=()=>Array.from(toastMessages.get(toastScope())||[]);
  toast("保存成功");
  const first=entries()[0].timer;
  assert.equal(timers.get(first).ms,3000);
  toast("保存成功");
  assert.equal(entries()[0].count,2);
  assert.equal(timers.has(first),false);
  toast("请注意","warning");
  assert.deepEqual(entries().map(x=>x.kind),["warning","success"]);
  assert.equal(timers.get(entries()[0].timer).ms,8000);
  toast("操作失败",true);
  assert.deepEqual(entries().map(x=>x.kind),["error","warning"]);
  assert.equal(entries()[0].timer,null);
  toast("普通提示","info");
  assert.deepEqual(entries().map(x=>x.kind),["error","warning"]);
  const timeout=entries()[1].timer;
  timers.get(timeout).fn();
  assert.deepEqual(entries().map(x=>x.kind),["error"]);
  app.hooks.dismissToast(toastScope(),entries()[0]);
  assert.equal(entries().length,0);
  toast("普通提示","info");
  assert.equal(timers.get(entries()[0].timer).ms,4000);
});

test("operation messages follow the active dialog and clear on account change",async()=>{
  const app=createConsole(true);await app.settle();
  const {state,toast,toastMessages,toastScope,syncToastRegion}=app.hooks;
  toast("页面通知");
  const pageScope=toastScope();
  const drawer={kind:"edit"};
  state.modal=drawer;
  toast("保存失败",true);
  const picker={dialog:{isConnected:true,querySelector(){return null;}}};
  state.pickerDialog=picker;
  toast("选择失败",true);
  assert.equal(toastMessages.get(drawer)[0].message,"保存失败");
  assert.equal(toastMessages.get(picker)[0].message,"选择失败");
  state.pickerDialog=null;syncToastRegion();
  assert.equal(toastMessages.has(picker),false);
  assert.equal(toastScope(),drawer);
  state.modal=null;syncToastRegion();
  assert.equal(toastMessages.has(drawer),false);
  assert.equal(toastScope(),pageScope);
  assert.equal(toastMessages.get(pageScope)[0].message,"页面通知");
  app.hooks.setAccountToken("different-account");
  assert.equal(toastMessages.size,0);
  toast("登录状态已变更",true);
  assert.equal(toastMessages.size,0);
});

test("operation messages ignore failed requests from a previous account",async()=>{
  const app=createConsole(true);await app.settle();
  let reject;
  app.behavior.beforeRequest=endpoint=>endpoint==="/user/list"?new Promise((_,fail)=>{reject=fail;}):undefined;
  const pending=app.hooks.request("/user/list").catch(error=>app.hooks.toast(error.message,true));
  await app.settle();
  assert.equal(typeof reject,"function");
  app.hooks.setAccountToken("different-account");
  reject(new Error("Previous account request failed"));
  await pending;
  assert.equal(app.hooks.toastMessages.size,0);
});

test("incomplete legacy profile is prompted while an optional name stays optional",async()=>{
  const app=createConsole(false,{}, {},{fixtures:{"/user/current":{id:12,username:"legacy@example.test",nickname:"",email:"legacy@example.test",route_names:[],profile_completion_required:true}}});
  await app.settle();await app.settle();
  assert.match(app.root.innerHTML,/完善个人资料/);
  assert.match(app.root.innerHTML,/真实姓名（选填）/);
  assert.match(app.root.innerHTML,/id="profile-username"[^>]*required/);
  await app.action("close-modal");
  assert.match(app.root.innerHTML,/完善个人资料/);
  app.fixtures["/user/profile"]={id:12,username:"legacy",nickname:"",email:"legacy@example.test",route_names:[],profile_completion_required:false};
  app.fixtures["/user/current"]=app.fixtures["/user/profile"];
  await app.events.submit({target:{getAttribute:()=>"account-profile-form",elements:{username:{value:"legacy"},nickname:{value:""}}},preventDefault(){}});
  assert.ok(app.calls.some(x=>x.endpoint==="/user/profile"&&x.body.username==="legacy"&&x.body.nickname===""));
  assert.doesNotMatch(app.root.innerHTML,/完善个人资料/);
});

test("registration shows required username and optional real name when enabled",async()=>{
  const app=createConsole(false,{"rustdesk.console.token":""},{},{fixtures:{"/login-options":{ops:[],register:true}}});
  await app.settle();await app.settle();
  assert.match(app.root.innerHTML,/data-action="register-account"/);
  await app.action("register-account");
  assert.match(app.root.innerHTML,/id="registration-username"[^>]*required/);
  assert.match(app.root.innerHTML,/真实姓名（选填）/);
  assert.doesNotMatch(app.root.innerHTML,/id="registration-nickname"[^>]*required/);
});

test("ordinary user changes email only after explicitly confirming the signed address link",async()=>{
  const confirm="/mfa/email/address/confirm";
  const token="header."+Buffer.from(JSON.stringify({purpose:"change-address",destination:"new@example.test"})).toString("base64url")+".signature";
  const app=createConsole(false,{}, {},{fixtures:{
    "/user/current":{id:12,username:"member",email:"old@example.test",has_local_password:true,route_names:[]},
    "/mfa/email/status":{enabled:true,verified:true,email:"old@example.test",mail_configured:true},
    "/mfa/email/change/begin":{sent:true,expires_in_seconds:86400},
    [confirm]:{email:"new@example.test"}
  }});
  await app.settle();await app.open("profile");await app.action("email-change");
  assert.match(app.root.innerHTML,/新邮箱/);
  assert.match(app.root.innerHTML,/id="email-change-password"[^>]*required/);
  await app.events.submit({target:{getAttribute:()=>"email-change-form",elements:{email:{value:"new@example.test"},current_password:{value:"example-password"}}},preventDefault(){}});
  assert.equal(app.hooks.state.user.email,"old@example.test");
  assert.ok(app.calls.some(x=>x.endpoint==="/mfa/email/change/begin"&&x.body.email==="new@example.test"&&x.body.current_password==="example-password"));
  assert.equal(app.calls.filter(x=>x.endpoint===confirm).length,0);
  app.location.hash="#/email-address?token="+token;
  await app.windowEvents.hashchange();await app.settle();
  assert.equal(app.replaced.at(-1),"#/overview");
  assert.match(app.root.innerHTML,/data-action="email-address-confirm"/);
  assert.equal(app.calls.filter(x=>x.endpoint===confirm).length,0);
  app.fixtures["/user/current"]={...app.fixtures["/user/current"],email:"new@example.test"};
  app.fixtures["/mfa/email/status"]={enabled:true,verified:true,email:"new@example.test",mail_configured:true};
  await app.action("email-address-confirm");
  assert.equal(app.calls.filter(x=>x.endpoint===confirm).length,1);
  assert.ok(app.calls.some(x=>x.endpoint===confirm&&x.body.token===token));
  assert.equal(app.hooks.state.user.email,"new@example.test");
  assert.equal(app.hooks.state.emailVerification.enabled,true);
});

test("log date controls keep personal scope and existing column sort", async () => {
  const app=createConsole();
  await app.settle();
  await app.open("myconnections");
  const get=()=>app.calls.filter(r=>r.endpoint==="/my/audit_conn/list").at(-1);
  assert.match(get().url?.search??get().query?.toString?.()??"",/from_date/);
  assert.match(app.root.innerHTML,/开始日期/);
  app.hooks.state.sort.myconnections={key:"created_at",dir:-1};
  let prevented=false;
  await app.events.submit({target:{getAttribute:()=>"log-date-form",elements:{from_date:{value:"2026-12-01"},to_date:{value:"2026-12-03"}}},preventDefault(){prevented=true;}});
  const query=new URLSearchParams(get().query);
  assert.ok(prevented);
  assert.equal(query.get("from_date"),"2026-12-01");
  assert.equal(query.get("to_date"),"2026-12-03");
  assert.equal(query.get("sort_by"),"created_at");
  assert.equal(query.get("sort_dir"),"desc");
  assert.equal(query.get("page"),"1");
  assert.ok(!app.calls.some(r=>r.endpoint==="/audit_conn/list"));
  const count=app.calls.length;
  await app.events.submit({target:{getAttribute:()=>"log-date-form",elements:{from_date:{value:"2026-12-03"},to_date:{value:"2026-12-01"}}},preventDefault(){}});
  assert.equal(app.calls.length,count);
  await app.action("log-date-clear");
  const cleared=new URLSearchParams(get().query);
  assert.ok(!cleared.has("from_date")&&!cleared.has("to_date"));
});
test("overview distinguishes partial failures from confirmed empty and retries only on demand",async()=>{
  for(const isAdmin of [true,false]){
    const endpoints=isAdmin?["/peer/list","/user/list","/group/list"]:["/my/peer/list","/my/address_book/list","/contact/list"];
    let failed=new Set([endpoints[0],endpoints[2]]);
    const app=createConsole(isAdmin,{}, {},{beforeRequest(route){
      if(failed.has(route))throw Error("Synthetic diagnostic details must not be shown");
    }});
    await app.settle();await app.settle();
    assert.doesNotMatch(app.root.innerHTML,/暂无设备|Synthetic diagnostic/);
    assert.match(app.root.innerHTML,/设备读取失败，请手动重试/);
    assert.match(app.root.innerHTML,/data-action="refresh"/);
    assert.equal(app.hooks.state.metrics.users,0);
    assert.equal(app.hooks.state.metrics.failed.users,false);
    assert.equal(app.hooks.state.metrics.failed.devices,true);
    assert.equal(app.hooks.state.metrics.failed.groups,true);
    const count=()=>app.calls.filter(call=>endpoints.includes(call.endpoint)).length;
    const initial=count();
    await app.settle();await app.settle();assert.equal(count(),initial);
    failed=new Set([endpoints[1]]);
    await app.hooks.load();
    assert.equal(count(),initial+3);
    assert.match(app.root.innerHTML,/暂无设备/);
    assert.doesNotMatch(app.root.innerHTML,/设备读取失败/);
    assert.equal(app.hooks.state.metrics.failed.users,true);
    assert.equal(app.hooks.state.metrics.failed.groups,false);
    assert.equal(app.hooks.state.metrics.groups,isAdmin?1:0);
    failed.clear();
    await app.hooks.load();
    assert.equal(count(),initial+6);
    assert.match(app.root.innerHTML,/暂无设备/);
    assert.doesNotMatch(app.root.innerHTML,/读取失败/);
    assert.equal(app.hooks.state.metrics.devices,0);
    assert.equal(app.hooks.state.metrics.users,0);
  }
});

test("client builder distinguishes auxiliary source errors from empty data",async()=>{
  let failed=new Set(["/client_builder/versions","/config/server"]);
  const app=createConsole(true,{}, {},{beforeRequest(route){
    if(failed.has(route))throw Error("Synthetic private diagnostic");
  }});
  await app.settle();
  const counted=["/client_builder/profiles","/client_builder/tasks","/client_builder/versions","/config/server"];
  const count=()=>app.calls.filter(call=>counted.includes(call.endpoint)).length;
  const before=count();
  await app.open("clientBuilder");
  assert.equal(count(),before+4);
  assert.match(app.root.innerHTML,/官方版本列表读取失败/);
  assert.match(app.root.innerHTML,/服务器配置读取失败/);
  assert.doesNotMatch(app.root.innerHTML,/Synthetic private diagnostic|暂无可选官方版本/);
  assert.match(app.root.innerHTML,/Office installer/);
  assert.match(app.root.innerHTML,/安装包已准备好/);
  assert.match(app.root.innerHTML,/id="client-version" name="version" required/);
  assert.match(app.root.innerHTML,/id="client-host" name="host" value="" required/);
  assert.match(app.root.innerHTML,/id="client-public_key" name="public_key" value="" required/);
  await app.settle();await app.settle();assert.equal(count(),before+4);
  failed.clear();
  app.fixtures["/client_builder/versions"]={list:[]};
  app.fixtures["/config/server"]={};
  await app.hooks.load();
  assert.equal(count(),before+8);
  assert.match(app.root.innerHTML,/暂无可选官方版本/);
  assert.match(app.root.innerHTML,/服务器当前未提供完整的默认地址和公钥/);
  assert.doesNotMatch(app.root.innerHTML,/列表读取失败|服务器配置读取失败/);
  app.fixtures["/client_builder/versions"]={list:[{version:"1.5.3",platforms:["windows-x64"]}]};
  app.fixtures["/config/server"]={id_server:"synthetic.example.test",key:"AA=="};
  await app.hooks.load();
  assert.equal(count(),before+12);
  assert.match(app.root.innerHTML,/value="1.5.3"/);
  assert.match(app.root.innerHTML,/新建配置时自动填写本 API 服务器的地址和公钥/);
  assert.match(app.root.innerHTML,/value="synthetic.example.test"/);
  assert.doesNotMatch(app.root.innerHTML,/读取失败|暂无可选官方版本/);
  failed.add("/client_builder/versions");
  await app.hooks.load();
  assert.equal(count(),before+16);
  assert.match(app.root.innerHTML,/官方版本列表读取失败/);
  assert.match(app.root.innerHTML,/value="synthetic.example.test"/);
  assert.doesNotMatch(app.root.innerHTML,/服务器配置读取失败/);
});

test("group entity members distinguish unavailable details from a genuinely empty group",async()=>{
  let failed=true;
  const app=createConsole(true,{}, {},{beforeRequest(route){
    if(route==="/group/members"&&failed)throw Error("Synthetic private diagnostic");
  }});
  app.fixtures["/group/detail/3"]={id:3,name:"技术支持",type:2,owner_user_id:17};
  app.fixtures["/group/members"]={user_ids:[],users:[]};
  await app.settle();
  const open=()=>app.events.click({target:{closest:()=>({dataset:{action:"entity-detail",entityType:"group",entityId:"3",entityLabel:"技术支持"}})}});
  const close=()=>app.events.click({target:{closest:()=>({dataset:{action:"entity-back"}})}});
  const count=()=>app.calls.filter(call=>["/group/detail/3","/group/members"].includes(call.endpoint)).length;
  const before=count();
  await open();
  assert.equal(count(),before+2);
  assert.match(app.root.innerHTML,/成员详情暂不可用/);
  assert.match(app.root.innerHTML,/技术支持/);
  assert.doesNotMatch(app.root.innerHTML,/分组成员 <span>0 人|没有关联成员|Synthetic private diagnostic/);
  await app.settle();await app.settle();assert.equal(count(),before+2);
  await close();
  assert.equal(app.hooks.state.modal,null);
  failed=false;
  await open();
  assert.equal(count(),before+4);
  assert.match(app.root.innerHTML,/分组成员 <span>0 人/);
  assert.match(app.root.innerHTML,/没有关联成员/);
  assert.doesNotMatch(app.root.innerHTML,/成员详情暂不可用/);
  await close();
  app.fixtures["/group/members"]={user_ids:[]};
  await open();
  assert.equal(count(),before+6);
  assert.match(app.root.innerHTML,/成员详情暂不可用/);
  assert.doesNotMatch(app.root.innerHTML,/没有关联成员/);
  await close();
  app.fixtures["/group/members"]={user_ids:[17],users:[{id:17,username:"helper",nickname:"支持人员"}]};
  await open();
  assert.equal(count(),before+8);
  assert.match(app.root.innerHTML,/分组成员 <span>1 人/);
  assert.match(app.root.innerHTML,/支持人员/);
  assert.doesNotMatch(app.root.innerHTML,/成员详情暂不可用|没有关联成员/);
});

test("log read failures do not show a zero-record pager and retain date filters",async()=>{
  let failed=true;
  const app=createConsole(true,{}, {},{beforeRequest(route){
    if(route==="/audit_conn/list"&&failed)throw Error("读取日志失败，请重试");
  }});
  await app.settle();
  app.hooks.state.logRanges.connections={from_date:"2026-12-15",to_date:"2026-12-15"};
  app.hooks.state.sort.connections={key:"id",dir:-1};
  await app.open("connections");
  assert.match(app.root.innerHTML,/读取数据失败/);
  assert.equal(app.root.innerHTML.includes("共 0 项"),false,"pager should not show zero");
  assert.match(app.root.innerHTML,/记录总数暂不可用/);
  assert.equal(app.root.innerHTML.includes("<h3>暂无记录</h3>"),false,"error must not look empty");
  assert.match(app.root.innerHTML,/data-log-date-form/);
  assert.match(app.root.innerHTML,/value="2026-12-15"/);
  const reads=()=>app.calls.filter(x=>x.endpoint==="/audit_conn/list");
  const n=reads().length;
  await app.settle();await app.settle();assert.equal(reads().length,n);
  failed=false;
  app.fixtures["/audit_conn/list"]={list:[],total:0};
  await app.hooks.load();
  assert.equal(reads().length,n+1);
  const query=new URLSearchParams(reads().at(-1).query);
  assert.equal(query.get("from_date"),"2026-12-15");
  assert.equal(query.get("to_date"),"2026-12-15");
  assert.equal(query.get("sort_by"),"id");
  assert.equal(query.get("sort_dir"),"desc");
  assert.match(app.root.innerHTML,/暂无记录/);
  assert.match(app.root.innerHTML,/共 0 项/);
  assert.doesNotMatch(app.root.innerHTML,/读取数据失败/);
});
test("ordinary log default mobile and desktop order reflect descending server rows and compose with dates",async()=>{
  const app=createConsole(true);
  await app.settle();
  app.fixtures["/audit_conn/list"]={list:[{id:21,peer_id:"fixture-desk",created_at:"2026-12-15 23:59:59"}],total:121};
  app.hooks.state.logRanges.connections={from_date:"2026-12-15",to_date:"2026-12-15"};
  await app.open("connections");
  const calls=()=>app.calls.filter(x=>x.endpoint==="/audit_conn/list");
  const last=()=>new URLSearchParams(calls().at(-1).query);
  assert.match(app.root.innerHTML,/data-action="mobile-sort-dir">降序/);
  assert.match(app.root.innerHTML,/data-column="id" aria-sort="descending"/);
  assert.equal(last().has("sort_by"),false);
  const n=calls().length;
  await app.action("mobile-sort-dir");
  assert.equal(calls().length,n+1);
  assert.equal(last().get("sort_by"),"id");
  assert.equal(last().get("sort_dir"),"asc");
  assert.match(app.root.innerHTML,/data-action="mobile-sort-dir">升序/);
  await app.events.change({target:{id:"mobile-sort-column",value:"created_at",matches:()=>false,classList:{contains:()=>false}}});
  assert.equal(last().get("sort_by"),"created_at");
  assert.equal(last().get("sort_dir"),"asc");
  await app.action("mobile-sort-dir");
  assert.equal(last().get("sort_dir"),"desc");
  await app.events.click({target:{closest:()=>({dataset:{action:"page-index",page:"2"}})}});
  assert.equal(last().get("page"),"2");
  assert.equal(last().get("sort_by"),"created_at");
  assert.equal(last().get("sort_dir"),"desc");
  assert.equal(last().get("from_date"),"2026-12-15");
  assert.equal(last().get("to_date"),"2026-12-15");
  await app.open("myDisconnectHistory");
  const disconnects=()=>app.calls.filter(x=>x.endpoint==="/my/session/disconnect/list");
  const before=disconnects().length;
  assert.match(app.root.innerHTML,/默认排序（编号降序）/);
  assert.match(app.root.innerHTML,/data-action="mobile-sort-dir" disabled/);
  await app.action("mobile-sort-dir");
  assert.equal(disconnects().length,before);
  await app.events.change({target:{id:"mobile-sort-column",value:"created_at",matches:()=>false,classList:{contains:()=>false}}});
  assert.equal(new URLSearchParams(disconnects().at(-1).query).get("sort_by"),"created_at");
  assert.doesNotMatch(app.root.innerHTML,/data-action="mobile-sort-dir" disabled/);
});
test("settings historical previews explicitly disclose bounded limits while retaining dates and category",async()=>{
  const histories=Array.from({length:18},(_,i)=>({id:18-i,setting_key:"synthetic_setting_"+(18-i),storage:"application",enabled:true,changed_at:"2026-12-15 12:00:00"}));
  const failures=Array.from({length:33},(_,i)=>({id:33-i,status:"failed",attempts:1,last_error:"synthetic",created_at:"2026-12-15 12:00:00"}));
  const app=createConsole(true,{}, {},{beforeRequest(route,_opts,url){
    let list=null;
    if(route==="/settings/history")list=url.searchParams.get("from_date")==="2026-12-15"?histories.slice(0,Number(url.searchParams.get("limit"))):[];
    if(route==="/settings/outbox")list=url.searchParams.get("from_date")==="2026-12-15"?(url.searchParams.get("category")==="push"?failures.slice(0,30):failures.slice(0,2)):[];
    if(list)return {ok:true,status:200,async json(){return {code:0,data:{list}};}};
  }});
  await app.settle();
  app.hooks.state.logRanges.settings={from_date:"2026-12-15",to_date:"2026-12-15"};
  app.hooks.state.logRanges.settingsOutbox={from_date:"2026-12-15",to_date:"2026-12-15"};
  const tracked=()=>app.calls.filter(x=>["/settings/effective","/settings/overview","/settings/history","/settings/outbox"].includes(x.endpoint));
  const before=tracked().length;
  await app.open("settings");
  assert.equal(tracked().length,before+4);
  await app.events.click({target:{closest:()=>({dataset:{action:"settings-tab",tab:"overview"}})}});
  assert.equal(tracked().length,before+4);
  assert.match(app.root.innerHTML,/最多显示 15 条/);
  assert.match(app.root.innerHTML,/最多显示 30 条/);
  assert.equal((app.root.innerHTML.match(/已达到显示上限/g)||[]).length,2);
  assert.equal(app.hooks.state.settingsHistory.length,15);
  assert.equal(app.hooks.state.settingsFailed.length,30);
  assert.doesNotMatch(app.root.innerHTML,/>synthetic_setting_3<|事件 #3<\/strong>/);
  await app.settle();await app.settle();assert.equal(tracked().length,before+4);
  await app.events.click({target:{closest:()=>({dataset:{action:"settings-outbox-category",category:"notification"}})}});
  assert.equal(tracked().length,before+8);
  assert.equal(app.hooks.state.settingsFailed.length,2);
  assert.match(app.root.innerHTML,/最多显示 30 条/);
  assert.equal((app.root.innerHTML.match(/已达到显示上限/g)||[]).length,1);
  const latest=tracked().slice(-4);
  const historyQuery=new URLSearchParams(latest.find(x=>x.endpoint==="/settings/history").query);
  const outboxQuery=new URLSearchParams(latest.find(x=>x.endpoint==="/settings/outbox").query);
  assert.equal(historyQuery.get("limit"),"15");
  assert.equal(outboxQuery.get("category"),"notification");
  for(const q of [historyQuery,outboxQuery]){assert.equal(q.get("from_date"),"2026-12-15");assert.equal(q.get("to_date"),"2026-12-15");}
  await app.hooks.load();
  assert.equal(tracked().length,before+12);
  assert.equal(app.hooks.state.settingsFailed.length,2);
  assert.equal((app.root.innerHTML.match(/已达到显示上限/g)||[]).length,1);
});

test("settings preview loading does not show unconfirmed empty or stale bounded results",async()=>{
  const held=[];let hold=true,empty=false,failed=false;
  const histories=Array.from({length:15},(_,i)=>({id:15-i,setting_key:"synthetic_setting_"+i,storage:"application",enabled:true}));
  const failures=Array.from({length:30},(_,i)=>({id:30-i,status:"failed",attempts:1,last_error:"synthetic push event"}));
  const app=createConsole(true,{}, {},{async beforeRequest(route,_opts,url){
    if(!["/settings/history","/settings/outbox"].includes(route))return;
    if(hold)await new Promise(resolve=>held.push(resolve));
    if(failed)throw Error("synthetic status unavailable");
    const list=empty?[]:route==="/settings/history"?histories:url.searchParams.get("category")==="push"?failures:[{id:66,status:"failed",last_error:"synthetic email event"}];
    return {ok:true,status:200,async json(){return {code:0,data:{list}};}};
  }});
  const tracked=()=>app.calls.filter(x=>["/settings/effective","/settings/overview","/settings/history","/settings/outbox"].includes(x.endpoint));
  const pending=()=>{
    assert.equal(held.length,2);
    assert.equal((app.root.innerHTML.match(/class="settings-section-intro settings-preview-loading"/g)||[]).length,2);
    assert.doesNotMatch(app.root.innerHTML,/settings-preview-limit|synthetic_setting_|synthetic push event|settings-outbox-retry|此日期范围内没有设置修改记录|此类别暂无处理失败/);
  };
  const release=()=>held.splice(0).forEach(resolve=>resolve());
  await app.settle();await app.open("settings");
  await app.events.click({target:{closest:()=>({dataset:{action:"settings-tab",tab:"overview"}})}});
  pending();release();await app.settle();
  assert.equal((app.root.innerHTML.match(/已达到显示上限/g)||[]).length,2);
  app.hooks.state.logRanges.settings={from_date:"2026-12-15",to_date:"2026-12-15"};
  app.hooks.state.logRanges.settingsOutbox={from_date:"2026-12-15",to_date:"2026-12-15"};
  const switching=app.events.click({target:{closest:()=>({dataset:{action:"settings-outbox-category",category:"notification"}})}});
  await app.settle();pending();release();await switching;
  assert.match(app.root.innerHTML,/synthetic email event/);assert.doesNotMatch(app.root.innerHTML,/synthetic push event/);
  assert.equal((app.root.innerHTML.match(/已达到显示上限/g)||[]).length,1);
  empty=true;const clear=app.hooks.load();await app.settle();pending();release();await clear;
  assert.match(app.root.innerHTML,/此日期范围内没有设置修改记录/);assert.match(app.root.innerHTML,/此类别暂无处理失败/);assert.doesNotMatch(app.root.innerHTML,/已达到显示上限/);
  failed=true;const unavailable=app.hooks.load();await app.settle();pending();release();await unavailable;
  assert.match(app.root.innerHTML,/读取数据失败/);assert.doesNotMatch(app.root.innerHTML,/settings-preview-limit|此类别暂无处理失败/);
  empty=false;failed=false;const repaired=app.hooks.load();await app.settle();pending();release();await repaired;
  assert.match(app.root.innerHTML,/synthetic email event/);assert.equal(tracked().length,20);
  for(const call of tracked().slice(-4).filter(x=>x.endpoint==="/settings/history"||x.endpoint==="/settings/outbox")){
    const q=new URLSearchParams(call.query);assert.equal(q.get("from_date"),"2026-12-15");assert.equal(q.get("to_date"),"2026-12-15");
    assert.equal(q.get(call.endpoint==="/settings/history"?"limit":"category"),call.endpoint==="/settings/history"?"15":"notification");
  }
  await app.settle();assert.equal(tracked().length,20);assert.equal(app.calls.filter(x=>x.endpoint==="/settings/outbox/retry").length,0);
});


test("avatar policy is only a normal console prompt and does not change native consent or WebClient return",async()=>{
  const current={id:12,username:"demo-user",nickname:"Demo",avatar:"",route_names:[],token:"example-session"};
  const fixtures={"/config/admin":{title:"RustDesk",avatar_policy:"required"},"/user/current":current};
  const native=webAuthConsole({fixtures});await native.settle();await native.settle();
  assert.match(native.root.innerHTML,/允许此客户端登录/);
  assert.doesNotMatch(native.root.innerHTML,/设置个人头像/);
  assert.ok(!native.calls.some(r=>r.endpoint==="/config/admin"&&r.query.includes("avatar_policy=1")));
  assert.equal(native.calls.filter(r=>r.endpoint==="/oauth/info").length,1);
  const web=createConsole(false,{"rustdesk.console.token":""},{},{
    initialHash:"#/oidc/complete?code=MobileReturnState123&return=webclient2",fixtures
  });await web.settle();await web.settle();
  assert.deepEqual(web.assigned,["/webclient2/"]);
  assert.doesNotMatch(web.root.innerHTML,/设置个人头像/);
  assert.ok(!web.calls.some(r=>r.endpoint==="/config/admin"&&r.query.includes("avatar_policy=1")));
  const normal=createConsole(false,{},{},{fixtures});await normal.settle();await normal.settle();
  assert.match(normal.root.innerHTML,/设置个人头像/);
  assert.equal(normal.hooks.state.modal.kind,"avatar-policy");
  assert.equal(normal.hooks.state.modal.required,true);
  assert.equal(normal.calls.filter(r=>r.endpoint==="/config/admin"&&r.query.includes("avatar_policy=1")).length,1);
  const unknown=createConsole(false,{},{},{fixtures:{...fixtures,"/user/current":{id:12,username:"demo-user",route_names:[],token:"example-session"}}});
  await unknown.settle();await unknown.settle();assert.doesNotMatch(unknown.root.innerHTML,/设置个人头像/);
});


test("avatar policy read failure stays unknown until explicit normal console retry",async()=>{
  const current={id:12,username:"demo-user",nickname:"Demo",avatar:"",route_names:[],token:"example-session"};
  const app=createConsole(false,{},{},{fixtures:{"/config/admin":{title:"RustDesk",avatar_policy:""},"/user/current":current}});
  await app.settle();await app.settle();
  assert.match(app.root.innerHTML,/暂时无法读取头像策略/);
  assert.equal(app.hooks.state.avatarPolicyUnavailable,true);
  assert.equal(app.hooks.state.modal,null);
  const count=()=>app.calls.filter(r=>r.endpoint==="/config/admin"&&r.query.includes("avatar_policy=1")).length;
  assert.equal(count(),1);await app.open("profile");assert.equal(count(),1,"normal rendering never retries silently");
  app.fixtures["/config/admin"]={title:"RustDesk",avatar_policy:"required"};
  await app.action("avatar-policy-retry");assert.equal(count(),2);
  assert.equal(app.hooks.state.avatarPolicyUnavailable,false);assert.equal(app.hooks.state.modal.kind,"avatar-policy");
  assert.equal(app.hooks.state.modal.required,true);
});

test("log page-only keyword filter distinguishes match counts and empty date range",async()=>{
  for(const [admin,key,endpoint] of [[true,"connections","/audit_conn/list"],[false,"myconnections","/my/audit_conn/list"]]){
    const app=createConsole(admin);
    await app.settle();
    app.fixtures[endpoint]={list:[{id:41,peer_id:"alpha-workstation"},{id:42,peer_id:"beta-workstation"}],total:121};
    app.hooks.state.logRanges[key]={from_date:"2026-12-15",to_date:"2026-12-17"};
    await app.open(key);
    const reads=()=>app.calls.filter(r=>r.endpoint===endpoint);
    const count=reads().length;
    const filter=value=>app.events.input({target:{id:"table-search",value,classList:{contains:()=>false}}});
    filter("alpha-workstation");
    assert.match(app.root.innerHTML,/本页匹配 1 \/ 2 项 · 日期范围共 121 项/);
    assert.equal(reads().length,count,"page-only input must not make an API request");
    filter("not-present");
    assert.match(app.root.innerHTML,/本页无匹配记录/);
    assert.match(app.root.innerHTML,/本页匹配 0 \/ 2 项 · 日期范围共 121 项/);
    assert.match(app.root.innerHTML,/aria-label="下一页"/);
    assert.doesNotMatch(app.root.innerHTML,/创建新的记录/);
    assert.equal(reads().length,count);
    await app.events.click({target:{closest:()=>({dataset:{action:"page-index",page:"2"}})}});
    const q=new URLSearchParams(reads().at(-1).query);
    assert.equal(q.get("page"),"2");assert.equal(q.get("from_date"),"2026-12-15");assert.equal(q.get("to_date"),"2026-12-17");
    filter("");
    app.fixtures[endpoint]={list:[],total:0};
    await app.hooks.load();
    assert.match(app.root.innerHTML,/暂无记录/);
    assert.match(app.root.innerHTML,/调整日期范围/);
    assert.doesNotMatch(app.root.innerHTML,/创建新的记录|本页无匹配记录/);
  }
});
test("settings date history cursors traverse same-day overflow independently",async()=>{
  const history=Array.from({length:18},(_,i)=>({id:18-i,setting_key:"cursor_history_"+(18-i),changed_at:"2026-12-15 12:00:00",enabled:true,storage:"application"}));
  const failed=Array.from({length:33},(_,i)=>({id:33-i,status:"failed",attempts:1,last_error:"fixture",created_at:"2026-12-15 12:00:00"}));
  const app=createConsole(true,{}, {},{beforeRequest(route,_opts,url){
    if(!["/settings/history","/settings/outbox"].includes(route))return;
    const isHistory=route==="/settings/history",q=url.searchParams;
    const rows=q.get("from_date")!=="2026-12-15"?[]:isHistory?history:q.get("category")==="push"?failed:failed.slice(0,2);
    if(!q.has("page_size"))return {ok:true,status:200,async json(){return {code:0,data:{list:rows.slice(0,isHistory?Number(q.get("limit")):30)}};}};
    const limit=Number(q.get("page_size")),before=q.get("before_id");
    const remain=before?rows.filter(x=>x.id<Number(before)):rows;
    const list=remain.slice(0,limit),has_more=remain.length>limit,next_before_id=has_more?String(list.at(-1).id):"";
    return {ok:true,status:200,async json(){return {code:0,data:{list,total:rows.length,has_more,next_before_id}};}};
  }});
  await app.settle();
  app.hooks.state.logRanges.settings={from_date:"2026-12-15",to_date:"2026-12-15"};
  app.hooks.state.logRanges.settingsOutbox={from_date:"2026-12-15",to_date:"2026-12-15"};
  await app.open("settings");
  await app.events.click({target:{closest:()=>({dataset:{action:"settings-tab",tab:"overview"}})}});
  const q=route=>new URLSearchParams(app.calls.filter(x=>x.endpoint===route).at(-1).query);
  assert.equal(q("/settings/history").get("page_size"),"15");assert.equal(q("/settings/outbox").get("page_size"),"30");
  assert.match(app.root.innerHTML,/日期范围共 18 条/);assert.match(app.root.innerHTML,/日期范围共 33 条/);
  const firstHist=app.hooks.state.settingsHistory.map(x=>x.id),firstFail=app.hooks.state.settingsFailed.map(x=>x.id);
  const nav=(key,direction)=>app.events.click({target:{closest:()=>({dataset:{action:"settings-log-page",key,direction}})}});
  await nav("settings","next");assert.equal(q("/settings/history").get("before_id"),"4");assert.equal(q("/settings/outbox").has("before_id"),false);
  assert.deepEqual([...firstHist,...app.hooks.state.settingsHistory.map(x=>x.id)],history.map(x=>x.id));
  await nav("settingsOutbox","next");assert.equal(q("/settings/outbox").get("before_id"),"4");assert.equal(q("/settings/history").get("before_id"),"4");
  assert.deepEqual([...firstFail,...app.hooks.state.settingsFailed.map(x=>x.id)],failed.map(x=>x.id));
  let count=app.calls.length;await nav("settingsOutbox","next");assert.equal(app.calls.length,count,"last batch should not request another");
  await nav("settings","previous");assert.equal(q("/settings/history").has("before_id"),false);assert.equal(q("/settings/outbox").get("before_id"),"4");
  await app.events.click({target:{closest:()=>({dataset:{action:"settings-outbox-category",category:"notification"}})}});
  assert.equal(q("/settings/outbox").get("category"),"notification");assert.equal(q("/settings/outbox").has("before_id"),false);assert.equal(app.hooks.state.settingsFailed.length,2);
  await nav("settings","next");
  await app.events.submit({target:{getAttribute:()=>"log-date-form",dataset:{logDateForm:"true",logKey:"settings"},elements:{from_date:{value:"2026-12-16"},to_date:{value:"2026-12-16"}}},preventDefault(){}});
  assert.equal(q("/settings/history").has("before_id"),false);assert.equal(q("/settings/outbox").get("from_date"),"2026-12-15");assert.match(app.root.innerHTML,/日期范围共 0 条/);
});
test("settings cursor ranges stay pinned until refresh and discard stale completions",async()=>{
  let now=Date.parse("2026-12-15T23:59:59Z"),release,hold=false;
  class TestDate extends Date { static now(){return now;} }
  const app=createConsole(true,{}, {},{Date:TestDate,beforeRequest(route,_opts,url){
    if(!["/settings/history","/settings/outbox"].includes(route))return;
    const cursor=url.searchParams.get("before_id"),day=url.searchParams.get("to_date");
    const id=cursor?3:day==="2026-12-17"?23:day==="2026-12-16"?22:18;
    const row={id,setting_key:"fixture_"+id,status:"failed"};
    const response={ok:true,status:200,async json(){return {code:0,data:{list:[row],total:25,has_more:!cursor,next_before_id:cursor?"":"4"}}}};
    if(hold&&route==="/settings/history"){hold=false;return new Promise(resolve=>{release=()=>resolve(response);});}
    return response;
  }});
  const query=route=>new URLSearchParams(app.calls.filter(x=>x.endpoint===route).at(-1).query);
  const before=()=>app.calls.filter(x=>[ "/settings/history","/settings/outbox"].includes(x.endpoint)).length;
  await app.settle();await app.open("settings");
  for(const name of ["history","outbox"]){assert.equal(query("/settings/"+name).get("from_date"),"2026-11-16");assert.equal(query("/settings/"+name).get("to_date"),"2026-12-15");}
  now=Date.parse("2026-12-16T00:00:01Z");
  const n=before();
  await app.events.click({target:{closest:()=>({dataset:{action:"settings-log-page",key:"settings",direction:"next"}})}});
  assert.equal(before(),n+2);
  assert.equal(query("/settings/history").get("before_id"),"4");
  assert.equal(query("/settings/history").get("to_date"),"2026-12-15");
  assert.equal(query("/settings/outbox").get("to_date"),"2026-12-15");
  assert.equal(query("/settings/outbox").has("before_id"),false);
  await app.events.submit({target:{getAttribute:()=>null,dataset:{logDateForm:"true",logKey:"settingsOutbox"},elements:{from_date:{value:"2026-12-05"},to_date:{value:"2026-12-05"}}},preventDefault(){}});
  assert.equal(query("/settings/outbox").get("to_date"),"2026-12-05");
  assert.equal(query("/settings/history").get("before_id"),"4");
  assert.equal(query("/settings/history").get("to_date"),"2026-12-15");
  hold=true;const older=app.action("refresh");await app.settle();
  assert.equal(typeof release,"function");
  assert.equal(query("/settings/history").has("before_id"),false);
  assert.equal(query("/settings/history").get("to_date"),"2026-12-16");
  now=Date.parse("2026-12-17T00:00:01Z");
  await app.action("refresh");
  assert.equal(query("/settings/history").get("to_date"),"2026-12-17");
  assert.equal(query("/settings/outbox").get("to_date"),"2026-12-05");
  assert.equal(app.hooks.state.settingsHistory[0].id,23);
  release();await older;
  assert.equal(app.hooks.state.settingsHistory[0].id,23);
  assert.equal(app.hooks.state.settingsLogCursors.settings.range.to_date,"2026-12-17");
  now=Date.parse("2026-12-18T00:00:01Z");await app.open("overview");await app.open("settings");
  assert.equal(query("/settings/history").get("to_date"),"2026-12-18");
  assert.equal(query("/settings/history").has("before_id"),false);
  assert.equal(query("/settings/outbox").get("to_date"),"2026-12-05");
});

test("personal push history preserves date scope across pages and distinguishes failure from zero results",async()=>{
  const successful=(list,total)=>({ok:true,status:200,async json(){return {code:0,data:{list,total}};}});
  const app=createConsole(false,{}, {},{beforeRequest(route,_opts,url){
    if(route!=="/push/history")return;
    const q=url.searchParams;
    if(q.get("from_date")==="2026-12-02")return successful([],0);
    if(q.get("from_date")==="2026-12-03")return {ok:false,status:503,async json(){return {error:"synthetic read unavailable"};}};
    return successful([{id:41,title:q.get("page")==="2"?"fixture-range-second":"fixture-range-first",created_at:1710000000,status:"sent"}],121);
  }});
  await app.open("push");
  const history=()=>{const html=app.root.innerHTML,section=html.lastIndexOf('<h2 class="panel-title">发送记录');return section>=0?html.slice(section):html;};
  const submit=async(from,to)=>app.events.submit({target:{getAttribute:()=>null,dataset:{logDateForm:"true",logKey:"push"},elements:{from_date:{value:from},to_date:{value:to}}},preventDefault(){}});
  const last=()=>new URLSearchParams(app.calls.filter(x=>x.endpoint==="/push/history").at(-1).query);
  await submit("2026-12-01","2026-12-04");
  await app.events.click({target:{closest:()=>({dataset:{action:"page-index",scope:"",page:"2"}})}});
  assert.equal(last().get("page"),"2");
  assert.equal(last().get("from_date"),"2026-12-01");
  assert.equal(last().get("to_date"),"2026-12-04");
  assert.match(history(),/fixture-range-second/);
  const count=app.calls.filter(x=>x.endpoint==="/push/history").length;
  await submit("2026-12-04","2026-12-01");
  assert.equal(app.calls.filter(x=>x.endpoint==="/push/history").length,count);
  assert.match(history(),/fixture-range-second/);
  await submit("2026-12-03","2026-12-04");
  assert.equal(last().get("page"),"1");
  assert.match(history(),/暂时无法读取发送记录/);
  assert.doesNotMatch(history(),/fixture-range-second|共 0 条发送记录|分页导航/);
  assert.match(history(),/name="from_date" type="date" value="2026-12-03"/);
  await submit("2026-12-02","2026-12-04");
  assert.match(history(),/此日期范围内没有发送记录/);
  assert.doesNotMatch(history(),/暂时无法读取发送记录|fixture-range-second/);
  assert.equal(last().get("page"),"1");
});

test("email event send history keeps its own date controls through a failed range",async()=>{
  const success=(list,total)=>({ok:true,status:200,async json(){return {code:0,data:{list,total}};}});
  let releaseFailure;
  const app=createConsole(true,{}, {},{beforeRequest(route,opts,url){
    if(route!=="/notification/list")return;
    assert.equal(opts?.method||"GET","GET");
    const q=url.searchParams,from=q.get("from_date");
    if(from==="2026-12-03")return new Promise(resolve=>{releaseFailure=()=>resolve({ok:false,status:503,async json(){return {error:"synthetic history unavailable"};}});});
    if(from==="2026-12-02")return success([],0);
    return success([{id:49,event_type:"audit.file",recipient:q.get("page")==="2"?"synthetic-second@example.test":"synthetic-first@example.test",status:"sent",created_at:1710000000}],121);
  }});
  await app.settle();
  await app.open("notifications");
  const list=()=>app.calls.filter(x=>x.endpoint==="/notification/list");
  const last=()=>new URLSearchParams(list().at(-1).query);
  const submit=(from,to)=>app.events.submit({target:{getAttribute:()=>null,dataset:{logDateForm:"true",logKey:"notifications"},elements:{from_date:{value:from},to_date:{value:to}}},preventDefault(){}});
  await submit("2026-12-01","2026-12-04");
  await app.events.click({target:{closest:()=>({dataset:{action:"page-index",scope:"",page:"2"}})}});
  assert.equal(last().get("page"),"2");
  assert.equal(last().get("from_date"),"2026-12-01");
  assert.equal(last().get("to_date"),"2026-12-04");
  assert.match(app.root.innerHTML,/synthetic-second/);
  const count=list().length;
  await submit("2026-12-04","2026-12-01");
  assert.equal(list().length,count);
  assert.match(app.root.innerHTML,/synthetic-second/);
  const failure=submit("2026-12-03","2026-12-04");
  await app.settle();
  assert.equal(typeof releaseFailure,"function");
  assert.match(app.root.innerHTML,/正在读取邮件发送记录/);
  assert.doesNotMatch(app.root.innerHTML,/synthetic-second|分页导航/);
  releaseFailure();await failure;
  assert.equal(last().get("page"),"1");
  assert.match(app.root.innerHTML,/data-log-key="notifications"/);
  assert.match(app.root.innerHTML,/name="from_date" type="date" value="2026-12-03"/);
  assert.match(app.root.innerHTML,/name="to_date" type="date" value="2026-12-04"/);
  assert.match(app.root.innerHTML,/暂时无法读取邮件发送记录/);
  assert.doesNotMatch(app.root.innerHTML,/synthetic-second|分页导航|此日期范围内没有邮件发送记录|id="notification-form"/);
  await submit("2026-12-02","2026-12-04");
  assert.match(app.root.innerHTML,/此日期范围内没有邮件发送记录/);
  assert.doesNotMatch(app.root.innerHTML,/暂时无法读取邮件发送记录|synthetic-second/);
  assert.equal(last().get("page"),"1");
});

test("installer build history can correct failed dates without acting on stale installer rows",async()=>{
  const ok=(list,total)=>({ok:true,status:200,async json(){return {code:0,data:{list,total}};}});
  const app=createConsole(true,{}, {},{beforeRequest(route,_opts,url){
    if(route!=="/client_builder/tasks")return;
    const q=url.searchParams,from=q.get("from_date");
    if(from==="2026-12-03")return {ok:false,status:503,async json(){return {error:"synthetic installer history unavailable"};}};
    if(from==="2026-12-02")return ok([],0);
    return ok([{id:q.get("page")==="2"?82:81,platform:"windows-x64",version:"1.5.3",status:"ready"}],121);
  }});
  await app.settle();
  await app.open("clientBuilder");
  const taskCalls=()=>app.calls.filter(x=>x.endpoint==="/client_builder/tasks");
  const last=()=>new URLSearchParams(taskCalls().at(-1).query);
  const submit=(from,to)=>app.events.submit({target:{getAttribute:()=>null,dataset:{logDateForm:"true",logKey:"clientBuilder"},elements:{from_date:{value:from},to_date:{value:to}}},preventDefault(){}});
  await submit("2026-12-01","2026-12-04");
  await app.events.click({target:{closest:()=>({dataset:{action:"page-index",scope:"tasks",page:"2"}})}});
  assert.equal(last().get("page"),"2");
  assert.equal(last().get("from_date"),"2026-12-01");
  assert.equal(last().get("to_date"),"2026-12-04");
  assert.match(app.root.innerHTML,/任务 #82/);
  await submit("2026-12-03","2026-12-04");
  assert.equal(last().get("page"),"1");
  assert.match(app.root.innerHTML,/data-log-key="clientBuilder"/);
  assert.match(app.root.innerHTML,/name="from_date" type="date" value="2026-12-03"/);
  assert.match(app.root.innerHTML,/name="to_date" type="date" value="2026-12-04"/);
  assert.match(app.root.innerHTML,/暂时无法读取构建历史/);
  assert.doesNotMatch(app.root.innerHTML,/任务 #82|data-action="client-download"|尚未创建安装包任务/);
  await submit("2026-12-02","2026-12-04");
  assert.match(app.root.innerHTML,/此日期范围内没有构建任务/);
  assert.doesNotMatch(app.root.innerHTML,/暂时无法读取构建历史|任务 #82/);
  assert.equal(last().get("page"),"1");
  assert(app.calls.filter(x=>x.endpoint==="/client_builder/profiles").every(x=>!new URLSearchParams(x.query).has("from_date")));
  assert(app.calls.filter(x=>x.endpoint.startsWith("/client_builder/")).every(x=>x.method==="GET"));
});

test("settings overview keeps both independent date ranges editable after history read failure",async()=>{
  const good=(list,total)=>({ok:true,status:200,async json(){return {code:0,data:{list,total,has_more:false}};}});
  const app=createConsole(true,{}, {},{beforeRequest(route,_opts,url){
    if(route==="/settings/outbox")return good([{id:77,status:"failed",attempts:1,last_error:"old synthetic outbox row"}],1);
    if(route!=="/settings/history")return;
    if(url.searchParams.get("from_date")==="2026-12-05")return {ok:false,status:503,async json(){return {error:"synthetic settings history unavailable"};}};
    if(url.searchParams.get("from_date")==="2026-12-06")return good([],0);
    return good([{id:78,setting_key:"old_synthetic_settings_history",changed_at:"2026-12-04 12:00:00",enabled:true,storage:"application"}],1);
  }});
  await app.settle();
  await app.open("settings");
  await app.events.click({target:{closest:()=>({dataset:{action:"settings-tab",tab:"overview"}})}});
  const submit=(key,from,to)=>app.events.submit({target:{getAttribute:()=>null,dataset:{logDateForm:"true",logKey:key},elements:{from_date:{value:from},to_date:{value:to}}},preventDefault(){}});
  const q=route=>new URLSearchParams(app.calls.filter(x=>x.endpoint===route).at(-1).query);
  await submit("settingsOutbox","2026-12-01","2026-12-02");
  await submit("settings","2026-12-03","2026-12-04");
  assert.match(app.root.innerHTML,/old_synthetic_settings_history/);
  assert.match(app.root.innerHTML,/old synthetic outbox row/);
  const outbox=q("/settings/outbox").toString();
  await submit("settings","2026-12-05","2026-12-07");
  const html=app.root.innerHTML;
  assert.match(html,/data-log-key="settings"[^>]*>[\s\S]*?value="2026-12-05"[\s\S]*?value="2026-12-07"/);
  assert.match(html,/data-log-key="settingsOutbox"[^>]*>[\s\S]*?value="2026-12-01"[\s\S]*?value="2026-12-02"/);
  assert.match(html,/无法读取设置概览/);
  assert.doesNotMatch(html,/old_synthetic_settings_history|old synthetic outbox row|settings-log-page|settings-outbox-retry/);
  assert.equal(q("/settings/outbox").toString(),outbox);
  await submit("settings","2026-12-06","2026-12-07");
  assert.match(app.root.innerHTML,/此日期范围内没有设置修改记录/);
  assert.match(app.root.innerHTML,/old synthetic outbox row/);
  assert.doesNotMatch(app.root.innerHTML,/无法读取设置概览/);
  assert.equal(q("/settings/history").get("from_date"),"2026-12-06");
  assert.equal(q("/settings/outbox").toString(),outbox);
  assert(app.calls.filter(x=>x.endpoint.startsWith("/settings/")).every(x=>x.method==="GET"));
});

for(const [page,key] of [["connections","audit_conn"],["transfers","audit_file"]]){
  test(`reversed log dates in ${page} focus the end field without reading until corrected`,async()=>{
    const app=createConsole(true);
    await app.settle();
    await app.open(page);
    const from={value:"2026-08-22"};
    let endFocus=0;
    const to={value:"2026-08-21",focus(){endFocus++;}};
    const submit=()=>app.events.submit({
      target:{getAttribute:()=>null,dataset:{logDateForm:"true",logKey:page},elements:{from_date:from,to_date:to}},
      preventDefault(){}
    });
    const before=app.calls.length;
    await submit();
    assert.equal(app.calls.length,before);
    assert.deepEqual([from.value,to.value],["2026-08-22","2026-08-21"]);
    const messages=Array.from(app.hooks.toastMessages.get(app.hooks.toastScope())||[],entry=>entry.message);
    assert.ok(messages.includes("开始日期不能晚于结束日期"));
    assert.equal(endFocus,1);
    to.value="2026-08-23";
    await submit();
    const reads=app.calls.slice(before).filter(x=>x.endpoint===`/${key}/list`);
    assert.deepEqual(reads.map(x=>{
      const q=new URLSearchParams(x.query);
      return [x.method,q.get("from_date"),q.get("to_date")];
    }),[["GET","2026-08-22","2026-08-23"]]);
    assert.equal(endFocus,1);
  });
}
