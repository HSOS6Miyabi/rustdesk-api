"use strict";

const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const http = require("node:http");
const { chromium } = require("playwright");

let browser, server, baseUrl;
const assetRoot = __dirname;
let deviceGroupBatchPayload=null;
let uploadedAvatar=null;
const avatarVersion="/avatar/3/"+"a".repeat(48)+".webp";

function answer(res, data) {
  res.writeHead(200, {"Content-Type":"application/json; charset=utf-8","Cache-Control":"no-store"});
  res.end(JSON.stringify({code:0, data}));
}

function serve(req, res) {
  const requestUrl = new URL(req.url, "http://127.0.0.1");
  const pathname = requestUrl.pathname;
  if(pathname.startsWith("/api/admin/")){
    const route = pathname.slice("/api/admin".length);
    const isAdmin = req.headers["api-token"] === "admin-token";
    if(route==="/oidc/auth-query"){
      const code=requestUrl.searchParams.get("code");
      if(code==="MobileExpiredState1234"){
        res.writeHead(200,{"Content-Type":"application/json; charset=utf-8"});
        res.end(JSON.stringify({code:101,message:"授权状态已过期"}));
        return;
      }
      if(["MobileCallbackState12345","MobileReturnState12345"].includes(code)){
        return answer(res,{token:"mobile-sso-token",username:"mobile-user",route_names:[]});
      }
      res.writeHead(200,{"Content-Type":"application/json; charset=utf-8"});
      res.end(JSON.stringify({code:101,message:"授权状态无效"}));
      return;
    }
    if(route==="/login"){
      let payload="";
      req.on("data",chunk=>payload+=chunk.toString());
      req.on("end",()=>{
        const input=JSON.parse(payload||"{}");
        if(input.type==="tfa_code"||input.type==="email_code"){
          return answer(res,{username:"admin",nickname:"Admin",route_names:["*"],token:"admin-token"});
        }

        if(input.username==="email-user"){
          return answer(res,{type:"email_check",tfa_type:"email_check",secret:"email-verification-challenge",user:{name:input.username,email:"email-user@example.test"}});
        }
        return answer(res,{type:"tfa_check",tfa_type:"tfa_check",secret:"temporary-challenge",user:{name:input.username}});
      });
      return;
    }
    if(route==="/mfa/status")return answer(res,{enabled:false,pending:false,remaining_recovery_codes:0});
    if(route==="/passkey/list")return answer(res,{list:[{id:12,name:"工作电脑",created_at:"2026-11-12 09:00:00",last_used_at:0}],total:1});
    if(route==="/passkey/revoke")return answer(res,{});

    if(route==="/mfa/email/status")return answer(res,{enabled:false,email:"owner@example.test",mail_configured:true});
    if(route==="/mfa/email/setup")return answer(res,{sent:true,expires_in_seconds:86400});
    if(route==="/mfa/email/disable")return answer(res,{});

    if(route==="/mfa/setup")return answer(res,{
      secret:"ABCDEFGHIJKLMNOPQRSTUVWXYZ234567",uri:"otpauth://totp/RustDesk%20OSS%20API?secret=ABCDEFGHIJKLMNOPQRSTUVWXYZ234567",expires_at:1910000000
    });
    if(route==="/mfa/enable")return answer(res,{recovery_codes:[
      "A1111111111111111111","B2222222222222222222","C3333333333333333333",
      "D4444444444444444444","E5555555555555555555","F6666666666666666666"
    ]});
    if(route==="/mfa/disable"||route==="/mfa/recovery/regenerate")return answer(res,{recovery_codes:[]});
    if(route==="/config/admin")return answer(res, {title:"RustDesk 浏览器测试"});
    if(route==="/config/server")return answer(res,{id_server:"desk.example.test:21116",key:"public-key-example"});
    if(route==="/settings/effective")return answer(res,{
      bootstrap_version:0,database_version:1,items:[
        {key:"app.register",name:"开放注册",description:"允许新用户自行注册",
          category:"账户与安全",environment:"RUSTDESK_API_APP_REGISTER",
          value_type:"bool",current_value:"true",source:"环境变量",
          override_enabled:false,bootstrap:false,active:true,requires_restart:true},
        {key:"jwt.key",name:"JWT 签名密钥",description:"签名登录令牌",
          category:"令牌",environment:"RUSTDESK_API_JWT_KEY",
          value_type:"string",sensitive:true,configured:true,current_value:"",
          source:"环境变量",override_enabled:false,bootstrap:true,active:true,requires_restart:true},
        {key:"gorm.max-open-conns",name:"数据库最大连接数",description:"数据库连接池的连接上限",
          category:"数据库",environment:"RUSTDESK_API_GORM_MAX_OPEN_CONNS",
          value_type:"int",current_value:"4",source:"配置文件",
          override_enabled:false,bootstrap:true,active:true,requires_restart:true}
      ]
    });
    if(route==="/settings/overview")return answer(res,{
      summary:{
        push_channels:1,device_policies:2,access_rules:1,relay_nodes:1,
        smtp_settings:{enabled:true,host:"smtp.example.test",port:587,sender_email:"alerts@example.test"},
        notification_settings:{enabled:true,events:"login.failure",recipients:"alerts@example.test"},
        audit_retention:{connection_days:90,login_days:30}
      },outbox:{push:{pending:0,failed:1},notification:{pending:0,failed:0}}
    });
    if(route==="/settings/history")return answer(res,{list:[]});
    if(route==="/settings/outbox")return answer(res,{list:[
      {id:requestUrl.searchParams.get("category")==="notification"?58:47,
        status:"failed",attempts:8,last_error:"temporary delivery preparation failure"}
    ]});
    if(route==="/settings/validate")return answer(res,{valid:true});
    if(route==="/settings/overrides"||route==="/settings/overrides/reset")return answer(res,{saved:true});

    if(route==="/password/forgot"||route==="/password/reset")return answer(res,{});
    if(route==="/user/avatar"){
      if(req.method==="DELETE"){uploadedAvatar=null;return answer(res,{avatar:""});}
      if(req.method==="POST"){
        const chunks=[];req.on("data",chunk=>chunks.push(chunk));
        req.on("end",()=>{uploadedAvatar=Buffer.concat(chunks);answer(res,{avatar:avatarVersion});});
        return;
      }
    }
    if(route==="/my/directory/avatars")return answer(res,{list:[]});
    if(route==="/user/current")return answer(res, {
      id:isAdmin?1:3,username:isAdmin?"admin":"owner",nickname:isAdmin?"Administrator":"Owner",avatar:uploadedAvatar?avatarVersion:"",
      route_names:isAdmin?["*"]:(req.headers["api-token"]==="delegated-token"?["users.view","devices.view"]:[]),token:req.headers["api-token"]
    });
    if(route==="/contact/list")return answer(res, {
      outgoing:[{user_id:11,username:"alice",nickname:"Alice"}],
      incoming:[{user_id:12,username:"bob",nickname:"Bob"}]
    });
    if(route==="/my/directory/users")return answer(res,{list:[
      {id:11,username:"alice",nickname:"Alice"},
      {id:3,username:"owner",nickname:"Owner"}
    ],total:2});
    if(route==="/my/directory/user")return answer(res,
      requestUrl.searchParams.get("id")==="alice"?{id:11,username:"alice",nickname:"Alice"}:
      {id:3,username:"owner",nickname:"Owner"});
    if(route==="/my/directory/devices")return answer(res,{list:[
      {row_id:101,id:"office",alias:"Office",hostname:"办公电脑",user_id:3,owned:true},
      {row_id:505,id:"shared-desk",alias:"Shared Desk",hostname:"实验室电脑",
        owner_username:"alice",user_id:11,owned:false}
    ],total:2});
    if(route==="/my/directory/device"){
      if(requestUrl.searchParams.get("id")==="shared-desk")return answer(res,{
        row_id:505,id:"shared-desk",alias:"Shared Desk",hostname:"实验室电脑",
        user_id:11,owner_username:"alice",owned:false,last_online_time:1710000000
      });
      return answer(res,{row_id:101,id:"office",alias:"Office",hostname:"办公电脑",
        user_id:3,owner_username:"owner",owned:true,last_online_time:1710000000});
    }
    if(route==="/my/group/list")return answer(res, {
      list:[{id:7,name:"我的家庭设备",type:3,owner_user_id:3},{id:8,name:"已加入的群组",type:2,owner_user_id:11}],total:2
    });
    if(route==="/group/list"){
      if(requestUrl.searchParams.get("sort_by")==="name"){
        const pageIndex=Number(requestUrl.searchParams.get("page")||1);
        const dir=requestUrl.searchParams.get("sort_dir");
        const alphabet=Array.from({length:23},(_,i)=>String.fromCharCode(65+i)+" Group");
        if(dir==="desc")alphabet.reverse();
        return answer(res,{list:alphabet.slice((pageIndex-1)*20,pageIndex*20).
          map((name,i)=>({id:i+100+pageIndex*20,name,type:1})),total:23});
      }
      return answer(res,{
        list:[{id:1,name:"系统分组",type:1,owner_user_id:0},
          {id:2,name:"帮助台用户组",type:1,owner_user_id:0},
          {id:3,name:"研究人员组",type:1,owner_user_id:0}],total:3
      });
    }
    if(route==="/device_group/devices")return answer(res,{list:[
      {row_id:501,id:"lab-workstation-1",alias:"实验室工作站 01",hostname:"LAB-01",os:"Windows 11",username:"student",group_id:3,last_online_time:1794864000},
      {row_id:502,id:"lab-server-2",alias:"实验室服务器",hostname:"LAB-SRV",os:"Linux",username:"service",group_id:3,last_online_time:1794864000}
    ],total:2});
    if(route==="/device_group/devices/batch"){
      let body="";req.on("data",chunk=>body+=chunk.toString());
      req.on("end",()=>{deviceGroupBatchPayload=JSON.parse(body||"{}");answer(res,{updated:deviceGroupBatchPayload.peer_row_ids.length});});
      return;
    }
    if(route==="/device_group/list")return answer(res,{
      list:[{id:3,name:"实验室设备组",device_count:2,policy_name:"实验室安全策略",control_role_name:"设备控制角色",created_at:"2026-10-02 08:00:00"}],total:1
    });
    if(route==="/audit_conn/list")return answer(res,{list:[
      {id:21,peer_id:"managed-desk",from_peer:"helpdesk",note:"现场支持",created_at:1710000000}
    ],total:1});
    if(route==="/audit_conn/note")return answer(res,{});
    if(route==="/my/audit_conn/list")return answer(res, {
      list:[{id:1,from_peer:"123456",from_device_name:"办公电脑",from_account:"owner",
        peer_id:"654321",to_device_name:"家庭电脑",to_account:"alice",direction:"outgoing",created_at:1710000000}],total:1
    });
    if(route==="/my/audit_file/list")return answer(res, {
      list:[{id:2,from_peer:"123456",from_account:"owner",
        peer_id:"654321",to_account:"alice",path:"/files/report.pdf",direction:"outgoing"}],total:1
    });
    if(route==="/invite/list")return answer(res,{list:[
      {id:17,email:"new.member@example.test",group_id:1,expires_at:1910000000,accepted_at:0,revoked_at:0}
    ],total:1});
    if(route==="/invite/create"||route==="/invite/revoke"||route==="/invite/accept")return answer(res,{});
    if(route==="/admin_role/list")return answer(res,{list:[
      {id:13,name:"Device support viewers",permissions:"devices.view",scope_type:"global",scope_id:0,enabled:true}
    ],total:1});
    if(route==="/admin_role_assignment/list")return answer(res,{list:[
      {id:21,user_id:3,role_id:13}
    ],total:1});
    if(["/admin_role/create","/admin_role/update","/admin_role/delete",
      "/admin_role_assignment/create","/admin_role_assignment/update","/admin_role_assignment/delete"].includes(route)){
      return answer(res,{});
    }
    if(route==="/access_rule/list")return answer(res,{list:[
      {id:18,name:"Helpdesk access",source_type:"group",source_id:2,target_type:"device_group",target_id:"3",effect:"allow",enabled:true}
    ],total:1});
    if(["/access_rule/create","/access_rule/update","/access_rule/delete"].includes(route))return answer(res,{});
    if(route==="/control_role/list")return answer(res,{list:[
      {id:7,name:"Helpdesk role",keyboard:1,clipboard:2,file:1,terminal:1}
    ],total:1});
    if(route==="/control_assignment/list")return answer(res,{list:[
      {id:5,target_type:"device",target_id:"desk-001",role_id:7}
    ],total:1});
    if(["/control_role/create","/control_role/update","/control_role/delete",
      "/control_assignment/create","/control_assignment/update","/control_assignment/delete"].includes(route)){
      return answer(res,{});
    }
    if(route==="/relay/list")return answer(res,{list:[
      {id:10,name:"East site",address:"relay-east.example.test:21117",
       subnets:"203.0.113.0/24",countries:"JP",priority:10,enabled:true}
    ],total:1});
    if(route==="/relay/create"||route==="/relay/update"||route==="/relay/delete")return answer(res,{});
    if(route==="/notification/settings")return answer(res,{
      settings:{enabled:true,recipients:"staff@example.test",events:"login.failure,deployment.changed,audit.file"},
      catalog:["audit.file","deployment.changed","login.failure","session.disconnect_requested","session.ended"]
    });
    if(route==="/notification/list")return answer(res,{
      list:[
        {id:10,event_type:"deployment.changed",recipient:"staff@example.test",
          status:"sent",attempts:1,sent_at:1731000000,last_error:""},
        {id:11,event_type:"audit.file",recipient:"staff@example.test",
          status:"failed",attempts:3,sent_at:0,last_error:"temporary SMTP failure"}
      ],total:2
    });
    if(route==="/notification/retry")return answer(res,{});
    if(route==="/geoip/lookup")return answer(res,{
      locations:{"10.0.0.5":"局域网地址","192.0.2.1":"位置未知","127.0.0.1":"本地回环地址",
        "221.11.67.245":"中国 · 陕西 · 西安 · 雁塔区"},
      device_status:{"office":true,"home-remote":false,"654321":true,"123456":false,
        "managed-desk":false,"helpdesk":true,"desk-001":true,"support-123456":true},
      device_names:{"office":"Office","home-remote":"Home PC","654321":"家庭电脑","123456":"办公电脑",
        "managed-desk":"Managed desk","helpdesk":"Helpdesk","desk-001":"Desk 001","support-123456":"Remote support PC"},
      database_ready:false
    });
    if(route==="/push/events")return answer(res,[
      {code:"device.online",name:"设备上线"},
      {code:"device.offline",name:"设备离线"},
      {code:"connection.started",name:"远程连接建立"}
    ]);
    if(route==="/push/channels"){
      if(req.method==="POST")return answer(res,{id:42,name:"新通知",enabled:true});
      return answer(res,{list:[{
        id:5,kind:"messagepusher",name:"家庭通知",enabled:true,
        base_url:"https://push.example.test",api_key_configured:true,
        events:["device.offline"]
      }]});
    }
    if(route==="/push/history")return answer(res,{list:[
      {id:23,title:"[RustDesk · 设备上线] 家庭电脑",event_type:"device.online",status:"sent",attempts:1,created_at:1710000000}
    ],total:1});
    if(route==="/push/channels/test"||route==="/push/history/retry")return answer(res,{status:"queued"});
    if(route==="/push/channels/delete")return answer(res,{});

    if(route==="/client_builder/versions")return answer(res,{list:[
      {version:"1.5.3",platforms:["windows-x64","windows-arm64","linux-x64","linux-arm64","macos-x64","macos-arm64"]},
      {version:"1.4.5",platforms:["windows-x64","linux-x64","linux-arm64","macos-x64","macos-arm64"]}
    ]});
    if(route==="/client_builder/profiles"){
      if(req.method==="POST")return answer(res,{id:3});
      return answer(res,{list:[
        {id:2,name:"Office Windows",platform:"windows-x64",version:"1.5.1",
          host:"desk.example.test:21116",
          public_key:"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
          api_server:"https://desk.example.test",relay_server:"relay.example.test:21117"}
      ],total:1});
    }
    if(route==="/client_builder/tasks"){
      if(req.method==="POST")return answer(res,{id:7,status:"pending"});
      return answer(res,{list:[
        {id:5,profile_id:2,platform:"windows-x64",version:"1.5.1",
          status:"ready",filename:"rustdesk-licensed-fixture.exe",bytes:26211184},
        {id:6,profile_id:2,platform:"windows-x64",version:"1.5.1",
          status:"failed",error:"connection unavailable"}
      ],total:2});
    }
    if(route==="/client_builder/tasks/retry"||route==="/client_builder/profiles/delete")return answer(res,{});
    if(route==="/mail/settings")return answer(res,{enabled:true,host:"smtp.example.test",port:587,security:"starttls",sender_email:"support@example.test",sender_name:"Support",password_configured:true});
    if(route==="/mail/test")return answer(res,{sent:true});
    if(route==="/api_token/list")return answer(res,{list:[],total:0});
    if(route==="/api_token/create")return answer(res,{id:8,prefix:"rdapi_example",token:"rdapi_example-secret-value"});
    if(route==="/api_token/delete")return answer(res,{});
    if(route==="/session/list")return answer(res, {list:[
      {id:4,device_id:"support-123456",to_device_name:"Remote support PC",to_account:"support-owner",to_user_id:3,
        from_peer:"support-654321",from_device_name:"Technician PC",from_account:"technician",from_user_id:11,
        from_name:"operator",ip:"221.11.67.245",participant_recorded:true,conn_id:41,last_seen_at:1710000000}
    ],total:1});
    if(route==="/session/disconnect")return answer(res, {status:"pending"});
    if(route==="/session/disconnect/list")return answer(res, {list:[
      {id:3,device_id:"support-123456",conn_id:40,requested_by:3,status:"completed",created_at:1710000000}
    ],total:1});
    if(route==="/my/session/list")return answer(res,{list:[
      {id:51,device_id:"office",conn_id:301,last_seen_at:1794455000}
    ],total:1});
    if(route==="/my/session/disconnect/list")return answer(res,{list:[
      {id:52,device_id:"office",conn_id:299,status:"completed",created_at:1794400000}
    ],total:1});
    if(route==="/my/session/disconnect")return answer(res,{status:"pending"});
    if(route==="/my/user_token/list")return answer(res,{list:[
      {id:61,user_id:3,username:"owner",client:"webadmin",platform:"windows",login_ip:"192.0.2.1",
        device_id:"office",device_uuid:"owner-uuid",active:true,current:false,created_at:"2026-11-12 13:00:00",expired_at:1920000000}
    ],total:1});
    if(route==="/user_token/list")return answer(res,{list:[
      {id:61,user_id:3,username:"owner",client:"webadmin",platform:"windows",login_ip:"192.0.2.1",
        device_id:"office",device_uuid:"owner-uuid",active:true,current:false,created_at:"2026-11-12 13:00:00",expired_at:1920000000}
    ],total:1});
    if(route==="/my/user_token/revoke"||route==="/user_token/delete")return answer(res,{});
    if(route==="/rustdesk/execute"){
      let payload="";
      req.on("data",chunk=>payload+=chunk.toString());
      req.on("end",()=>{
        const action=JSON.parse(payload||"{}");
        const data=action.cmd==="usage"?{kind:"usage",summary:"共 1 条记录",count:1,
          rows:[{address:"192.0.2.5",seconds:"80",megabytes:"12.5",peak_kbps:"160",
            average_kbps:"40",current_kbps:"25"}]}:
          action.cmd==="always-use-relay"?{kind:"boolean",summary:"当前设置已启用",active:true}:
          action.cmd==="limit-speed"?{kind:"metric",summary:"服务器当前设置",value:12.5,unit:"Mb/s"}:
          {kind:"list",summary:"共 2 条记录",count:2,rows:[
            {address:"relay-1.example.test:21117"},{address:"relay-2.example.test:21117"}]};
        answer(res,data);
      });
      return;
    }
    if(route==="/my/address_book/import"||route==="/address_book/import")return answer(res,{created:1,updated:0});
    if(route==="/my/address_book/export"||route==="/address_book/export"){
      res.writeHead(200,{"Content-Type":"text/csv; charset=utf-8",
        "Content-Disposition":"attachment; filename=rustdesk-addressbook.csv"});
      res.end("id,alias\nbackup-001,测试设备\n");
      return;
    }
    if(route==="/device_deployment/list")return answer(res,{list:[
      {id:8,device_id:"office",status:"approved",owner_user_id:3},
      {id:9,device_id:"home-remote",status:"revoked",owner_user_id:3}
    ],total:2});
    if(route==="/device_deployment/batchStatus")return answer(res,{updated:1});
    if(route==="/my/address_book_collection/list")return answer(res,{list:[{id:4,name:"个人地址簿",user_id:3}],total:1});
    if(route==="/my/address_book_collection_rule/batch")return answer(res,{updated:1});
    if(route==="/my/address_book/trash/batchRestore"||route==="/my/address_book/trash/batchPurge")return answer(res,{updated:1});
    if(route==="/my/address_book/trash/list")return answer(res,{list:[
      {row_id:13,id:"deleted-desk-001",alias:"Former desk",collection_id:0,deleted_at:1710000000}
    ],total:1});
    if(route==="/my/address_book/trash/restore"||route==="/my/address_book/trash/purge")return answer(res,{});
    if(route==="/my/login_log/list")return answer(res, {list:[{id:9,ip:"10.0.0.5",platform:"Windows",created_at:1710000000}],total:1});
    if(route==="/peer/list"||route==="/my/peer/list")return answer(res,{
      list:[{row_id:101,id:"office",hostname:"办公电脑",os:"Windows 11",group_id:0,last_online_ip:"10.0.0.5"},
        {row_id:102,id:"home-remote",hostname:"家庭电脑",os:"Linux",group_id:2,last_online_ip:"127.0.0.1"}],
      total:2
    });
    if(route==="/user/mfa/reset")return answer(res,{});
    if(route==="/user/detail/3")return answer(res,{id:3,username:"owner",nickname:"Owner",email:"owner@example.test",status:1,group_id:1,is_admin:false});
    if(route==="/user/relations/3")return answer(res,{
      groups:[{id:1,name:"默认组",type:1},{id:2,name:"技术支持组",type:2}],
      devices:[{id:"office",alias:"办公电脑",hostname:"workstation",os:"Windows"},
        {id:"home-remote",alias:"家庭电脑",os:"Linux"}],device_total:2
    });
    if(route==="/group/detail/1")return answer(res,{id:1,name:"默认组",type:1});
    if(route==="/group/detail/2")return answer(res,{id:2,name:"技术支持组",type:2});
    if(route==="/group/members")return answer(res,{user_ids:[3],users:[{id:3,username:"owner",nickname:"Owner"}]});
    if(route==="/user/list"){
      const keyword=String(requestUrl.searchParams.get("keyword")||"").toLowerCase();
      return answer(res,{
        list:keyword.includes("alice")?
          [{id:11,username:"alice",nickname:"Alice",email:"alice@example.test",status:1,group_id:1}]:
          [{id:3,username:"owner",nickname:"Owner",status:1,group_id:1}],
        total:1
      });
    }
    if(route==="/my/group/members")return answer(res, {
      user_ids:[3,11],users:[{id:3,username:"owner",nickname:"Owner"},{id:11,username:"alice",nickname:"Alice"}]
    });
    if(route==="/my/group/anchors")return answer(res, {
      user_ids:[11],users:[{id:11,username:"alice",nickname:"Alice"}]
    });
    if(route==="/shared_devices/sources")return answer(res, {sources:[]});
    if(route==="/shared_devices/list")return answer(res, {list:[],total:0});
    if(route==="/device_policy/list")return answer(res,{list:[
      {id:21,name:"办公设备",id_whitelist:"desk-*",ip_whitelist:"192.0.2.0/24",enable_webrtc:false,trust_duration_days:30}
    ],total:1});
    if(route==="/device_policy/assignment/list")return answer(res,{list:[
      {id:7,device_id:"desk-001",policy_id:21}
    ],total:1});
    if(route==="/my/audit_alarm/list")return answer(res,{list:[
      {id:5,typ:10,peer_id:"desk-001",conn_id:12,info:'{"id":"visitor"}'}
    ],total:1});
    if(route==="/audit_alarm/list")return answer(res,{list:[
      {id:5,typ:10,peer_id:"desk-001",to_user_id:3,conn_id:12}
    ],total:1});
    if(route==="/audit_operation/list")return answer(res,{list:[
      {id:6,account:"admin",method:"POST",path:"/api/admin/group/create",client_ip:"192.0.2.1",success:true}
    ],total:1});
    if(route==="/audit/cleanup/preview")return answer(res,{
      items:[{kind:"connection",name:"远程连接记录",eligible:2,retention_days:90}],total:2
    });
    if(route==="/audit/cleanup")return answer(res,{items:[],deleted:2});
    if(route==="/audit/retention")return answer(res,{
      connection_days:90,file_days:30,alarm_days:180,login_days:90,operation_days:180,
      disconnect_days:30,settings_history_days:30,server_log_days:30
    });
    if(route==="/login-options")return answer(res, {ops:[],need_captcha:false,disable_pwd:false});
    return answer(res, {list:[],total:0});
  }

  if(pathname==="/webclient2/"||["/webclient2/index.html","/webclient2/app.js","/webclient2/style.css"].includes(pathname)){
    const filename=pathname.endsWith("/")?"index.html":pathname.slice("/webclient2/".length);
    const mime=filename.endsWith(".js")?"application/javascript":filename.endsWith(".css")?"text/css":"text/html";
    res.writeHead(200,{"Content-Type":mime+"; charset=utf-8","Cache-Control":"no-store"});
    res.end(fs.readFileSync(path.join(assetRoot,"../web2",filename)));
    return;
  }
  if(pathname==="/webclient-config/index.js"){
    res.writeHead(200,{"Content-Type":"application/javascript; charset=utf-8","Cache-Control":"no-store"});
    res.end([
      'localStorage.setItem("api-server",location.origin);window.ws_host="127.0.0.1";window.webclient_magic_queryonline=false;',
      'window.__rdBridgeCalls=[];',
      'for(const name of ["setByName","getByName","init","reloadShortcuts"]){let fn;',
      'Object.defineProperty(window,name,{configurable:true,get(){return fn},set(next){',
      'fn=typeof next==="function"?(...args)=>{const command=String(args[0]||"");',
      'if(window.__rdBridgeCalls.length<250)window.__rdBridgeCalls.push([name,command,',
      '/login|password|token|key/i.test(command)?"[hidden]":String(args[1]||"").slice(0,100)]);',
      'return next(...args)}:next;}});}'
    ].join("\n"));
    return;
  }
  if(pathname==="/webclient/"||pathname.startsWith("/webclient/")){
    const resource=pathname.slice("/webclient/".length)||"index.html";
    const root=path.resolve(assetRoot,"../web");
    const filename=path.resolve(root,resource);
    if(!filename.startsWith(root+path.sep)||!fs.existsSync(filename)||!fs.statSync(filename).isFile()){
      res.writeHead(404);res.end("Not found");return;
    }
    const mime=resource.endsWith(".js")?"application/javascript":
      resource.endsWith(".wasm")?"application/wasm":
      resource.endsWith(".json")?"application/json":
      resource.endsWith(".css")?"text/css":
      resource.endsWith(".png")?"image/png":
      resource.endsWith(".svg")?"image/svg+xml":
      resource.endsWith(".otf")?"font/otf":"text/html";
    res.writeHead(200,{"Content-Type":mime+"; charset=utf-8","Cache-Control":"no-store"});
    res.end(fs.readFileSync(filename));
    return;
  }
  if(pathname===avatarVersion&&uploadedAvatar){res.writeHead(200,{"Content-Type":"image/webp","Cache-Control":"no-store"});res.end(uploadedAvatar);return;}
  let name = pathname;
  if(name==="/_admin/"||name==="/_admin")name="/_admin/index.html";
  if(!name.startsWith("/_admin/")){
    res.writeHead(404);res.end("Not found");return;
  }
  const filename=name.slice("/_admin/".length);
  if(!["index.html","style.css","app.js","device-group-manager.js","client-local.js","passkey.js","avatar.js","favicon.svg"].includes(filename)){
    res.writeHead(404);res.end("Not found");return;
  }
  const file=path.join(assetRoot,filename);
  const mime=filename.endsWith(".css")?"text/css":
    filename.endsWith(".js")?"application/javascript":
    filename.endsWith(".svg")?"image/svg+xml":"text/html";
  res.writeHead(200, {"Content-Type":mime+"; charset=utf-8","Cache-Control":"no-store"});
  res.end(fs.readFileSync(file));
}

async function captureManagementScreenshot(page, filename) {
  const folder=path.join(__dirname,"test-screenshots","management-review");
  fs.mkdirSync(folder,{recursive:true});
  await page.screenshot({path:path.join(folder,filename),fullPage:false,animations:"disabled"});
}

async function pageForViewport(width, height, admin=false, beforeLoad=null) {
  const context = await browser.newContext({
    viewport:{width,height},deviceScaleFactor:1,locale:"zh-CN",
    isMobile:width<600,hasTouch:width<600
  });
  const page=await context.newPage();
  await page.addInitScript(token=>{
    sessionStorage.setItem("rustdesk.console.token",token);
  }, admin?"admin-token":"user-token");
  if(beforeLoad)await beforeLoad(page);
  await page.goto(baseUrl+"/_admin/",{waitUntil:"networkidle"});
  await page.locator("h1").first().waitFor({state:"visible"});
  return {context,page};
}

async function waitForMobileBreadcrumb(page) {
  await page.waitForFunction(()=>{
    const breadcrumb=document.querySelector(".breadcrumbs");
    const title=breadcrumb?.querySelector(".crumb-current");
    if(!breadcrumb?.isConnected||!title?.isConnected)return false;
    const bounds=title.getBoundingClientRect();
    return bounds.width>0&&bounds.height>0&&bounds.height<=22&&
      [...breadcrumb.querySelectorAll("span:not(.crumb-current)")].
        every(element=>getComputedStyle(element).display==="none");
  },null,{timeout:10000});
}

test.before(async()=>{
  server=http.createServer(serve);
  await new Promise(resolve=>server.listen(0,"127.0.0.1",resolve));
  baseUrl="http://127.0.0.1:"+server.address().port;
  browser=await chromium.launch({headless:true,...(process.env.RUSTDESK_TEST_CHROMIUM?{executablePath:process.env.RUSTDESK_TEST_CHROMIUM}:{}),args:["--no-sandbox","--disable-dev-shm-usage"]});
});

test.after(async()=>{
  if(browser)await browser.close();
  if(server)await new Promise(resolve=>server.close(resolve));
});

test("desktop: ordinary users see owned groups and audit records, not global administration",async()=>{
  const {context,page}=await pageForViewport(1440,900,false);
  try{
    assert.equal(await page.locator('nav.side-scroll button[data-view="groups"]').count(),0);
    assert.equal(await page.locator('nav.side-scroll button[data-view="mygroups"]').count(),1);
    await page.locator('nav.side-scroll button[data-view="mygroups"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="我的群组");
    assert.match(await page.locator(".content").innerText(),/我的家庭设备/);
    const joined=page.locator(".data-table tbody tr").filter({hasText:"已加入的群组"}).first();
    await joined.waitFor();
    assert.equal(await joined.locator('[data-action="edit"],[data-action="delete"]').count(),0);
    await joined.locator('[data-action="members"]').click();
    await page.locator(".drawer").getByText("@alice · ID 11").waitFor();
    assert.equal(await page.locator('[data-action="member-replace"]').count(),0);
    await page.locator('.drawer-footer [data-action="close-modal"]').click();
    await page.locator('nav.side-scroll button[data-view="myconnections"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="我的连接记录");
    await page.locator(".table-scroll tbody tr:not(.table-detail-row)").first().waitFor({state:"visible"});
    await page.waitForFunction(()=>!document.querySelector(".content .loading-table"));
    assert.match(await page.locator(".content").innerText(),/654321/);
    assert.match(await page.locator(".content").innerText(),/alice/);
  }finally{await context.close();}
});

test("public members are selected from the owned group",async()=>{
  const {context,page}=await pageForViewport(1440,900,false);
  try{
    await page.locator('nav button[data-view="mygroups"]').click();
    await page.locator('button[data-action="anchors"]').first().click();
    const form=page.locator("#member-form");
    await form.waitFor();
    assert.equal(await form.locator('[name="manual_ids"]').count(),0);
    const owner=form.locator('[name="selected"][value="3"]');
    const alice=form.locator('[name="selected"][value="11"]');
    assert.equal(await owner.isChecked(),false);
    assert.equal(await alice.isChecked(),true);
    await alice.uncheck();
    await owner.check();
    await page.locator('[data-action="theme"]').first().dispatchEvent("click");
    assert.equal(await alice.isChecked(),false);
    assert.equal(await owner.isChecked(),true);
    page.once("dialog",dialog=>dialog.accept());
    const posted=page.waitForRequest(req=>req.method()==="POST"&&new URL(req.url()).pathname.endsWith("/my/group/anchors"));
    await page.locator('button[data-action="member-replace"]').click();
    assert.deepEqual((await posted).postDataJSON().user_ids,[3]);
  }finally{await context.close();}
});

test("desktop: administrators have a separate global group entry",async()=>{
  const {context,page}=await pageForViewport(1440,900,true);
  try{
    assert.equal(await page.locator('nav.side-scroll button[data-view="groups"]').count(),1);
    assert.equal(await page.locator('nav.side-scroll button[data-view="mygroups"]').count(),1);
    await page.locator('nav.side-scroll button[data-view="groups"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="用户分组");
    assert.match(await page.locator(".content").innerText(),/系统分组/);
  }finally{await context.close();}
});

test("mobile: navigation, owned group form and contacts fit a narrow screen",async()=>{
  const {context,page}=await pageForViewport(375,812,false);
  try{
    const menu=page.locator('button[data-action="mobile-open"]');
    assert.equal(await menu.isVisible(),true);
    await menu.click();
    await page.locator("aside.sidebar.open").waitFor();
    await page.waitForTimeout(250);
    let bounds=await page.locator("aside.sidebar").boundingBox();
    assert.ok(bounds && bounds.x>=-2,"mobile navigation must be visible");
    await page.locator('nav.side-scroll button[data-view="mygroups"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="我的群组");
    await page.locator('button[data-action="create"]').click();
    const drawer=page.locator("section.drawer");
    await drawer.waitFor({state:"visible"});
    bounds=await drawer.boundingBox();
    assert.ok(bounds&&bounds.width<=377,"group editor must fit a 375px viewport");
    assert.match(await drawer.innerText(),/公共锚点组/);
    await page.locator('button[data-action="close-modal"]').last().click();

    await menu.click();
    await page.locator('nav.side-scroll button[data-view="contacts"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="联系人");
    await page.getByText("Alice",{exact:true}).waitFor();
    await page.getByText("Bob",{exact:true}).waitFor();
    assert.match(await page.locator(".content").innerText(),/Alice/);
    assert.match(await page.locator(".content").innerText(),/Bob/);
    const width=await page.evaluate(()=>({
      document:document.documentElement.scrollWidth,
      viewport:window.innerWidth
    }));
    assert.ok(width.document<=width.viewport+2,
      "mobile document has unexpected horizontal overflow: "+JSON.stringify(width));
  }finally{await context.close();}
});

test("tablet: shared device and audit pages are accessible without horizontal overflow",async()=>{
  const {context,page}=await pageForViewport(768,1024,false);
  try{
    await page.locator('button[data-action="mobile-open"]').click();
    await page.locator('nav.side-scroll button[data-view="shared"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="共享设备");
    const width=await page.evaluate(()=>({
      document:document.documentElement.scrollWidth,
      viewport:window.innerWidth
    }));
    assert.ok(width.document<=width.viewport+2,
      "tablet document has unexpected horizontal overflow: "+JSON.stringify(width));
  }finally{await context.close();}
});

test("administrator: security policies, alarms and operation logs render correctly",async()=>{
  const {context,page}=await pageForViewport(1440,900,true);
  try{
    await page.locator('nav.side-scroll button[data-view="policies"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="设备安全策略");
    await page.getByText("办公设备",{exact:true}).first().waitFor();
    assert.match(await page.locator(".content").innerText(),/192.0.2.0\/24/);
    await page.locator('nav.side-scroll button[data-view="policyAssignments"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="设备策略分配");
    await page.getByText("desk-001",{exact:true}).first().waitFor();
    await page.locator('nav.side-scroll button[data-view="alarms"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="安全告警");
    await page.getByText("设备 ID 白名单拒绝 (10)").first().waitFor();
    await page.locator('nav.side-scroll button[data-view="operations"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="管理操作记录");
    await page.getByText("/api/admin/group/create",{exact:true}).first().waitFor();
  }finally{await context.close();}
});

test("mobile: device policy editor and retention form remain usable",async()=>{
  const {context,page}=await pageForViewport(375,812,true);
  try{
    const openMenu=async()=>{
      await page.locator('button[data-action="mobile-open"]').click();
      await page.locator("aside.sidebar.open").waitFor();
    };
    await openMenu();
    await page.locator('nav.side-scroll button[data-view="policies"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="设备安全策略");
    await page.locator('button[data-action="create"]').click();
    const drawer=page.locator("section.drawer");
    await drawer.waitFor({state:"visible"});
    const editorBounds=await drawer.boundingBox();
    assert.ok(editorBounds&&editorBounds.width<=377,"device policy editor exceeds phone width");
    assert.match(await drawer.innerText(),/设备 ID 白名单/);
    assert.match(await drawer.innerText(),/可信设备有效期/);
    await page.locator('button[data-action="close-modal"]').last().click();
    await openMenu();
    await page.locator('nav.side-scroll button[data-view="retention"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="日志保留设置");
    await page.waitForFunction(()=>document.querySelector('#retention-form input[name="connection_days"]')?.value==="90");
    assert.equal(await page.locator('#retention-form input[name="connection_days"]').inputValue(),"90");
    assert.equal(await page.locator('#retention-form input[name="push_sent_days"]').inputValue(),"30");
    assert.equal(await page.locator('#retention-form input[name="notification_failed_days"]').inputValue(),"90");
    const dims=await page.evaluate(()=>({scroll:document.documentElement.scrollWidth,width:innerWidth}));
    assert.ok(dims.scroll<=dims.width+2,"mobile retention form has horizontal overflow: "+JSON.stringify(dims));
  }finally{await context.close();}
});

test("ordinary users see their security alarms but cannot access global security management",async()=>{
  const {context,page}=await pageForViewport(1440,900,false);
  try{
    for(const view of ["alarms","operations","policies","policyAssignments","retention"]){
      assert.equal(await page.locator('nav.side-scroll button[data-view="'+view+'"]').count(),0);
    }
    await page.locator('nav.side-scroll button[data-view="myalarms"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="我的安全告警");
    await page.getByText("设备 ID 白名单拒绝 (10)").first().waitFor();
  }finally{await context.close();}
});

test("administrator can request disconnection of a reported remote session",async()=>{
  const {context,page}=await pageForViewport(1440,900,true);
  try{
    page.on("dialog",dialog=>dialog.accept());
    await page.locator('nav.side-scroll button[data-view="activeSessions"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="活动远程连接");
    await page.getByText("support-123456",{exact:true}).first().waitFor();
    await page.locator('button[data-action="session-disconnect"]').first().click();
    await page.getByText(/结束连接请求已提交/).first().waitFor();
    await page.locator('nav.side-scroll button[data-view="disconnectHistory"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="结束连接记录");
  }finally{await context.close();}
});

test("administrator can create an API token and view it once",async()=>{
  const {context,page}=await pageForViewport(1440,900,true);
  try{
    await page.locator('nav.side-scroll button[data-view="apiTokens"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="API 管理令牌");
    await page.locator('button[data-action="create"]').click();
    const editor=page.locator('#edit-form');
    await editor.waitFor();
    await editor.locator('input[name="name"]').fill("My deployment token");
    await editor.locator('input[name="permissions"]').fill("devices.deploy");
    await page.locator('button[data-action="submit-api-token"]').click();
    await page.waitForTimeout(300);
    const tokenField=page.locator('#api-token-secret');
    assert.ok(await tokenField.count()>0,
      "API token must be visible after creation. Page: "+(await page.locator(".content").innerText()).slice(-1200));
    await tokenField.waitFor({state:"visible"});
    assert.equal(await page.locator('#api-token-secret').inputValue(),"rdapi_example-secret-value");
    await page.locator('button[data-action="close-modal"]').last().click();
    assert.equal(await page.locator('#api-token-secret').count(),0);
  }finally{await context.close();}
});

test("ordinary users can configure address books shared with everyone",async()=>{
  const {context,page}=await pageForViewport(1440,900,false);
  try{
    await page.locator('nav.side-scroll button[data-view="myRules"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="我的地址簿共享规则");
    await page.locator('button[data-action="create"]').click();
    const editor=page.locator('#edit-form');
    await editor.waitFor({state:"visible"});
    await editor.locator('select[name="type"]').selectOption("3");
    await editor.locator('input[name="to_id"]').waitFor({state:"attached"});
    assert.equal(await editor.locator('select[name="type"]').inputValue(),"3");
    assert.equal(await editor.locator('input[name="to_id"]').inputValue(),"0");
    assert.match(await page.locator("section.drawer").innerText(),/所有用户/);
  }finally{await context.close();}
});

test("personal address book supports CSV upload and download",async()=>{
  const {context,page}=await pageForViewport(1440,900,false);
  try{
    await page.locator('nav.side-scroll button[data-view="addressbooks"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="地址簿");
    await page.locator('button[data-action="csv-import"]').click();
    await page.locator('#csv-file').setInputFiles({
      name:"devices.csv",mimeType:"text/csv",
      buffer:Buffer.from("id,alias\ndesk-123,测试设备\n")
    });
    await page.locator('button[data-action="csv-submit"]').click();
    await page.getByText(/CSV 导入完成：新增 1 条/).waitFor();
    await page.locator('button[data-action="csv-export"]').click();
    const downloaded=page.waitForEvent("download");
    await page.locator('button[data-action="csv-submit"]').click();
    const item=await downloaded;
    assert.equal(item.suggestedFilename(),"rustdesk-addressbook.csv");
  }finally{await context.close();}
});

test("personal address book trash can restore and permanently remove records",async()=>{
  const {context,page}=await pageForViewport(1440,900,false);
  try{
    page.on("dialog",dialog=>dialog.accept());
    await page.locator('nav.side-scroll button[data-view="trash"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="地址簿回收站");
    await page.getByText("deleted-desk-001",{exact:true}).first().waitFor();
    await page.locator('button[data-action="trash-restore"]').first().click();
    await page.getByText(/地址簿条目已恢复/).first().waitFor();
    await page.locator('button[data-action="trash-purge"]').first().click();
    await page.getByText(/地址簿条目已永久删除/).first().waitFor();
  }finally{await context.close();}
});

test("administrator can edit SMTP settings and send a test email",async()=>{
  const {context,page}=await pageForViewport(1440,900,true);
  try{
    await page.locator('nav.side-scroll button[data-view="mail"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="SMTP 邮件服务");
    await page.locator('#mail-host').waitFor({state:"visible"});
    assert.equal(await page.locator('#mail-host').inputValue(),"smtp.example.test");
    await page.locator('#mail-test-form input[name="to"]').fill("receiver@example.test");
    await page.locator('#mail-test-form button[type="submit"]').click();
    await page.getByText("测试邮件已发送").first().waitFor();
    await page.locator('nav.side-scroll button[data-view="policies"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="设备安全策略");
  }finally{await context.close();}
});

test("password recovery and one-time reset forms work on the login screen",async()=>{
  const context=await browser.newContext({viewport:{width:1280,height:800}});
  const page=await context.newPage();
  try{
    await page.goto(baseUrl+"/_admin/",{waitUntil:"networkidle"});
    await page.locator('button[data-action="forgot-password"]').waitFor({state:"visible"});
    await page.locator('button[data-action="forgot-password"]').click();
    await page.locator('#recovery-email').fill("someone@example.test");
    await page.locator('button[form="forgot-password-form"]').click();
    await page.getByText("如果邮箱已登记，将收到密码恢复邮件").waitFor();
    await page.goto(baseUrl+"/_admin/#/password-reset?token=example-reset-token",{waitUntil:"networkidle"});
    await page.locator('#recovery-new-password').waitFor({state:"visible"});
    await page.locator('#recovery-new-password').fill("NewPassword123");
    await page.locator('#recovery-confirm-password').fill("NewPassword123");
    await page.locator('button[form="public-password-reset-form"]').click();
    await page.getByText("密码已更新，请使用新密码登录").waitFor();
  }finally{await context.close();}
});

test("administrator creates and revokes team invitation",async()=>{
  const {context,page}=await pageForViewport(1440,900,true);
  try{
    page.on("dialog",dialog=>dialog.accept());
    await page.locator('nav.side-scroll button[data-view="invitations"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="成员邮件邀请");
    await page.getByText("new.member@example.test",{exact:true}).first().waitFor();
    await page.locator('button[data-action="create"]').click();
    await page.locator('#edit-form input[name="email"]').fill("invitee@example.test");
    await page.locator('button[data-action="submit-invitation"]').click();
    await page.getByText("邀请邮件已发送").first().waitFor();
    await page.locator('button[data-action="invitation-revoke"]').first().click();
    await page.getByText("邀请已撤销").first().waitFor();
  }finally{await context.close();}
});

test("invited member can register from a team email link",async()=>{
  const context=await browser.newContext({viewport:{width:1280,height:800}});
  const page=await context.newPage();
  try{
    await page.goto(baseUrl+"/_admin/#/invite?token=example-invite-token",{waitUntil:"networkidle"});
    await page.locator('#invited-username').waitFor({state:"visible"});
    await page.locator('#invited-username').fill("new.member");
    await page.locator('#invited-nickname').fill("New member");
    await page.locator('#invited-password').fill("NewPassword123");
    await page.locator('#invited-password-confirm').fill("NewPassword123");
    await page.locator('button[form="accept-invitation-form"]').click();
    await page.getByText("账户已创建，请使用新账户登录").waitFor();
  }finally{await context.close();}
});

test("administrator can save a connection audit note",async()=>{
  const {context,page}=await pageForViewport(1440,900,true);
  try{
    await page.locator('nav.side-scroll button[data-view="connections"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="全部连接记录");
    await page.getByText("managed-desk",{exact:true}).first().waitFor();
    await page.locator('button[data-action="audit-note"]').first().click();
    await page.locator('#audit-note-input').waitFor({state:"visible"});
    assert.equal(await page.locator('#audit-note-input').inputValue(),"现场支持");
    await page.locator('#audit-note-input').fill("远程维护完成");
    await page.locator('button[data-action="audit-note-save"]').click();
    await page.getByText("连接备注已保存").waitFor();
  }finally{await context.close();}
});

test("personal settings can enroll an authenticator and show recovery codes",async()=>{
  const {context,page}=await pageForViewport(1440,900,false);
  try{
    await page.locator('nav.side-scroll button[data-view="profile"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="个人设置");
    await page.locator('button[data-action="mfa-setup"]').click();
    await page.locator('#mfa-activate-code').waitFor({state:"visible"});
    assert.match(await page.locator("#modal-overlay").innerText(),/身份验证器密钥/);
    await page.locator('#mfa-activate-code').fill("123456");
    await page.locator('button[form="mfa-activate-form"]').click();
    await page.getByText("保存双重认证恢复码").waitFor();
    assert.match(await page.locator("#modal-overlay").innerText(),/A1111111111111111111/);
    await page.locator('button[data-action="close-modal"]').last().click();
    assert.equal(await page.locator("#modal-overlay").count(),0);
  }finally{await context.close();}
});

test("web login accepts authenticator challenge before opening the console",async()=>{
  const context=await browser.newContext({viewport:{width:1280,height:800}});
  const page=await context.newPage();
  try{
    await page.goto(baseUrl+"/_admin/",{waitUntil:"networkidle"});
    await page.locator('#username').fill("admin");
    await page.locator('#password').fill("Password123");
    await page.locator('#login-form button[type="submit"]').click();
    await page.locator('#mfa-login-code').waitFor({state:"visible"});
    await page.locator('#mfa-login-code').fill("123456");
    await page.locator('button[form="mfa-login-form"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="控制台概览");
    assert.equal(await page.evaluate(()=>sessionStorage.getItem("rustdesk.console.token")),"admin-token");
  }finally{await context.close();}
});

test("personal settings opt in to email login verification through the signed link",async()=>{
  let enabled=false, confirmations=0;
  const token="fixture."+Buffer.from(JSON.stringify({purpose:"enroll-address",destination:"owner@example.test"})).toString("base64url")+".signature";
  const {context,page}=await pageForViewport(1440,900,false,async p=>{
    await p.route("**/api/admin/mfa/email/status",route=>route.fulfill({json:{code:0,data:{enabled,email:"owner@example.test",mail_configured:true}}}));
    await p.route("**/api/admin/mfa/email/address/confirm",route=>{
      assert.deepEqual(route.request().postDataJSON(),{token});
      confirmations++;
      enabled=true;
      return route.fulfill({json:{code:0,data:{email:"owner@example.test"}}});
    });
  });
  try{
    await page.locator('nav.side-scroll button[data-view="profile"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="个人设置");
    await page.getByText("邮箱登录验证",{exact:true}).waitFor();
    await page.locator('button[data-action="email-verification-setup"]').click();
    await page.getByText("确认链接已发送，请检查邮箱。",{exact:true}).waitFor();
    assert.equal(confirmations,0);
    await page.evaluate(x=>{location.hash="#/email-address?token="+x;},token);
    const btn=page.locator('button[data-action="email-address-confirm"]');
    await btn.waitFor({state:"visible"});
    assert.equal(new URL(page.url()).hash,"#/overview");
    assert.equal(confirmations,0);
    await btn.click();
    await page.getByText("邮箱已确认",{exact:true}).waitFor();
    assert.equal(confirmations,1);
    assert.equal(enabled,true);
  }finally{await context.close();}
});

test("web login can complete an email verification challenge",async()=>{
  const context=await browser.newContext({viewport:{width:1280,height:800}});
  const page=await context.newPage();
  try{
    await page.goto(baseUrl+"/_admin/",{waitUntil:"networkidle"});
    await page.locator('#username').fill("email-user");
    await page.locator('#password').fill("Password123");
    await page.locator('#login-form button[type="submit"]').click();
    await page.locator('#mfa-login-code').waitFor({state:"visible"});
    await page.getByText("邮箱验证码",{exact:true}).waitFor();
    await page.locator('#mfa-login-code').fill("123456");
    await page.locator('button[form="mfa-login-form"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="控制台概览");
    assert.equal(await page.evaluate(()=>sessionStorage.getItem("rustdesk.console.token")),"admin-token");
  }finally{await context.close();}
});

test("administrator can configure relay node preferences",async()=>{
  const {context,page}=await pageForViewport(1440,900,true);
  try{
    await page.locator('nav.side-scroll button[data-view="relayNodes"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="中继节点管理");
    await page.getByText("relay-east.example.test:21117",{exact:true}).first().waitFor();
    await page.locator('button[data-action="create"]').click();
    await page.locator('#edit-form input[name="name"]').fill("West site");
    await page.locator('#edit-form input[name="address"]').fill("relay-west.example.test:21117");
    await page.locator('#edit-form textarea[name="subnets"]').fill("198.51.100.0/24");
    await page.locator('#edit-form textarea[name="countries"]').fill("US,CA");
    await page.locator('#edit-form input[name="priority"]').fill("20");
    await page.locator('#edit-form input[name="enabled"]').check();
    await page.locator('button[form="edit-form"]').click();
    await page.locator("#edit-form").waitFor({state:"detached"});
  }finally{await context.close();}
});

test("administrator can save a control role with native permissions",async()=>{
  const {context,page}=await pageForViewport(1440,900,true);
  try{
    await page.locator('nav.side-scroll button[data-view="controlRoles"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="远程控制角色");
    await page.getByText("Helpdesk role",{exact:true}).first().waitFor();
    await page.locator('button[data-action="create"]').click();
    await page.locator('#edit-form input[name="name"]').fill("Temporary support");
    await page.locator('#edit-form select[name="keyboard"]').selectOption("1");
    await page.locator('#edit-form select[name="clipboard"]').selectOption("2");
    await page.locator('#edit-form select[name="file"]').selectOption("1");
    await page.locator('#edit-form select[name="usb"]').selectOption("1");
    const submittedRequest=page.waitForRequest(req=>
      req.url().endsWith("/api/admin/control_role/create")&&req.method()==="POST");
    await page.locator('button[data-action="submit-control-role"]').click();
    const submitted=(await submittedRequest).postDataJSON();
    assert.equal(submitted.name,"Temporary support");
    assert.equal(submitted.keyboard,1);
    assert.equal(submitted.clipboard,2);
    assert.equal(submitted.file,1);
    assert.equal(submitted.usb,1);
    await page.locator('#edit-form').waitFor({state:"detached"});
    await page.locator('nav.side-scroll button[data-view="controlAssignments"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="远程控制角色分配");
    await page.getByText("desk-001",{exact:true}).first().waitFor();
  }finally{await context.close();}
});

test("full administrator configures management role permissions and scope",async()=>{
  const {context,page}=await pageForViewport(1440,900,true);
  try{
    await page.locator('nav.side-scroll button[data-view="adminRoles"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="管理员角色");
    await page.getByText("Device support viewers",{exact:true}).first().waitFor();
    await page.locator('button[data-action="create"]').click();
    await page.locator('#edit-form input[name="name"]').fill("Helpdesk read only");
    await page.locator('#edit-form input[name="permissions"][value="users.view"]').check();
    await page.locator('#edit-form input[name="permissions"][value="devices.view"]').check();
    await page.locator('#edit-form select[name="scope_type"]').selectOption("group");
    const scopePicker=page.locator('.entity-picker[data-picker-field="scope_id"]');
    await scopePicker.locator('[data-action="picker-open"]').click();
    await page.locator('.picker-dialog .picker-query').fill("研究人员组");
    await page.locator('.picker-dialog [data-action="picker-search"]').click();
    await page.locator('.picker-dialog [data-action="picker-select"][data-id="3"]').click();
    await page.locator('#edit-form input[name="enabled"]').check();
    const submit=page.waitForRequest(req=>req.url().endsWith("/api/admin/admin_role/create")&&req.method()==="POST");
    await page.locator('button[data-action="submit-admin-role"]').click();
    const body=(await submit).postDataJSON();
    assert.equal(body.name,"Helpdesk read only");
    assert.ok(body.permissions.includes("users.view"));
    assert.ok(body.permissions.includes("devices.view"));
    assert.equal(body.scope_type,"group");
    assert.equal(body.scope_id,3);
    assert.equal(body.enabled,true);
    await page.locator("#edit-form").waitFor({state:"detached"});
    await page.locator('nav.side-scroll button[data-view="adminRoleAssignments"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="管理员角色分配");
    await page.getByText("21",{exact:true}).first().waitFor();
  }finally{await context.close();}
});

test("delegated viewer gets scoped directory navigation without management actions",async()=>{
  const context=await browser.newContext({viewport:{width:1280,height:800}});
  const page=await context.newPage();
  try{
    await page.addInitScript(()=>sessionStorage.setItem("rustdesk.console.token","delegated-token"));
    await page.goto(baseUrl+"/_admin/",{waitUntil:"networkidle"});
    await page.locator('nav.side-scroll button[data-view="users"]').waitFor();
    assert.equal(await page.locator('nav.side-scroll button[data-view="adminRoles"]').count(),0);
    await page.locator('nav.side-scroll button[data-view="users"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="用户账户");
    assert.equal(await page.locator('button[data-action="create"]').count(),0);
    await page.getByText("owner",{exact:true}).first().waitFor();
    assert.equal(await page.locator('button[data-action="delete"]').count(),0);
    const listing=page.waitForRequest(req=>
      req.url().includes("/api/admin/peer/list")&&req.method()==="GET");
    await page.locator('nav.side-scroll button[data-view="devices"]').click();
    await listing;
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="设备管理");
  }finally{await context.close();}
});

test("administrator can reset a team member's lost second-factor credentials",async()=>{
  const {context,page}=await pageForViewport(1440,900,true);
  try{
    page.on("dialog",dialog=>dialog.accept());
    await page.locator('nav.side-scroll button[data-view="users"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="用户账户");
    await page.getByText("owner",{exact:true}).first().waitFor();
    await page.locator('[data-action="edit"]').first().click();
    const reset=page.locator('.drawer button[data-action="reset-user-mfa"]').first();
    await reset.waitFor({state:"visible"});
    const saved=page.waitForRequest(req=>
      req.url().endsWith("/api/admin/user/mfa/reset")&&req.method()==="POST");
    await reset.click();
    const body=(await saved).postDataJSON();
    assert.equal(body.id,3);
    await page.getByText("用户双重认证已清除，现有登录会话已结束").waitFor();
  }finally{await context.close();}
});

test("administrator can create a device-group connection access rule",async()=>{
  const {context,page}=await pageForViewport(1440,900,true);
  try{
    await page.locator('nav.side-scroll button[data-view="accessRules"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="连接访问规则");
    await page.getByText("Helpdesk access",{exact:true}).first().waitFor();
    await page.locator('button[data-action="create"]').click();
    const editor=page.locator('#edit-form');
    await editor.locator('input[name="name"]').fill("Shared support group");
    await editor.locator('select[name="source_type"]').selectOption("group");
    const sourcePicker=editor.locator('.entity-picker[data-picker-field="source_id"]');
    await sourcePicker.locator('[data-action="picker-open"]').click();
    await page.locator('.picker-dialog .picker-query').fill("帮助台用户组");
    await page.locator('.picker-dialog [data-action="picker-search"]').click();
    await page.locator('.picker-dialog [data-action="picker-select"][data-id="2"]').click();
    await editor.locator('select[name="target_type"]').selectOption("device_group");
    const targetPicker=editor.locator('.entity-picker[data-picker-field="target_id"]');
    await targetPicker.locator('[data-action="picker-open"]').click();
    await page.locator('.picker-dialog .picker-query').fill("实验室设备组");
    await page.locator('.picker-dialog [data-action="picker-search"]').click();
    await page.locator('.picker-dialog [data-action="picker-select"][data-id="3"]').click();
    await editor.locator('select[name="effect"]').selectOption("allow");
    await editor.locator('input[name="enabled"]').check();
    const sending=page.waitForRequest(req=>req.url().endsWith("/api/admin/access_rule/create")&&req.method()==="POST");
    await page.locator('button[data-action="submit-access-rule"]').click();
    const body=(await sending).postDataJSON();
    assert.equal(body.name,"Shared support group");
    assert.equal(body.source_type,"group");
    assert.equal(body.source_id,2);
    assert.equal(body.target_type,"device_group");
    assert.equal(body.target_id,"3");
    assert.equal(body.effect,"allow");
    assert.equal(body.enabled,true);
    await editor.waitFor({state:"detached"});
  }finally{await context.close();}
});


test("administrator can configure Windows installers and inspect email delivery on desktop",async()=>{
  const {context,page}=await pageForViewport(1440,900,true);
  try{
    await page.locator('nav.side-scroll button[data-view="clientBuilder"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="客户端安装包构建");
    await page.getByText("Office Windows",{exact:true}).first().waitFor();
    assert.match(await page.locator(".content").innerText(),/安装包已准备好/);
    assert.match(await page.locator(".content").innerText(),/处理失败/);
    fs.mkdirSync(path.join(__dirname,"test-screenshots"),{recursive:true});
    await page.screenshot({path:path.join(__dirname,"test-screenshots","client-builder-desktop.png"),fullPage:true});

    await page.locator('input[name="name"]').fill("Support group");
    await page.locator('input[name="host"]').fill("support.example.test:21116");
    await page.locator('input[name="public_key"]').fill("AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=");
    await page.locator('input[name="api_server"]').fill("https://support.example.test");
    await page.locator('input[name="version"]').fill("1.4.5");
    const profileForm=page.locator("#client-profile-form");
    const invalid=await profileForm.evaluate(form=>[...form.elements].filter(
      field=>!field.checkValidity()).map(field=>field.name));
    assert.deepEqual(invalid,[],"client installer profile inputs must be valid");
    const saved=page.waitForRequest(req=>
      req.url().endsWith("/api/admin/client_builder/profiles")&&req.method()==="POST");
    await profileForm.locator('button[data-action="client-save"]').click();
    const payload=(await saved).postDataJSON();
    assert.equal(payload.platform,"windows-x64");
    assert.equal(payload.host,"support.example.test:21116");
    assert.equal(payload.api_server,"https://support.example.test");
    assert.equal(payload.version,"1.4.5");
    await page.getByText("客户端配置已保存").first().waitFor();
    await page.locator('nav.side-scroll button[data-view="notifications"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="邮件事件通知");
    await page.getByText("temporary SMTP failure").first().waitFor();
    assert.equal(await page.locator('.table-scroll button[data-action="notification-retry"]').count(),1);
    await page.screenshot({path:path.join(__dirname,"test-screenshots","notifications-desktop.png"),fullPage:true});
  }finally{await context.close();}
});

test("client builder and email notifications remain readable on phone and tablet",async()=>{
  const sizes=[
    {width:375,height:812,label:"mobile"},
    {width:768,height:1024,label:"tablet"}
  ];
  for(const {width,height,label} of sizes){
    const {context,page}=await pageForViewport(width,height,true);
    try{
      await page.locator('button[data-action="mobile-open"]').click();
      await page.locator('nav.side-scroll button[data-view="clientBuilder"]').click();
      await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="客户端安装包构建");
      await page.getByText("Office Windows",{exact:true}).first().waitFor();
      if(width<=600)await waitForMobileBreadcrumb(page);
      const dimensions=await page.evaluate(()=>({
        scroll:document.documentElement.scrollWidth,width:window.innerWidth
      }));
      assert.ok(dimensions.scroll<=dimensions.width+2,
        label+" client builder has horizontal page overflow: "+JSON.stringify(dimensions));
      await page.screenshot({
        path:path.join(__dirname,"test-screenshots","client-builder-"+label+".png"),fullPage:true
      });
      await page.locator('button[data-action="mobile-open"]').click();
      await page.locator('nav.side-scroll button[data-view="notifications"]').click();
      await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="邮件事件通知");
      assert.match(await page.locator(".content").innerText(),/发送记录/);
      if(width<=600)await waitForMobileBreadcrumb(page);
      const pageWidth=await page.evaluate(()=>({
        scroll:document.documentElement.scrollWidth,width:window.innerWidth
      }));
      assert.ok(pageWidth.scroll<=pageWidth.width+2,
        label+" notifications have horizontal page overflow: "+JSON.stringify(pageWidth));
      await page.screenshot({
        path:path.join(__dirname,"test-screenshots","notifications-"+label+".png"),fullPage:true
      });
    }finally{await context.close();}
  }
});


test("ordinary users can choose delivery providers, subscribe to events, and send a test",async()=>{
  const {context,page}=await pageForViewport(1440,900,false);
  try{
    await page.locator('nav.side-scroll button[data-view="push"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="消息推送");
    await page.getByText("家庭通知",{exact:true}).first().waitFor();
    assert.match(await page.locator(".content").innerText(),/MessagePusher/);
    assert.match(await page.locator(".content").innerText(),/SMTP 邮件/);
    assert.match(await page.locator(".content").innerText(),/Server酱 Turbo/);

    const form=page.locator("#push-channel-form");
    await form.locator('select[name="kind"]').selectOption("smtp");
    assert.equal(await form.locator('[data-push-kind="smtp"]').isVisible(),true);
    assert.equal(await form.locator('[data-push-kind="messagepusher"]').isVisible(),false);
    await form.locator('select[name="kind"]').selectOption("serverchan");
    assert.equal(await form.locator('[data-push-kind="serverchan"]').isVisible(),true);
    await form.locator('select[name="kind"]').selectOption("messagepusher");
    await form.locator('input[name="name"]').fill("新通知");
    await form.locator('input[name="mp_base_url"]').fill("https://push.example.test");
    await form.locator('input[name="mp_api_key"]').fill("mpk_fixture-key");
    await form.locator('input[name="event"][value="device.online"]').check();
    const saving=page.waitForRequest(req=>
      req.url().endsWith("/api/admin/push/channels")&&req.method()==="POST");
    await form.locator('button[type="submit"]').click();
    const payload=(await saving).postDataJSON();
    assert.equal(payload.kind,"messagepusher");
    assert.equal(payload.api_key,"mpk_fixture-key");
    assert.ok(payload.events.includes("device.online"));
    await page.getByText("推送渠道已保存").first().waitFor();
    const sending=page.waitForRequest(req=>
      req.url().endsWith("/api/admin/push/channels/test")&&req.method()==="POST");
    await page.locator('button[data-action="push-test"]').first().click();
    const request=(await sending).postDataJSON();
    assert.equal(request.id,5);
    await page.getByText("测试通知已加入发送队列").first().waitFor();
    fs.mkdirSync(path.join(__dirname,"test-screenshots"),{recursive:true});
    await page.screenshot({path:path.join(__dirname,"test-screenshots","personal-push-desktop.png"),fullPage:true});
  }finally{await context.close();}
});

test("device and audit IP addresses have GeoIP explanations on desktop and mobile",async()=>{
  const administrator=await pageForViewport(1440,900,true);
  try{
    await administrator.page.locator('nav.side-scroll button[data-view="operations"]').click();
    await administrator.page.waitForFunction(()=>document.querySelector("h1")?.textContent==="管理操作记录");
    await administrator.page.getByText("192.0.2.1",{exact:false}).first().waitFor();
    assert.match(await administrator.page.locator(".content").innerText(),/位置未知/);
  }finally{await administrator.context.close();}
  const owner=await pageForViewport(375,812,false);
  try{
    await owner.page.locator('button[data-action="mobile-open"]').click();
    await owner.page.locator('nav.side-scroll button[data-view="myloginlogs"]').click();
    await owner.page.waitForFunction(()=>document.querySelector("h1")?.textContent==="我的登录记录");
    await owner.page.waitForFunction(()=>{
      const text=document.querySelector(".content")?.innerText||"";
      return text.includes("10.0.0.5")&&text.includes("局域网地址");
    });
    const dimensions=await owner.page.evaluate(()=>({
      width:window.innerWidth,scroll:document.documentElement.scrollWidth
    }));
    assert.ok(dimensions.scroll<=dimensions.width+2,"GeoIP display overflows mobile screen");
  }finally{await owner.context.close();}
});


test("online and offline dots appear beside devices on desktop and mobile",async()=>{
  const admin=await pageForViewport(1440,900,true);
  try {
    await admin.page.locator('nav.side-scroll button[data-view="devices"]').click();
    await admin.page.waitForFunction(()=>document.querySelector("h1")?.textContent==="设备管理");
    await admin.page.getByText("office",{exact:true}).first().waitFor();
    const row=admin.page.locator(".table-scroll tbody tr:not(.table-detail-row)");
    assert.equal(await row.count(),2);
    assert.ok(await row.nth(0).locator(".device-status-dot.online").count()>=1);
    assert.ok(await row.nth(1).locator(".device-status-dot.offline").count()>=1);
    assert.equal(await admin.page.getByRole("columnheader",{name:"在线状态"}).count(),0);
  } finally { await admin.context.close(); }

  const regular=await pageForViewport(375,812,false);
  try {
    await regular.page.locator('button[data-action="mobile-open"]').click();
    await regular.page.locator('nav.side-scroll button[data-view="mydevices"]').click();
    await regular.page.waitForFunction(()=>document.querySelector("h1")?.textContent==="我的设备");
    const list=regular.page.locator(".mobile-item");
    await list.first().waitFor();
    assert.ok(await list.nth(0).locator(".device-status-dot.online").count()>=1);
    assert.ok(await list.nth(1).locator(".device-status-dot.offline").count()>=1);
    const size=await regular.page.evaluate(()=>({
      scroll:document.documentElement.scrollWidth,
      width:window.innerWidth
    }));
    assert.ok(size.scroll<=size.width+2,"presence dots must not overflow the phone");
  } finally {await regular.context.close();}
});

test("settings center: administrator can inspect and save overrides on desktop", async()=>{
  const {context,page}=await pageForViewport(1440,900,true);
  try{
    page.on("dialog",dialog=>dialog.accept());
    await page.locator('nav.side-scroll button[data-view="settings"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="设置中心");
    await page.locator('[data-setting-item="app.register"]').waitFor({state:"visible"});
    assert.match(await page.locator(".content").innerText(),/环境变量/);
    await page.locator('[data-action="settings-tab"][data-tab="overview"]').click();
    await captureManagementScreenshot(page,"desktop-settings-overview.png");
    assert.match(await page.locator(".content").innerText(),/smtp.example.test/);
    assert.match(await page.locator(".content").innerText(),/连接日志 90 天/);
    await page.locator('[data-action="settings-tab"][data-tab="storage"]').click();
    await captureManagementScreenshot(page,"desktop-settings-storage.png");
    await page.locator('[data-action="settings-tab"][data-tab="general"]').click();
    await captureManagementScreenshot(page,"desktop-settings-account.png");
    await page.locator('[data-action="settings-category"][data-category="令牌"]').click();
    await captureManagementScreenshot(page,"desktop-settings-tokens.png");
    assert.match(await page.locator(".content").innerText(),/已配置（隐藏具体内容）/);
    assert.equal(await page.locator('[data-setting-item="jwt.key"] input').getAttribute("type"),"password");
    assert.ok(!(await page.locator(".content").innerText()).includes("private-jwt-test-value"));
    await page.locator('[data-action="settings-category"][data-category="账户与安全"]').click();
    await page.locator('[id="setting-value-app.register"]').selectOption("false");
    const saved=page.waitForRequest(req=>req.url().endsWith("/api/admin/settings/overrides")&&req.method()==="PATCH");
    await page.locator('button[data-action="setting-save"][data-id="app.register"]').click();
    const payload=(await saved).postDataJSON();
    assert.equal(payload.changes[0].key,"app.register");
    assert.equal(payload.changes[0].value,"false");
    assert.equal(payload.database_version,1);
    await page.getByText(/已保存覆盖设置/).waitFor();
    fs.mkdirSync(path.join(__dirname,"test-screenshots"),{recursive:true});
    await page.screenshot({path:path.join(__dirname,"test-screenshots","settings-desktop.png"),fullPage:true});
  }finally{await context.close();}
});

test("settings center: administrator inspects and retries failed email events",async()=>{
  const {context,page}=await pageForViewport(1440,900,true);
  try{
    page.on("dialog",dialog=>dialog.accept());
    await page.locator('nav.side-scroll button[data-view="settings"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="设置中心");
    await page.locator('[data-action="settings-tab"][data-tab="overview"]').click();
    await page.locator('[data-action="settings-outbox-category"][data-category="notification"]').click();
    const failure=page.locator('[data-action="settings-outbox-retry"][data-category="notification"]');
    await failure.waitFor({state:"visible"});
    const retry=page.waitForRequest(req=>
      req.url().endsWith("/api/admin/settings/outbox/retry")&&req.method()==="POST");
    await failure.click();
    const request=(await retry).postDataJSON();
    assert.equal(request.category,"notification");
    assert.equal(request.id,58);
  }finally{await context.close();}
});

test("settings center: mobile and tablet navigation do not overflow",async()=>{
  for(const [width,height,label] of [[375,812,"mobile"],[768,1024,"tablet"]]){
    const {context,page}=await pageForViewport(width,height,true);
    try{
      await page.locator('button[data-action="mobile-open"]').click();
      await page.locator("aside.sidebar.open").waitFor();
      await page.locator('nav.side-scroll button[data-view="settings"]').click();
      await page.locator('[data-setting-item="app.register"]').waitFor({state:"visible"});
      const dims=await page.evaluate(()=>({document:document.documentElement.scrollWidth,viewport:innerWidth}));
      assert.ok(dims.document<=dims.viewport+2, label+" settings overflow: "+JSON.stringify(dims));
      const card=await page.locator('[data-setting-item="app.register"]').boundingBox();
      assert.ok(card&&card.width<=width+2,label+" settings card exceeds viewport");
      fs.mkdirSync(path.join(__dirname,"test-screenshots"),{recursive:true});
      await page.screenshot({path:path.join(__dirname,"test-screenshots","settings-"+label+".png"),fullPage:true});
    }finally{await context.close();}
  }
});

test("README gallery captures current administration pages at desktop and mobile sizes", async()=>{
  const desktop=await pageForViewport(1440,900,true);
  const folder=path.join(__dirname,"test-screenshots");
  fs.mkdirSync(folder,{recursive:true});
  try{
    for(const [section,title,filename] of [
      ["overview","控制台概览","overview-preview-desktop.png"],
      ["devices","设备管理","devices-preview-desktop.png"],
      ["settings","设置中心","settings-preview-desktop.png"],
    ]){
      if(section!=="overview")await desktop.page.locator('nav.side-scroll button[data-view="'+section+'"]').click();
      await desktop.page.waitForFunction(name=>document.querySelector("h1")?.textContent===name,title);
      await desktop.page.screenshot({path:path.join(folder,filename),fullPage:false,animations:"disabled"});
    }
  }finally{await desktop.context.close()}

  const mobile=await pageForViewport(375,812,true);
  try{
    await mobile.page.screenshot({
      path:path.join(folder,"overview-preview-mobile.png"),fullPage:false,animations:"disabled"
    });
    await mobile.page.locator('button[data-action="mobile-open"]').click();
    await mobile.page.locator('nav.side-scroll button[data-view="devices"]').click();
    await mobile.page.waitForFunction(()=>document.querySelector("h1")?.textContent==="设备管理");
    await mobile.page.screenshot({
      path:path.join(folder,"devices-preview-mobile.png"),fullPage:false,animations:"disabled"
    });
    await mobile.page.locator('button[data-action="mobile-open"]').click();
    await mobile.page.locator('nav.side-scroll button[data-view="settings"]').click();
    await mobile.page.waitForFunction(()=>document.querySelector("h1")?.textContent==="设置中心");
    await mobile.page.locator('[data-setting-item="app.register"]').waitFor({state:"visible"});
    await mobile.page.locator('[data-setting-item="app.register"]').scrollIntoViewIfNeeded();
    const width=await mobile.page.evaluate(()=>({
      page:document.documentElement.scrollWidth,viewport:window.innerWidth
    }));
    assert.ok(width.page<=width.viewport+2,"settings mobile preview overflows viewport");
    await mobile.page.screenshot({
      path:path.join(folder,"settings-preview-mobile.png"),fullPage:false,animations:"disabled"
    });
  }finally{await mobile.context.close()}
});

test("layout: brand, shortcuts and settings are arranged consistently",async()=>{
  for(const [width,height] of [[1440,900],[820,1000],[375,812],[320,700]]){
    const {context,page}=await pageForViewport(width,height,true);
    try{
      if(width<=800)await page.locator('button[data-action="mobile-open"]').click();
      const brand=await page.evaluate(()=>{
        const sidebar=document.querySelector(".sidebar");
        const name=document.querySelector(".side-head .side-name")?.getBoundingClientRect();
        const caption=document.querySelector(".side-head .side-sub")?.getBoundingClientRect();
        return {
          nameBottom:name?.bottom,captionTop:caption?.top,
          captionRight:caption?.right,sidebarRight:sidebar?.getBoundingClientRect().right
        };
      });
      assert.ok(brand.nameBottom<=brand.captionTop+1,"brand lines must not overlap at "+width+"px");
      assert.ok(brand.captionRight<=brand.sidebarRight-7,"brand caption must fit its sidebar at "+width+"px");
      if(width<=800)await page.locator('nav.side-scroll button[data-view="overview"]').click();
      const shortcuts=await page.locator(".quick-card").evaluateAll(cards=>cards.map(card=>{
        const boxes=[".quick-icon",".quick-label",".quick-arrow"].map(sel=>card.querySelector(sel)?.getBoundingClientRect());
        const center=box=>box?.top+box?.height/2;
        return {
          verticalDifference:Math.max(...boxes.map(center))-Math.min(...boxes.map(center)),
          textFits:card.querySelector(".quick-label").scrollWidth<=card.querySelector(".quick-label").clientWidth+1
        };
      }));
      assert.equal(shortcuts.length,4);
      assert.ok(shortcuts.every(x=>x.verticalDifference<=4&&x.textFits),
        "shortcut icon, title and arrow must align at "+width+"px");
      if(width<=800)await page.locator('button[data-action="mobile-open"]').click();
      await page.locator('nav.side-scroll button[data-view="settings"]').click();
      await page.locator('[data-setting-item="app.register"]').waitFor({state:"visible"});
      await page.locator('[data-action="settings-tab"][data-tab="overview"]').click();
      const layout=await page.evaluate(()=>{
        const section=document.querySelector(".settings-section");
        const body=section.querySelector(".settings-section-body");
        const sectionBox=section.getBoundingClientRect();
        const bodyBox=body.querySelector(".settings-section-intro").getBoundingClientRect();
        const links=[...section.querySelectorAll(".settings-feature-link")];
        return {
          width:document.documentElement.scrollWidth,viewport:innerWidth,
          leftInset:bodyBox.left-sectionBox.left,
          rightInset:sectionBox.right-bodyBox.right,
          links:links.length,
          outside:links.some(link=>{
            const rect=link.getBoundingClientRect();
            return rect.left<sectionBox.left+8||rect.right>sectionBox.right-8;
          }),
          summaries:section.querySelectorAll(".settings-highlight").length,
          notificationCards:document.querySelectorAll(".settings-outbox-card").length
        };
      });
      assert.ok(layout.width<=layout.viewport+2,"page must fit width "+width+"px");
      assert.ok(layout.leftInset>=14&&layout.rightInset>=14,"settings body needs inner spacing");
      assert.equal(layout.links,12);
      assert.equal(layout.outside,false,"settings links must remain inside their panel");
      assert.equal(layout.summaries,4);
      assert.equal(layout.notificationCards,2);
    }finally{await context.close();}
  }
});

test("font audit: verify actual Chinese glyph font",async()=>{
 if(process.env.RUSTDESK_REQUIRE_CJK_FONT!=="1")return;
 const {context,page}=await pageForViewport(1440,900,true);
 try{
   const cdp=await context.newCDPSession(page);
   await cdp.send("DOM.enable");await cdp.send("CSS.enable");
   const {root}=await cdp.send("DOM.getDocument");
   const {nodeId}=await cdp.send("DOM.querySelector",{nodeId:root.nodeId,selector:".page-head h1"});
   const data=await cdp.send("CSS.getPlatformFontsForNode",{nodeId});
   assert.ok(data.fonts.some(font=>font.glyphCount>0&&font.familyName.includes("Noto Sans CJK SC")),
      "Chromium must render Chinese text with Noto Sans CJK SC: "+JSON.stringify(data));
 }finally{await context.close()}
});



if(process.env.RUSTDESK_VISUAL_AUDIT==="1"){
test("visual audit: capture all administration pages", async()=>{
  const folder=path.join(__dirname,"test-screenshots","audit");
  fs.mkdirSync(folder,{recursive:true});
  const results=[];
  for(const [role,width,height,asAdmin] of [["admin-ultrawide",2560,1080,true],["admin-wide",1920,1080,true],["admin-desktop",1440,900,true],["user-wide",1920,1080,false],["user-desktop",1440,900,false],["admin-tablet",820,1000,true],["admin-phone",375,812,true],["user-phone",375,812,false]]){
    const {context,page}=await pageForViewport(width,height,asAdmin);
    try{
      const navigation=await page.locator('nav.side-scroll button[data-view]').evaluateAll(list=>
        [...new Set(list.map(el=>el.dataset.view).filter(Boolean))]);
      for(const view of navigation){
        try{
          if(width<=800)await page.locator('button[data-action="mobile-open"]').click();
          await page.locator('nav.side-scroll button[data-view="'+view+'"]').first().click();
          await page.waitForTimeout(100);
          const info=await page.evaluate(()=>{
            const main=document.querySelector(".main");
            const content=document.querySelector(".content");
            const panelHeaders=[...document.querySelectorAll(".panel-header")];
            return {
              title: document.querySelector(".page-head h1")?.textContent??"",
              documentWidth:document.documentElement.scrollWidth,viewport:window.innerWidth,
              contentWidth:Math.round(content?.getBoundingClientRect().width??0),
              viewportOverflow:document.documentElement.scrollWidth>window.innerWidth+2,
              clipped: [...document.querySelectorAll(".main .panel,.main .quick-card,.main .metric,.main .btn,.main .status-row")]
                 .filter(el=>{const st=getComputedStyle(el),rect=el.getBoundingClientRect();return st.display!=="none"&&rect.width>0&&rect.right>window.innerWidth+4&&!el.closest(".table-scroll")})
                 .slice(0,10).map(el=>el.tagName.toLowerCase()+"."+el.className),
              panelCount:document.querySelectorAll(".panel").length,
              panelHeaderPadding:panelHeaders.slice(0,4).map(el=>getComputedStyle(el).padding),
              mainWidth:main?.scrollWidth,
              unusedRight:(()=>{
                if(!content||innerWidth<1200)return 0;
                const frame=content.getBoundingClientRect();
                const sections=[...content.children].filter(el=>{
                  const rect=el.getBoundingClientRect(),computed=getComputedStyle(el);
                  return computed.display!=="none"&&rect.height>70&&
                    !el.classList.contains("page-head")&&!el.classList.contains("toast-wrap");
                });
                if(!sections.length)return 0;
                return Math.max(0,Math.round(frame.right-Math.max(...sections.map(el=>el.getBoundingClientRect().right))));
              })(),
              panelWhitespace:(()=>{
                const results=[];
                for(const panel of document.querySelectorAll(".content .panel")){
                  const rect=panel.getBoundingClientRect();
                  if(rect.width<720||rect.height<170)continue;
                  const fields=[...panel.querySelectorAll("form,.tips,.form-grid,.field,.settings-section-body")];
                  const visible=fields.filter(el=>{
                    const r=el.getBoundingClientRect();return r.width>0&&r.height>0;
                  });
                  if(!visible.length)continue;
                  const maxRight=Math.max(...visible.map(el=>el.getBoundingClientRect().right));
                  const gap=Math.round(rect.right-maxRight);
                  if(gap>Math.max(200,rect.width*.28)){
                    results.push({panel:panel.querySelector(".panel-title")?.textContent||"",
                      width:Math.round(rect.width),unused:gap});
                  }
                }
                return results.slice(0,6);
              })()
            };
          });
          const file=role+"-"+view+".png";
          await page.screenshot({path:path.join(folder,file),fullPage:false,animations:"disabled"});
          if(["settings","overview","notifications","mail","push","profile","clientBuilder"].includes(view)&&(role==="admin-wide"||role==="user-wide"))
            await page.screenshot({path:path.join(folder,role+"-"+view+"-full.png"),fullPage:true,animations:"disabled"});
          results.push({role,view,...info,file});
        }catch(error){results.push({role,view,error:String(error).slice(0,220)});}
      }
    }finally{await context.close();}
  }
  fs.writeFileSync(path.join(folder,"layout-report.json"),JSON.stringify(results,null,2));
  const defects=results.filter(item=>item.error||item.viewportOverflow||item.clipped?.length||
    (item.viewport>=1200&&item.unusedRight>Math.max(180,item.contentWidth*.18))||
    (item.viewport>=1200&&item.panelWhitespace?.some(panel=>panel.width>=950&&panel.unused>panel.width*.55)));
  assert.equal(defects.length,0,JSON.stringify(defects.slice(0,8)));
  console.log("Captured "+results.length+" page screenshots across desktop, tablet and phone layouts.");
});


test("quality audit: inspect layout, controls, text and fonts",async()=>{
 const out=path.join(__dirname,"test-screenshots","quality-audit");
 fs.mkdirSync(out,{recursive:true});
 const results=[];
 const screens=[["desktop",1440,900,true],["laptop",1100,800,true],["tablet",768,1000,true],["phone",375,812,true],["small-phone",320,700,true],["member-phone",375,812,false]];
 for(const [role,width,height,admin] of screens){
  const {page,context}=await pageForViewport(width,height,admin);
  try{
   const views=await page.locator('nav.side-scroll button[data-view]').evaluateAll(nodes=>[...new Set(nodes.map(e=>e.dataset.view))]);
   for(const view of views){
    try{
     if(width<=800)await page.locator('button[data-action="mobile-open"]').click();
     await page.locator('nav.side-scroll button[data-view="'+view+'"]').first().click();
     await page.waitForTimeout(60);
     const metrics=await page.evaluate(()=>{
      function rect(node){const r=node.getBoundingClientRect();return {x:r.x,y:r.y,w:r.width,h:r.height,r:r.right,b:r.bottom};}
      function visible(el){const st=getComputedStyle(el),r=el.getBoundingClientRect();return !el.hidden && st.visibility!=="hidden" && st.display!=="none" &&r.width>0&&r.height>0;}
      const formGaps=[];
      const forms=[...document.querySelectorAll('form')].filter(visible);
      for(const f of forms){
       const children=[...f.children].filter(e=>visible(e)&&!["hidden"].includes(e.type));
       for(let i=0;i<children.length-1;i++){
        const a=children[i],b=children[i+1],r=rect(a),s=rect(b);
        const overlap=Math.min(r.r,s.r)-Math.max(r.x,s.x);
        if(overlap>Math.min(r.w,s.w)*.4&&s.y>=r.b-1&&s.y-r.b<8)
         formGaps.push({form:f.id||f.className,from:a.tagName+"."+a.className,to:b.tagName+"."+b.className,gap:Math.round((s.y-r.b)*10)/10});
       }
      }
      const controlGaps=[];
      for(const f of forms){
       const els=[...f.querySelectorAll('button,input:not([type="hidden"]),textarea,select')].filter(visible);
       for(let i=0;i<els.length;i++)for(let j=i+1;j<els.length;j++){
        const a=els[i],b=els[j],r=rect(a),s=rect(b);
        if(!(a.matches('button')||b.matches('button')))continue;
        const overlapY=Math.min(r.b,s.b)-Math.max(r.y,s.y);
        const overlapX=Math.min(r.r,s.r)-Math.max(r.x,s.x);
        if(overlapY>Math.min(r.h,s.h)*.65){
           const gap=Math.max(r.x,s.x)-Math.min(r.r,s.r);
           if(gap>=0&&gap<8)controlGaps.push({parent:f.id,a:a.tagName,b:b.tagName,gap:Math.round(gap)});
        }else if(overlapX>Math.min(r.w,s.w)*.65){
           const gap=Math.max(r.y,s.y)-Math.min(r.b,s.b);
           if(gap>=0&&gap<8)controlGaps.push({parent:f.id,a:a.tagName,b:b.tagName,gap:Math.round(gap)});
        }
       }
      }
      const wrapped=[];
      for(const btn of [...document.querySelectorAll('button')].filter(visible)){
       const first=[...btn.childNodes].filter(n=>n.nodeType===Node.TEXT_NODE&&n.textContent.trim());
       const allRects=[];
       for(const n of first){const range=document.createRange();range.selectNodeContents(n);allRects.push(...[...range.getClientRects()])}
       const ys=[...new Set(allRects.filter(x=>x.width>0).map(r=>Math.round(r.y)))];
       if(ys.length>1)wrapped.push({label:btn.innerText.slice(0,50),lines:ys.length,cls:btn.className});
      }
      const clips=[...document.querySelectorAll('.page-head h1,.panel-title,.btn,.nav-link,.field label,.settings-highlight h3')].filter(visible)
         .filter(e=>e.scrollWidth>e.clientWidth+3).slice(0,20).map(e=>({text:e.textContent?.slice(0,32),cls:e.className,w:e.clientWidth,scroll:e.scrollWidth}));
      return {title:document.querySelector('h1')?.textContent||'',
        pageWidth:document.documentElement.scrollWidth,viewport:innerWidth,
        fonts:getComputedStyle(document.querySelector('h1')||document.body).fontFamily,
        formCount:forms.length,formGaps,controlGaps,wrapped,clips};
     });
     if(view==="overview"||view==="settings"||view==="notifications"||view==="mail"||view==="clientBuilder"||view==="push"||view==="contacts"||view==="server"){
      await page.screenshot({path:path.join(out,role+"-"+view+".png"),fullPage:true,animations:"disabled"});
     }else{
      await page.screenshot({path:path.join(out,role+"-"+view+".png"),fullPage:false,animations:"disabled"});
     }
     results.push({role,view,...metrics});
    }catch(err){results.push({role,view,error:String(err).slice(0,300)});}
   }
  }finally{await context.close()}
 }
 const data=JSON.stringify(results,null,2);
 fs.writeFileSync(path.join(out,"report.json"),data);
 const issues=results.filter(x=>x.error||x.formGaps?.length||x.controlGaps?.length||x.wrapped?.length||x.clips?.length||x.pageWidth>x.viewport+2);
 assert.equal(issues.length,0,"Layout defects: "+JSON.stringify(issues.slice(0,8)));
 console.log("Checked "+results.length+" responsive page screenshots and control spacing.");
});



test("modal audit: inspect all creation and editing drawers",async()=>{
 const out=path.join(__dirname,"test-screenshots","quality-audit","drawers");
 fs.mkdirSync(out,{recursive:true});
 const reports=[];
 for(const [role,width,height] of [["desktop",1440,900],["phone",375,812],["small-phone",320,700]]){
  const {context,page}=await pageForViewport(width,height,true);
  try{
   const nav=await page.locator('nav.side-scroll button[data-view]').evaluateAll(nodes=>[...new Set(nodes.map(x=>x.dataset.view))]);
   for(const view of nav){
    if(width<=800)await page.locator('button[data-action="mobile-open"]').click();
    await page.locator('nav.side-scroll button[data-view="'+view+'"]').first().click();
    const create=page.locator('.content button[data-action="create"]').first();
    if(!await create.count())continue;
    try{
     await create.click();
     const drawer=page.locator('.drawer');
     if(!await drawer.count()){reports.push({role,view,error:"no drawer"});continue;}
     const m=await page.evaluate(()=>{
      const d=document.querySelector('.drawer'),body=d.querySelector('.drawer-body'),foot=d.querySelector('.drawer-footer');
      const rect=e=>e.getBoundingClientRect(),visible=e=>e&&getComputedStyle(e).display!=="none"&&rect(e).width>0;
      const r=rect(d),rBody=rect(body),buttons=[...foot.querySelectorAll('button')].filter(visible);
      const buttonGaps=[];
      for(let i=1;i<buttons.length;i++){
       const a=rect(buttons[i-1]),b=rect(buttons[i]),gap=b.left-a.right;
       if(gap<8&&b.top<a.bottom)buttonGaps.push({gap,one:buttons[i-1].textContent,two:buttons[i].textContent});
      }
      const fields=[...d.querySelectorAll('.form-grid .field')].filter(visible);
      const widths=fields.filter(e=>rect(e).right>r.right-6||rect(e).left<r.left+6).slice(0,4).map(e=>e.textContent.slice(0,30));
      return{width:r.width,viewport:innerWidth,right:r.right,bodyInset:rBody.left-r.left,
       footerButtonGaps:buttonGaps,fieldOverflow:widths,fields:fields.length,
       documentWidth:document.documentElement.scrollWidth,
       scrollHeight:d.scrollHeight,viewportHeight:innerHeight};
     });
     await page.screenshot({path:path.join(out,role+"-"+view+".png"),fullPage:false,animations:"disabled"});
     reports.push({role,view,...m});
     await page.locator('.drawer-head button[data-action="close-modal"]').click();
    }catch(err){reports.push({role,view,error:String(err).slice(0,250)});}
   }
  }finally{await context.close()}
 }
 fs.writeFileSync(path.join(out,"report.json"),JSON.stringify(reports,null,2));
 const issues=reports.filter(x=>x.error||x.fieldOverflow?.length||x.footerButtonGaps?.length||x.documentWidth>x.viewport+2||x.right>x.viewport+3);
 assert.equal(issues.length,0,"Drawer layout defects: "+JSON.stringify(issues.slice(0,8)));
 console.log("Checked "+reports.length+" creation drawer screenshots.");
});


}

if(process.env.RUSTDESK_VISUAL_AUDIT==="1"){
test("responsive data tables keep columns readable across screen sizes",async()=>{
  const folder=path.join(__dirname,"test-screenshots","table-layout");
  fs.mkdirSync(folder,{recursive:true});
  const report=[];
  for(const [role,width,height,isAdmin] of [
    ["desktop",1440,900,true],
    ["laptop",1024,800,true],
    ["tablet",820,1000,true],
    ["small-tablet",768,1024,true],
    ["phone",375,812,true],
    ["small-phone",320,700,true],
    ["member-phone",375,812,false]
  ]){
    const {context,page}=await pageForViewport(width,height,isAdmin);
    try{
      const keys=await page.locator('nav.side-scroll button[data-view]').evaluateAll(links=>
        [...new Set(links.map(link=>link.dataset.view).filter(Boolean))]);
      for(const key of keys){
        if(width<=800)await page.locator('button[data-action="mobile-open"]').click();
        await page.locator('nav.side-scroll button[data-view="'+key+'"]').first().click();
        await page.waitForFunction(()=>!document.querySelector(".loading-table"),null,{timeout:10000});
        const table=page.locator(".data-table");
        if(await table.count()===0)continue;
        const result=await page.evaluate(()=>{
          const table=document.querySelector(".data-table");
          const region=table.closest(".table-scroll");
          const cards=table.closest(".panel").querySelector(".mobile-list");
          const visibleTable=getComputedStyle(region).display!=="none";
          const headings=[...table.querySelectorAll("thead th")];
          const cells=[...table.querySelectorAll("tbody tr:first-child td")];
          const getWidth=element=>element.getBoundingClientRect().width;
          const firstColumn=table.querySelector("colgroup col");
          const direction=table.querySelector('tbody td[data-column="direction"] span');
          const device=table.querySelector('tbody td[data-column="id"], tbody td[data-column="device_id"]');
          const oneLine=(span)=>{
            if(!span)return true;
            const s=getComputedStyle(span);
            const lineHeight=parseFloat(s.lineHeight)||20;
            return span.getBoundingClientRect().height<=lineHeight*1.4;
          };
          const narrow=cells.filter(td=>{
            const field=td.getAttribute("data-column");
            const value=td.textContent.trim();
            if(td.classList.contains("cell-multiline")||td.classList.contains("cell-actions"))return false;
            return value.length>=4&&getWidth(td)<100;
          }).map(td=>({field:td.getAttribute("data-column"),value:td.textContent.trim(),width:Math.round(getWidth(td))}));
          const expectedWidth=parseFloat(table.style.getPropertyValue("--table-min-width"))||0;
          const cardsVisible=getComputedStyle(cards).display!=="none";
          const cardItems=[...cards.querySelectorAll(".mobile-item")];
          const mobileField=cardItems[0]?.querySelector("dd");
          return{
            pageWidth:document.documentElement.scrollWidth,
            viewport:innerWidth,
            tableVisible:visibleTable,
            cardsVisible,
            columns:headings.length,
            columnWidth:Math.round(getWidth(firstColumn)),
            minWidth:expectedWidth,
            renderedTableWidth:Math.round(getWidth(table)),
            regionWidth:Math.round(getWidth(region)),
            cardCount:cardItems.length,
            mobileFieldWidth:mobileField?Math.round(getWidth(mobileField)):0,
            narrow,nonwrappingDirection:direction?.querySelector('.connection-direction')?
              direction.scrollWidth<=direction.clientWidth+1:oneLine(direction),
            nonwrappingDevice:!device||[...device.querySelectorAll(".entity-link-id,.device-reference-id")].
             every(id=>id.scrollWidth<=id.clientWidth+2),
            firstCellText:cells[0]?.textContent.trim()||"",
            hasScrollableRegion:region.scrollWidth>region.clientWidth+1
          };
        });
        assert.ok(result.pageWidth<=result.viewport+2,
          "Page "+key+" overflows at "+role+": "+JSON.stringify(result));
        assert.equal(result.tableVisible,width>900,
          "Unexpected table visibility on "+role+" "+key);
        if(width>900){
          assert.equal(result.narrow.length,0,
            "Narrow table cells on "+role+" "+key+": "+JSON.stringify(result.narrow));
          assert.ok(result.renderedTableWidth>=result.minWidth-2,
            "Table lost its required minimum width on "+role+" "+key);
          assert.ok(result.nonwrappingDirection,
            "Connection direction wrapped on "+role+" "+key);
          assert.ok(result.nonwrappingDevice,
            "Device identifier wrapped on "+role+" "+key);
          if(result.minWidth>result.regionWidth+2)
            assert.ok(result.hasScrollableRegion,"Wide table cannot scroll on "+role+" "+key);
          const cellWidths=await page.locator(".data-table tbody tr:first-child td:not(.cell-actions)").evaluateAll(cells=>
            cells.map(cell=>({label:cell.dataset.column,width:cell.getBoundingClientRect().width})));
          assert.ok(cellWidths.every(item=>item.label==="direction"?item.width>=48:
            item.label==="id"?item.width>=70:item.width>=78),
            "Found compressed columns in "+role+" "+key+": "+JSON.stringify(cellWidths));
        }else{
          assert.ok(result.cardsVisible&&result.cardCount>0,
            "Detail cards are missing on "+role+" "+key);
          assert.ok(result.mobileFieldWidth>=88,
            "Mobile field content is too narrow on "+role+" "+key);
        }
        await page.mouse.move(width-8,height-8);
        const file=role+"-"+key+".png";
        await page.screenshot({
          path:path.join(folder,file),fullPage:width<=900,animations:"disabled"
        });
        if(result.tableVisible&&result.hasScrollableRegion){
          const scroller=page.locator(".table-scroll");
          if(result.renderedTableWidth>result.regionWidth*1.8){
            await scroller.evaluate(element=>{
              element.scrollLeft=(element.scrollWidth-element.clientWidth)/2;
            });
            await page.screenshot({
              path:path.join(folder,role+"-"+key+"-middle.png"),animations:"disabled"
            });
          }
          const end=await scroller.evaluate(element=>{
            element.scrollLeft=element.scrollWidth;
            return element.scrollLeft;
          });
          assert.ok(end>0,"Cannot scroll to the last column of "+key);
          await page.screenshot({
            path:path.join(folder,role+"-"+key+"-end.png"),animations:"disabled"
          });
        }
        report.push({role,view:key,...result,file});
      }
    }finally{await context.close()}
  }
  fs.writeFileSync(path.join(folder,"table-layout-report.json"),JSON.stringify(report,null,2));
  assert.ok(report.length>=100,
    "Expected to inspect every populated table in different viewport sizes");
  console.log("Verified "+report.length+" responsive table screenshots.");
});
}

test("navigation groups remain stable while opening lower items",async()=>{
  const {context,page}=await pageForViewport(1440,850,true);
  try{
    const sidebar=page.locator(".side-scroll");
    const headings=await page.locator(".side-section-toggle").allTextContents();
    assert.ok(headings.includes("设备管理"));
    assert.ok(headings.includes("审计管理"));
    await page.locator('button[data-section="系统管理"]').click();
    assert.equal(await page.locator('button[data-section="系统管理"]').getAttribute("aria-expanded"),"false");
    await page.locator('button[data-section="系统管理"]').click();
    await sidebar.evaluate(node=>node.scrollTop=node.scrollHeight);
    const target=page.locator('nav button[data-view="settings"]');
    await target.scrollIntoViewIfNeeded();
    const before=await sidebar.evaluate(node=>node.scrollTop);
    await target.click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="设置中心");
    const after=await sidebar.evaluate(node=>node.scrollTop);
    const placement=await target.evaluate(element=>{
      const container=element.closest(".side-scroll").getBoundingClientRect();
      const button=element.getBoundingClientRect();
      return {visible:button.top>=container.top-2&&button.bottom<=container.bottom+2};
    });
    assert.ok(placement.visible,"the selected navigation item must remain visible after a page change");
    assert.ok(after>=0&&before>=0,"navigation scroll positions must remain valid");
  }finally{await context.close();}
});

test("device inventories have separate owner and administration navigation",async()=>{
  const owner=await pageForViewport(1360,850,false);
  const administrator=await pageForViewport(1360,850,true);
  try{
    assert.equal(await owner.page.locator('nav button[data-view="devices"]').count(),0);
    assert.equal(await owner.page.locator('nav button[data-view="mydevices"]').count(),1);
    assert.equal(await administrator.page.locator('nav button[data-view="devices"]').count(),1);
    assert.equal(await administrator.page.locator('nav button[data-view="mydevices"]').count(),1);
    await owner.page.locator('nav button[data-view="mydevices"]').click();
    await owner.page.waitForFunction(()=>document.querySelector("h1")?.textContent==="我的设备");
  }finally{await owner.context.close();await administrator.context.close();}
});

test("administrator group editing sends update endpoint and table headings sort",async()=>{
  const {context,page}=await pageForViewport(1360,850,true);
  try{
    await page.locator('nav button[data-view="groups"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="用户分组");
    const heading=page.locator('button[data-action="sort-table"][data-column="name"]');
    await heading.click();
    assert.equal(await page.locator('th[data-column="name"]').getAttribute("aria-sort"),"ascending");
    await heading.click();
    assert.equal(await page.locator('th[data-column="name"]').getAttribute("aria-sort"),"descending");
    await page.locator('button[data-action="edit"]').first().click();
    const form=page.locator("#edit-form");
    await form.waitFor({state:"visible"});
    await form.locator('[name="name"]').fill("更新后的分组");
    let requestPath="";
    await page.route("**/api/admin/group/update",async route=>{
      requestPath=new URL(route.request().url()).pathname;
      await route.fulfill({status:200,contentType:"application/json",body:JSON.stringify({code:0,data:{}})});
    });
    await page.locator('[type="submit"][form="edit-form"]').click();
    await page.waitForTimeout(300);
    assert.equal(requestPath,"/api/admin/group/update");
  }finally{await context.close();}
});

test("personal session screens load account-owned records and submit session actions",async()=>{
  const {context,page}=await pageForViewport(1360,900,false);
  try{
    await page.locator('nav.side-scroll button[data-view="myactiveSessions"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="我的活动远程连接" &&
      !document.querySelector(".content .loading-table") &&
      !!document.querySelector('.table-scroll [data-action="session-disconnect"]'));
    assert.match(await page.locator(".content").innerText(),/office/);
    page.on("dialog",dialog=>dialog.accept());
    const disconnection=page.waitForRequest(req=>req.url().endsWith("/api/admin/my/session/disconnect")&&req.method()==="POST");
    await page.locator('.table-scroll [data-action="session-disconnect"]').click();
    const disconnectPayload=(await disconnection).postDataJSON();
    assert.equal(disconnectPayload.device_id,"office");
    assert.equal(disconnectPayload.conn_id,301);
    await page.locator('nav.side-scroll button[data-view="myDisconnectHistory"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="我的结束连接记录"&&!document.querySelector(".content .loading-table"));
    await page.locator('.table-scroll tbody tr:not(.table-detail-row)').first().waitFor({state:"visible"});
    assert.match(await page.locator(".content").innerText(),/office/);
    await page.locator('nav.side-scroll button[data-view="mysessions"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="我的登录会话"&&!document.querySelector(".content .loading-table"));
    await page.locator('.table-scroll tbody tr:not(.table-detail-row)').first().waitFor({state:"visible"});
    assert.match(await page.locator(".content").innerText(),/192.0.2.1/);
    const revoked=page.waitForRequest(req=>req.url().endsWith("/api/admin/my/user_token/revoke")&&req.method()==="POST");
    await page.locator('.table-scroll [data-action="session-revoke"]').first().click();
    assert.equal((await revoked).postDataJSON().id,61);
  }finally{await context.close();}
});

test("server management renders categorized API replies as metrics and tables",async()=>{
  const {context,page}=await pageForViewport(1440,900,true);
  try{
    await page.locator('nav button[data-view="server"]').click();
    const request=page.waitForRequest(req=>req.url().endsWith("/api/admin/rustdesk/execute")&&req.method()==="POST");
    await page.locator('.server-tabs .server-tab[data-tab="relay"]').click();
    const params=(await request).postDataJSON();
    assert.equal(params.target,"21117");
    assert.equal(params.cmd,"usage");
    await page.locator(".server-result-table tbody tr").waitFor();
    assert.match(await page.locator(".server-result").innerText(),/192.0.2.5/);
    const metric=page.waitForResponse(res=>res.url().endsWith("/api/admin/rustdesk/execute")&&res.request().method()==="POST");
    await page.locator('[data-action="server-category"][data-category="性能与带宽"]').click();
    await page.locator('button[data-action="server-select"][data-id="relay-speed-read"]').click();
    await metric;
    await page.getByText("12.5",{exact:false}).first().waitFor();
    assert.match(await page.locator(".server-result").innerText(),/Mb\/s/);
  }finally{await context.close();}
});

test("interactive server management presents form explanations",async()=>{
  const {context,page}=await pageForViewport(1360,850,true);
  try{
    await page.locator('nav button[data-view="server"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="服务器管理");
    await page.locator('.server-tabs .server-tab[data-tab="id"]').click();
    await page.locator('[data-action="server-category"][data-category="访问与网络记录"]').click();
    await page.locator('button[data-action="server-select"][data-id="id-block-read"]').click();
    const form=page.locator("#command-form");
    assert.equal(await form.locator('[name="option"]').count(),1);
    await form.locator('[name="option"]').fill("invalid-ip");
    await page.locator("#server-result .loading-table").waitFor({state:"detached"});
    assert.equal(await form.locator('[name="option"]').inputValue(),"invalid-ip");
    await form.locator('[data-action="server-modify"][data-id="id-block-add"]').click();
    await page.locator(".toast-wrap .toast.error").waitFor({state:"visible",timeout:5000});
    assert.match(await page.locator(".toast-wrap").innerText(),/有效的 IPv4 或 IPv6/);
  }finally{await context.close();}
});


test("server editor preserves unsaved values through refresh and theme changes",async()=>{
  for(const width of [390,1360]){
    const {context,page}=await pageForViewport(width,850,true);
    try{
      if(width<600)await page.locator('button[data-action="mobile-open"]').click();
      await page.locator('nav button[data-view="server"]').click();
      await page.locator('.server-tab[data-tab="id"]').click();
      await page.locator('#server-result .server-result-table').waitFor();
      const input=page.locator('#command-form [name="option"]');
      await input.fill("relay-edited.example.test:21117");
      await page.locator('[data-action="theme"]').click();
      assert.equal(await input.inputValue(),"relay-edited.example.test:21117");
      const refreshed=page.waitForResponse(res=>res.url().endsWith("/api/admin/rustdesk/execute")&&res.request().method()==="POST");
      await page.locator('.top-actions [data-action="refresh"]').click();
      await refreshed;
      await page.locator('#server-result .loading-table').waitFor({state:"detached"});
      assert.equal(await input.inputValue(),"relay-edited.example.test:21117");
      await page.locator('[data-action="server-select"][data-id="id-relay-state"]').click();
      const policy=page.locator('#server-policy-value');
      await page.locator('#server-result .server-bool-state').waitFor();
      assert.equal(await policy.inputValue(),"yes");
      await policy.selectOption("no");
      const refreshedPolicy=page.waitForResponse(res=>res.url().endsWith("/api/admin/rustdesk/execute")&&res.request().method()==="POST");
      await page.locator('.top-actions [data-action="refresh"]').click();
      await refreshedPolicy;
      await page.locator('#server-result .loading-table').waitFor({state:"detached"});
      assert.equal(await policy.inputValue(),"no");
      assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=window.innerWidth+2));
    }finally{await context.close();}
  }
});

test("batch management forms resolve records through searchable dialogs",async()=>{
  const {context,page}=await pageForViewport(1360,860,true);
  try{
    await page.locator('nav.side-scroll [data-view="deployed"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="设备部署记录"&&!document.querySelector(".content .loading-table"));
    await page.locator('[data-action="deployment-batch-approve"]').click();
    await page.locator('.drawer [data-target="deployment-batch-ids"] [data-action="picker-open"]').click();
    const deploymentDialog=page.locator('.picker-dialog');
    await deploymentDialog.locator('.picker-query').fill("office");
    await deploymentDialog.locator('[data-action="picker-search"]').click();
    await deploymentDialog.locator('[data-action="picker-select"][data-id="8"]').click();
    await deploymentDialog.locator('[data-action="picker-close"]').first().click();
    assert.equal(await page.locator('#deployment-batch-ids').inputValue(),"8");
    const deploymentReq=page.waitForRequest(req=>req.url().endsWith("/api/admin/device_deployment/batchStatus")&&req.method()==="POST");
    await page.locator('[data-action="deployment-batch-submit"]').click();
    assert.deepEqual((await deploymentReq).postDataJSON().ids,[8]);
    await page.locator('.drawer').waitFor({state:"detached"});

    await page.locator('nav.side-scroll [data-view="trash"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="地址簿回收站"&&!document.querySelector(".content .loading-table"));
    await page.locator('[data-action="trash-batch-restore"]').click();
    await page.locator('.drawer [data-target="trash-batch-ids"] [data-action="picker-open"]').click();
    const trashDialog=page.locator('.picker-dialog');
    await trashDialog.locator('.picker-query').fill("deleted-desk");
    await trashDialog.locator('[data-action="picker-search"]').click();
    await trashDialog.locator('[data-action="picker-select"][data-id="13"]').click();
    await trashDialog.locator('[data-action="picker-close"]').first().click();
    assert.equal(await page.locator('#trash-batch-ids').inputValue(),"13");
    const restoreReq=page.waitForRequest(req=>req.url().endsWith("/api/admin/my/address_book/trash/batchRestore")&&req.method()==="POST");
    await page.locator('[data-action="trash-batch-submit"]').click();
    assert.deepEqual((await restoreReq).postDataJSON().row_ids,[13]);
    await page.locator('.drawer').waitFor({state:"detached"});

    await page.locator('nav.side-scroll [data-view="myRules"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="我的地址簿共享规则");
    await page.locator('[data-action="rules-batch-share"]').click();
    await page.locator('.drawer [data-picker-field="collection_id"] [data-action="picker-open"]').click();
    await page.locator('.picker-dialog .picker-query').fill("个人地址簿");
    await page.locator('.picker-dialog [data-action="picker-search"]').click();
    await page.locator('.picker-dialog [data-action="picker-select"][data-id="4"]').click();
    assert.equal(await page.locator('#rules-batch-collection').inputValue(),"4");
    await page.locator('.drawer [data-target="rules-batch-users"] [data-action="picker-open"]').click();
    await page.locator('.picker-dialog .picker-query').fill("alice");
    await page.locator('.picker-dialog [data-action="picker-search"]').click();
    await page.locator('.picker-dialog [data-action="picker-select"][data-id="11"]').click();
    await page.locator('.picker-dialog [data-action="picker-close"]').first().click();
    const ruleReq=page.waitForRequest(req=>req.url().endsWith("/api/admin/my/address_book_collection_rule/batch")&&req.method()==="POST");
    await page.locator('[data-action="rules-batch-submit"]').click();
    const ruleBody=(await ruleReq).postDataJSON();
    assert.equal(ruleBody.collection_id,4);
    assert.deepEqual(ruleBody.target_user_ids,[11]);
  }finally{await context.close();}
});


test("OIDC group selector saves multiple selected group identifiers",async()=>{
  const {context,page}=await pageForViewport(1440,900,true);
  try{
    await page.locator('nav.side-scroll [data-view="oauth"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="OIDC / SSO");
    await page.locator('[data-action="create"]').click();
    await page.locator('#edit-form input[name="client_id"]').fill("test-client");
    await page.locator('#edit-form input[name="client_secret"]').fill("test-secret");
    await page.locator('.drawer [data-target="auto_group_ids"] [data-action="picker-open"]').click();
    const dialog=page.locator(".picker-dialog");
    await dialog.locator(".picker-query").fill("帮助台");
    await dialog.locator('[data-action="picker-search"]').click();
    await dialog.locator('[data-action="picker-select"][data-id="2"]').click();
    await dialog.locator(".picker-query").fill("研究人员");
    await dialog.locator('[data-action="picker-search"]').click();
    await dialog.locator('[data-action="picker-select"][data-id="3"]').click();
    await dialog.locator('[data-action="picker-close"]').first().click();
    assert.equal(await page.locator('#edit-form input[name="auto_group_ids"]').inputValue(),"2,3");
    const saved=page.waitForRequest(req=>req.url().endsWith("/api/admin/oauth/create")&&req.method()==="POST");
    await page.locator('[type="submit"][form="edit-form"]').click();
    const data=(await saved).postDataJSON();
    assert.equal(data.auto_group_ids,"2,3");
  }finally{await context.close();}
});

test("device and user names open detail panels with management links",async()=>{
  const {context,page}=await pageForViewport(1440,900,true);
  try{
    await page.locator('nav.side-scroll button[data-view="devices"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="设备管理");
    const device=page.locator('.table-scroll [data-action="entity-detail"][data-entity-type="device"]').first();
    await device.click();
    await page.locator('.drawer[aria-label="设备信息"]').waitFor();
    assert.match(await page.locator(".drawer").innerText(),/设备 ID/);
    assert.equal(await page.locator(".drawer .device-status-dot").count()>0,true);
    await page.locator('[data-action="entity-open-list"]').click();
    assert.match(await page.locator("#table-search").inputValue(),/office|managed/);
    await page.locator('nav.side-scroll button[data-view="users"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="用户账户");
    await page.locator('.table-scroll [data-action="entity-detail"][data-entity-type="user"]').first().click();
    await page.locator('.drawer[aria-label="用户信息"]').waitFor();
    await page.locator('.drawer .entity-data-row').getByText('用户名',{exact:true}).waitFor();
    assert.match(await page.locator(".drawer").innerText(),/用户名/);
    assert.equal(await page.locator('[data-action="entity-open-list"]').count(),0);
    assert.equal(await page.locator('[data-action="entity-admin-edit"]').count(),1);
  }finally{await context.close();}
});

test("direct entity links from WebClient open the authorized detail view",async()=>{
  const {context,page}=await pageForViewport(1440,900,false);
  try{
    await page.goto(baseUrl+"/_admin/#/overview?entity=device&value=office",{waitUntil:"networkidle"});
    await page.locator('.drawer[aria-label="设备信息"]').waitFor();
    assert.match(await page.locator(".drawer").innerText(),/office/);
  }finally{await context.close();}
});

// The administrator's selected file stays inside Chromium for local packaging.
test("browser-local installer packages download without sending their source files to the API",async()=>{
  const {context,page}=await pageForViewport(1440,900,true);
  try{
    await page.locator('nav.side-scroll button[data-view="clientBuilder"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="客户端安装包构建");
    await page.locator("#client-host").fill("desk.example.test:21116");
    await page.locator("#client-public_key").fill(Buffer.alloc(32,7).toString("base64"));
    await page.locator("#client-api_server").fill("https://desk.example.test");
    const uploadRequests=[];
    page.on("request",request=>{
      if(["POST","PATCH","PUT"].includes(request.method()))uploadRequests.push(request.url());
    });
    const input=page.locator("#client-local-file");
    const content=Buffer.concat([Buffer.from("MZ"),Buffer.alloc(256,17)]);
    await input.setInputFiles({name:"rustdesk-test.exe",mimeType:"application/octet-stream",buffer:content});
    let downloadPromise=page.waitForEvent("download");
    await page.locator('[data-action="client-build-local"]').click();
    let download=await downloadPromise;
    assert.match(download.suggestedFilename(),/^rustdesk-licensed-[A-Za-z0-9_-]+[.]exe$/);
    assert.deepEqual(fs.readFileSync(await download.path()),content);
    const saved=page.locator('[data-action="client-build"][data-id="2"]');
    await page.locator('#client-host').fill('unsaved.example.test');
    assert.equal(await saved.textContent(),'用此配置在本机生成');
    downloadPromise=page.waitForEvent('download');await saved.click();download=await downloadPromise;
    const config=JSON.parse(Buffer.from(download.suggestedFilename().slice(17,-4).split('').reverse().join(''),'base64url'));
    assert.equal(config.host,'desk.example.test:21116');
    assert.deepEqual(fs.readFileSync(await download.path()),content);
    await page.locator('[data-action="client-edit"][data-id="2"]').click();
    assert.equal(await input.evaluate(node=>node.files[0].name),'rustdesk-test.exe');
    assert.ok(await page.locator('[data-action="client-retry"]').isDisabled());
    await page.locator("#client-platform").selectOption("linux-x64");
    await input.setInputFiles({name:"rustdesk-test.deb",mimeType:"application/octet-stream",
      buffer:Buffer.concat([Buffer.from("!<arch>\n"),Buffer.alloc(256,19)])});
    downloadPromise=page.waitForEvent("download");
    await page.locator('[data-action="client-build-local"]').click();
    download=await downloadPromise;
    assert.equal(download.suggestedFilename(),"rustdesk-local-linux-x64-configured.zip");
    const zipped=fs.readFileSync(await download.path());
    assert.equal(zipped.readUInt32LE(0),0x04034b50);
    assert.ok(zipped.includes(Buffer.from("install-and-configure.sh")));
    await saved.click();
    await page.locator('.toast.error').filter({hasText:'所选平台需要合法的 .exe 安装文件名'}).waitFor();
    assert.equal(uploadRequests.length,0,"local generation must not upload a file or create a server task");
    await page.locator('[data-action="client-clear-file"]').click();
    assert.equal(await saved.textContent(),'获取官方安装包');
    const posted=page.waitForRequest(r=>r.method()==='POST'&&r.url().endsWith('/client_builder/tasks'));
    await saved.click();assert.deepEqual((await posted).postDataJSON(),{profile_id:2});
  }finally{await context.close();}
});

test("the active primary navigation category can collapse and stays collapsed after reload",async()=>{
  const {context,page}=await pageForViewport(1360,850,false);
  try{
    const toggle=page.locator('nav button[data-section="工作空间"]');
    assert.equal(await toggle.getAttribute("aria-expanded"),"true");
    await toggle.click();
    assert.equal(await toggle.getAttribute("aria-expanded"),"false");
    assert.equal(await page.locator('nav button[data-view="overview"]').isVisible(),false);
    await page.reload({waitUntil:"networkidle"});
    assert.equal(await toggle.getAttribute("aria-expanded"),"false");
    await toggle.click();
    assert.equal(await page.locator('nav button[data-view="overview"]').isVisible(),true);
  }finally{await context.close();}
});

test("server-side table sorting keeps one order when moving between pages",async()=>{
  const {context,page}=await pageForViewport(1360,850,true);
  try{
    await page.locator('nav button[data-view="groups"]').click();
    await page.locator('.pager-size').first().selectOption("20");
    const requested=[];
    page.on("request",req=>{
      const url=new URL(req.url());
      if(url.pathname.endsWith("/api/admin/group/list")&&url.searchParams.has("sort_by")){
        requested.push({sort:url.searchParams.get("sort_by"),
          dir:url.searchParams.get("sort_dir"),page:Number(url.searchParams.get("page"))});
      }
    });
    await page.locator('[data-action="sort-table"][data-column="name"]').click();
    await page.locator('tbody tr').first().waitFor({state:"visible"});
    assert.match(await page.locator("tbody").innerText(),/A Group/);
    await page.locator('[data-action="page-index"][aria-label="下一页"]').first().click();
    await page.waitForFunction(()=>document.querySelector(".pager")?.textContent.includes("第 2 / 2"));
    assert.match(await page.locator("tbody").innerText(),/U Group/);
    assert.ok(requested.some(x=>x.sort==="name"&&x.dir==="asc"&&x.page===1));
    assert.ok(requested.some(x=>x.sort==="name"&&x.dir==="asc"&&x.page===2));
    await page.locator('[data-action="sort-table"][data-column="name"]').click();
    assert.match(await page.locator("tbody").innerText(),/W Group/);
    assert.ok(requested.some(x=>x.dir==="desc"&&x.page===1));
  }finally{await context.close();}
});

test("ordinary user can search users by nickname and inspect shared device details",async()=>{
  const {context,page}=await pageForViewport(1360,900,false);
  try{
    await page.locator('nav button[data-view="contacts"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="联系人" &&
      !document.querySelector(".content .loading-table"));
    const picker=page.locator('#contact-form .entity-picker');
    await picker.locator('[data-action="picker-open"]').click();
    await page.locator('.picker-dialog .picker-query').fill("Ali");
    await page.locator('.picker-dialog [data-action="picker-search"]').click();
    await page.locator('.picker-dialog [data-action="picker-select"][data-id="11"]').waitFor();
    await page.locator('.picker-dialog [data-action="picker-select"][data-id="11"]').click();
    assert.equal(await picker.locator('input[name="user_id"]').inputValue(),"11");
    await page.goto(baseUrl+"/_admin/#/overview?entity=device&value=shared-desk",{waitUntil:"networkidle"});
    const drawer=page.locator('.drawer[aria-label="设备信息"]');
    await drawer.waitFor({state:"visible"});
    await page.waitForFunction(()=>document.querySelector(".drawer")?.textContent.includes("实验室电脑"));
    assert.match(await drawer.innerText(),/alice/);
    await drawer.locator('[data-action="entity-open-list"]').click();
    assert.equal(await page.locator("h1").textContent(),"共享设备");
  }finally{await context.close();}
});

test("device whitelist supports multiple searches and manually entered external IDs",async()=>{
  const {context,page}=await pageForViewport(1360,900,true);
  try{
    await page.locator('nav button[data-view="policies"]').click();
    await page.locator('button[data-action="create"]').click();
    const picker=page.locator('.drawer .entity-picker[data-target="id_whitelist"]');
    await picker.waitFor({state:"visible"});
    assert.match(await picker.innerText(),/所有设备/);
    await picker.locator(".picker-manual-value").fill("desk-*");
    await picker.locator('[data-action="picker-manual-add"]').click();
    assert.equal(await picker.locator('input[name="id_whitelist"]').inputValue(),"desk-*");
    await picker.locator('[data-action="picker-open"]').click();
    await page.locator('.picker-dialog .picker-query').fill("office");
    await page.locator('.picker-dialog [data-action="picker-search"]').click();
    await page.locator('.picker-dialog [data-action="picker-select"][data-id="office"]').click();
    await page.locator('.picker-dialog [data-action="picker-close"]').first().click();
    assert.equal(await picker.locator('input[name="id_whitelist"]').inputValue(),"desk-*,office");
    assert.ok(await picker.locator(".device-status-dot").count()>=1);
  }finally{await context.close();}
});

test("device connection opens the original RustDesk remote controls and supports fullscreen", {timeout:90000},async()=>{
  const {context,page}=await pageForViewport(1440,900,false);
  const nativeErrors=[];
  try{
    await page.locator('nav.side-scroll button[data-view="mydevices"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="我的设备");
    const opening=page.waitForEvent("popup");
    await page.locator('.table-scroll [data-action="device-connect"]').first().click();
    const popup=await opening;
    popup.on("pageerror",err=>nativeErrors.push("pageerror: "+(err.stack||err.message).slice(0,1600)));
    popup.on("console",entry=>{const value=entry.text();if(nativeErrors.length<120)nativeErrors.push(entry.type()+": "+value.slice(0,600));});
    await popup.waitForLoadState("load");
    const location=new URL(popup.url());
    assert.equal(location.pathname,"/webclient2/");
    assert.equal(location.searchParams.get("id"),"office");
    assert.equal(await popup.locator("#v2-id").inputValue(),"office");
    assert.equal(await popup.locator('.stage-toolbar, #v2-active-device-id').count(),0);
    const frame=popup.frameLocator("#v2-native-client");
    await frame.locator("flt-glass-pane").first().waitFor({state:"attached",timeout:40000});
    try{
      await popup.waitForFunction(()=>{
        const child=document.querySelector("#v2-native-client")?.contentWindow;
        return child?.__rustdeskNativeSessionSeen==="office";
      },null,{timeout:20000});
    }catch(error){
      const debug=await popup.evaluate(()=>{
        const frame=document.querySelector("#v2-native-client");
        const child=frame?.contentWindow;
        const pane=child?.document?.querySelector("flt-glass-pane");
        const paneStyle=pane?child.getComputedStyle(pane):null;
        const frameStyle=frame?getComputedStyle(frame):null;
        return {parentUrl:location.href, iframeSrc:frame?.src, iframeReady:child?.document?.readyState,
          frameClasses:frame?.className, frameStyle:frameStyle?{display:frameStyle.display,visibility:frameStyle.visibility,opacity:frameStyle.opacity}:null,
          childUrl:child?.location?.href,childHTML:child?.document?.body?.innerText?.slice(0,1500),
          childDom:child?.document?.body?.innerHTML?.slice(0,2400),
          paneStyle:paneStyle?{display:paneStyle.display,visibility:paneStyle.visibility,width:paneStyle.width,height:paneStyle.height}:null,
          dartScriptLoaded:!!child?.document?.querySelector('script[src*="main.dart.js"]'),
          flutter:!!pane, initHook:typeof child?.init, refreshHook:typeof child?.reloadShortcuts,
          bridgeHistory:child?.__rdBridgeCalls?.slice(-75),
          flutterViewSize:(()=>{const node=child?.document?.querySelector("flutter-view");const rect=node?.getBoundingClientRect();return rect?{width:rect.width,height:rect.height}:null})(),
          nativeSession:child?.__rustdeskNativeSessionSeen, nativeAuto:child?.__rustdeskAutoOpened,
          rendererReady:child?.rustdeskRendererReady, status:document.querySelector("#engine-state")?.textContent};
      });
      const screenshotDirectory=path.join(assetRoot,"test-screenshots");
      fs.mkdirSync(screenshotDirectory,{recursive:true});
      await popup.screenshot({path:path.join(screenshotDirectory,"webclient-v2-debug.png")}).catch(()=>{});
      throw Error("Flutter launch diagnostic: "+JSON.stringify({debug,errors:nativeErrors.slice(-35)})+"; "+error.message);
    }
    const loaded=await popup.evaluate(()=>{
      const child=document.querySelector("#v2-native-client")?.contentWindow;
      return {flutter:!!child?.document?.querySelector("flt-glass-pane"),
        bridge:typeof child?.onGlobalEvent,
        opened:child?.__rustdeskNativeSessionSeen};
    });
    assert.equal(loaded.flutter,true);
    assert.equal(loaded.bridge,"function");
    assert.equal(loaded.opened,"office");
    await popup.evaluate(()=>{
      const iframe=document.querySelector("#v2-native-client");
      window.__rustdeskRemotePerformance({
        codec:"VP9",decoder:"WebCodecs",fps:29.5,received_fps:31,
        decoded_fps:30.5,display_fps:29.5,decode_ms:4.5,render_ms:7.0,
        dropped_frames:2,decode_queue:1,encoded_kbps:2560
      },iframe.contentWindow);
    });
    assert.match(await popup.locator("#v2-performance-status").textContent(),
      /VP9 \/ WebCodecs · 显示 29\.5 帧\/秒/);
    assert.match(await popup.locator("#v2-performance-status").getAttribute("title"),
      /接收 31\.0 帧\/秒；解码完成 30\.5 帧\/秒/);
    await popup.evaluate(()=>{
      const iframe=document.querySelector("#v2-native-client");
      window.__rustdeskRemotePerformance({
        codec:"VP9",decoder:"WebCodecs · 直接显示",fps:29.5,
        received_fps:31,decoded_fps:30.5,display_fps:29.5,
        decode_ms:4.5,render_ms:0.3,dropped_frames:2,
        decode_queue:1,encoded_kbps:2560
      },iframe.contentWindow);
    });
    assert.match(await popup.locator("#v2-performance-status").textContent(),
      /WebCodecs · 直接显示 · 显示 29\.5 帧\/秒.*提交画面 0\.3 毫秒/);
    assert.match(await popup.locator("#v2-performance-status").getAttribute("title"),
      /提交时间不包括 Flutter 内部的图像导入与绘制/);
    const normal=await popup.evaluate(()=>{
      const stage=document.querySelector(".stage").getBoundingClientRect();
      const content=document.querySelector(".session-panels").getBoundingClientRect();
      const frame=document.querySelector("#v2-native-client").getBoundingClientRect();
      return {stageHeight:stage.height,contentHeight:content.height,frameHeight:frame.height};
    });
    assert.ok(normal.frameHeight>=normal.contentHeight-2,"RustDesk's native controls should fill the available remote-desktop area");
    const screenshotDirectory=path.join(assetRoot,"test-screenshots");
    fs.mkdirSync(screenshotDirectory,{recursive:true});
    await popup.screenshot({path:path.join(screenshotDirectory,"webclient-v2-native-normal.png")});
    await popup.locator("#v2-page-fullscreen").click();
    await popup.locator("#v2-fullscreen-exit").waitFor({state:"visible"});
    const pageMode=await popup.evaluate(()=>{
      const stage=document.querySelector(".stage").getBoundingClientRect();
      return {width:stage.width,height:stage.height,viewportWidth:innerWidth,viewportHeight:innerHeight};
    });
    assert.equal(pageMode.width,pageMode.viewportWidth);
    assert.equal(pageMode.height,pageMode.viewportHeight);
    await popup.screenshot({path:path.join(screenshotDirectory,"webclient-v2-native-fullscreen.png")});
    await popup.locator("#v2-fullscreen-exit").click();
    await popup.locator("#v2-fullscreen-exit").waitFor({state:"hidden"});
    await popup.locator("#v2-screen-fullscreen").click();
    await popup.waitForFunction(()=>document.fullscreenElement===document.querySelector(".stage"));
    await popup.locator("#v2-fullscreen-exit").click();
    await popup.waitForFunction(()=>document.fullscreenElement===null);

    const shortcuts=await popup.evaluate(()=>{
      const child=document.querySelector("#v2-native-client")?.contentWindow;
      const original=child.curConn;
      const sent=[];
      try{
        child.curConn={
          _sessionMode:"desktop",_peerInfo:{platform:"Windows"},
          inputKey(...args){sent.push(args);}
        };
        const options={key:"c",code:"KeyC",ctrlKey:true,bubbles:true,cancelable:true};
        child.dispatchEvent(new KeyboardEvent("keydown",options));
        child.dispatchEvent(new KeyboardEvent("keyup",options));
      }finally{child.curConn=original;}
      return sent;
    });
    assert.equal(shortcuts.length,2);
    assert.equal(shortcuts[0][0],"c");
    assert.equal(shortcuts[0][1],true);
    assert.equal(shortcuts[0][4],true);
    assert.equal(shortcuts[1][1],false);

    const negotiated=await popup.evaluate(()=>{
      const connection=document.querySelector("#v2-native-client")?.contentWindow?.curConn;
      return connection?.getOptionMessage?.()||null;
    });
    assert.ok(negotiated,"RustDesk connection options must be available");
    assert.equal(negotiated.enable_file_transfer,2,
      "remote file clipboard must be enabled during login");
    assert.equal(negotiated.disable_clipboard,1,
      "remote text clipboard must remain enabled during login");

    const editorFocused=await popup.evaluate(()=>{
      const child=document.querySelector("#v2-native-client")?.contentWindow;
      const original=child.curConn;
      const host=child.document.createElement("flt-text-editing-host");
      host.id="rd-keyboard-integration";
      host.style.cssText="position:fixed;left:0;top:0;z-index:9999";
      const input=child.document.createElement("input");
      input.id="rd-keyboard-integration-input";
      host.append(input);
      child.document.body.append(host);
      child.__rdKeyboardOriginal=original;
      child.__rdCapturedKeys=[];
      child.__rdCapturedText=[];
      child.curConn={
        _sessionMode:"desktop",_peerInfo:{platform:"Windows"},
        inputKey(...args){child.__rdCapturedKeys.push(args);},
        inputString(value){child.__rdCapturedText.push(value);}
      };
      input.focus();
      return child.document.activeElement===input;
    });
    assert.ok(editorFocused,"a Flutter-style hidden input must receive keyboard focus");
    await popup.keyboard.type("abc");
    await popup.keyboard.press("ArrowLeft");
    await popup.keyboard.press("Backspace");
    await popup.keyboard.press("Tab");
    await popup.keyboard.press("Control+c");
    await popup.keyboard.press("Control+Shift+z");
    await popup.evaluate(()=>{
      const child=document.querySelector("#v2-native-client")?.contentWindow;
      const input=child.document.querySelector("#rd-keyboard-integration-input");
      input.dispatchEvent(new CompositionEvent("compositionstart",{bubbles:true}));
      input.dispatchEvent(new CompositionEvent("compositionend",{bubbles:true,data:"中文"}));
      input.dispatchEvent(new InputEvent("beforeinput",{bubbles:true,cancelable:true,
        inputType:"insertFromComposition",data:"中文"}));
    });
    const physical=await popup.evaluate(()=>{
      const child=document.querySelector("#v2-native-client")?.contentWindow;
      const calls=child.__rdCapturedKeys||[];
      child.__rdPhysicalText=child.__rdCapturedText||[];
      child.curConn=child.__rdKeyboardOriginal;
      child.document.querySelector("#rd-keyboard-integration")?.remove();
      delete child.__rdKeyboardOriginal;
      delete child.__rdCapturedKeys;
      return {keys:calls,text:child.__rdPhysicalText||[]};
    });
    const shortcutKeys=physical.keys.filter(item=>["c","z"].includes(item[0])&&item[4]===true);
    assert.equal(shortcutKeys.length,4,
      "browser keyboard shortcuts must reach the remote connection");
    assert.deepEqual(shortcutKeys.map(item=>[item[0],item[1]]),
      [["c",true],["c",false],["z",true],["z",false]]);
    assert.ok(shortcutKeys.every(item=>item[4]===true),"Ctrl modifier must be preserved");
    const ordinaryKeys=physical.keys.filter(item=>
      ["a","b","c","LeftArrow","Backspace","Tab"].includes(item[0])&&item[4]!==true);
    assert.deepEqual(ordinaryKeys.map(item=>[item[0],item[1]]),[
      ["a",true],["a",false],["b",true],["b",false],
      ["c",true],["c",false],["LeftArrow",true],["LeftArrow",false],
      ["Backspace",true],["Backspace",false],["Tab",true],["Tab",false]
    ]);
    assert.deepEqual(physical.text,["中文"]);

    await popup.evaluate(()=>{
      const button=document.createElement("button");
      button.id="test-rustdesk-native-fullscreen";
      button.type="button";
      button.textContent="测试 RustDesk 原生全屏";
      button.style.cssText="position:fixed;right:12px;bottom:12px;z-index:10000";
      button.addEventListener("click",()=>{
        const child=document.querySelector("#v2-native-client")?.contentWindow;
        child?.setByName?.("fullscreen","Y");
      });
      document.body.append(button);
    });
    await popup.locator("#test-rustdesk-native-fullscreen").click();
    await popup.waitForFunction(()=>document.fullscreenElement===document.querySelector(".stage")&&
      document.querySelector(".stage")?.classList.contains("webclient-native-fullscreen"));
    const nativeFullscreen=await popup.evaluate(()=>{
      const stage=document.querySelector(".stage");
      const frame=stage.querySelector("#v2-native-client");
      const toolbar=stage.querySelector(".workspace-switcher");
      return {toolbar:getComputedStyle(toolbar).display,
        frameHeight:frame.getBoundingClientRect().height,
        screenHeight:innerHeight};
    });
    assert.equal(nativeFullscreen.toolbar,"none");
    assert.ok(nativeFullscreen.frameHeight>=nativeFullscreen.screenHeight-2);
    await popup.keyboard.press("Escape");
    await popup.waitForFunction(()=>document.fullscreenElement===null);
    await popup.locator("#test-rustdesk-native-fullscreen").evaluate(element=>element.remove());
  }finally{await context.close();}
});

test("pagination shows numbered pages and defaults to 100 entries",async()=>{
  const {context,page}=await pageForViewport(1440,900,true);
  try{
    const requests=[];
    await page.route("**/api/admin/user/list?**",async route=>{
      const url=new URL(route.request().url());
      const index=Number(url.searchParams.get("page")||1);
      const size=Number(url.searchParams.get("page_size")||100);
      requests.push({index,size});
      await route.fulfill({status:200,contentType:"application/json",
        body:JSON.stringify({code:0,data:{total:235,list:Array.from({length:Math.min(size,Math.max(0,235-(index-1)*size))},(_,i)=>({
          id:(index-1)*size+i+1,username:"test-user-"+((index-1)*size+i+1),status:1,group_id:1
        }))}})});
    });
    await page.locator('nav.side-scroll button[data-view="users"]').click();
    await page.getByRole("heading",{name:"用户账户"}).first().waitFor();
    await page.locator('.pager-size').first().waitFor();
    assert.equal(await page.locator(".pager-size").first().inputValue(),"100");
    assert.ok(requests.some(x=>x.index===1&&x.size===100));
    await page.locator('[data-action="page-index"][data-page="3"]').first().click();
    assert.ok(requests.some(x=>x.index===3&&x.size===100));
    const resized=page.waitForResponse(res=>{
      const target=new URL(res.url());
      return target.pathname.endsWith("/api/admin/user/list") &&
        target.searchParams.get("page")==="1" && target.searchParams.get("page_size")==="50";
    });
    await page.locator(".pager-size").first().selectOption("50");
    await resized;
    await page.waitForFunction(()=>document.querySelector(".pager")?.textContent.includes("第 1 / 5 页"));
    assert.ok(requests.some(x=>x.index===1&&x.size===50));
    assert.equal(await page.locator(".pager-size").first().inputValue(),"50");
    await captureManagementScreenshot(page,"desktop-pagination.png");
    const width=await page.evaluate(()=>({screen:innerWidth,document:document.documentElement.scrollWidth}));
    assert.ok(width.document<=width.screen+2,"pagination overflows desktop");
  }finally{await context.close();}
});

test("user security controls stay in the editor and backdrop closes drawers",async()=>{
  const {context,page}=await pageForViewport(1440,900,true);
  try{
    await page.locator('nav.side-scroll button[data-view="users"]').click();
    await page.getByRole("heading",{name:"用户账户"}).first().waitFor();
    assert.equal(await page.locator('[data-action="reset-password"]').count(),0);
    await page.locator('[data-action="edit"]').first().click();
    await page.locator(".drawer").waitFor({state:"visible"});
    assert.equal(await page.locator('[data-action="reset-password"]').count(),1);
    assert.equal(await page.locator('[data-action="reset-user-mfa"]').count(),1);
    await captureManagementScreenshot(page,"desktop-user-editor.png");
    await page.locator("#modal-overlay").click({position:{x:35,y:160}});
    await page.locator("#modal-overlay").waitFor({state:"detached"});
  }finally{await context.close();}
});

test("server selections automatically query live values and group related commands",async()=>{
  const {context,page}=await pageForViewport(1440,900,true);
  try{
    await page.locator('nav.side-scroll button[data-view="server"]').click();
    await page.getByRole("heading",{name:"服务器管理"}).first().waitFor();
    const sent=page.waitForRequest(req=>req.url().endsWith("/api/admin/rustdesk/execute")&&req.method()==="POST");
    await page.locator('[data-action="server-tab"][data-tab="id"]').first().click();
    const payload=(await sent).postDataJSON();
    assert.equal(payload.cmd,"relay-servers");
    assert.equal(payload.option,"");
    assert.equal(await page.locator('.server-command-item').filter({hasText:"启用客户端登录要求"}).count(),0);
    await page.locator('[data-action="server-select"][data-id="id-must-login-read"]').click();
    await page.locator("#server-policy-value").waitFor({state:"visible"});
    assert.equal(await page.locator('[data-action="server-policy-save"]').count(),1);
    await captureManagementScreenshot(page,"desktop-server-login-policy.png");
  }finally{await context.close();}
});

test("active connection rows display both device owners and the connecting account",async()=>{
  const {context,page}=await pageForViewport(1440,900,true);
  try{
    await page.locator('nav.side-scroll button[data-view="activeSessions"]').click();
    await page.getByRole("heading",{name:"活动远程连接"}).first().waitFor();
    await page.waitForFunction(()=>document.querySelector(".content")?.textContent?.includes("support-owner"));
    const content=await page.locator(".content").innerText();
    assert.match(content,/support-owner/);
    assert.match(content,/technician/);
    assert.match(content,/Remote support PC/);
    await page.locator('[data-action="table-details"]').first().click();
    assert.match(await page.locator(".content").innerText(),/operator/);
    await captureManagementScreenshot(page,"desktop-active-connection.png");
  }finally{await context.close();}
});

test("full GeoIP names remain readable and connection directions use a compact accessible icon",async()=>{
  const cases=[[1440,900,"desktop"],[375,812,"phone"]];
  for(const [width,height,label] of cases){
    const {context,page}=await pageForViewport(width,height,true);
    try{
      if(width<=800)await page.locator('button[data-action="mobile-open"]').click();
      await page.locator('nav.side-scroll button[data-view="activeSessions"]').click();
      await page.waitForFunction(()=>document.querySelector('.ip-location')?.textContent.includes("陕西"));
      if(width>900&&await page.locator('.data-table td[data-column="ip"]').count()===0){
        await page.locator('[data-action="table-columns"]').click();
      }
      if(width>900){
        await page.locator('.data-table tbody td[data-column="ip"]').first().scrollIntoViewIfNeeded();
      }
      const checks=await page.evaluate(()=>{
        const region=document.querySelector('.data-table td[data-column="ip"]');
        const field=region?.querySelector(':scope > span');
        const location=region?.querySelector('.ip-location');
        const card=document.querySelector('.mobile-list .ip-location');
        const loc=location||card;
        const css=field?getComputedStyle(field):null;
        return {width:document.documentElement.scrollWidth,screen:innerWidth,
          location:loc?.textContent,clamp:css?.webkitLineClamp,
          height:field?.getBoundingClientRect().height,scrollHeight:field?.scrollHeight};
      });
      assert.ok(checks.width<=checks.screen+2,"IP table overflows "+label+": "+JSON.stringify(checks));
      assert.match(checks.location||"",/中国 · 陕西 · 西安 · 雁塔区/);
      if(width>900){
        assert.equal(checks.clamp,"none","IP location must not use two-line clamping");
        assert.ok(checks.scrollHeight<=checks.height+3,"IP location is clipped: "+JSON.stringify(checks));
      }
      await captureManagementScreenshot(page,"corrected-active-ip-"+label+".png");
      if(width<=800)await page.locator('button[data-action="mobile-open"]').click();
      await page.locator('nav.side-scroll button[data-view="myconnections"]').click();
      const direction=page.locator('[data-column="direction"] .connection-direction').first();
      if(width>900){
        await direction.waitFor();
        assert.equal(await direction.getAttribute("aria-label"),"我发起的连接");
        assert.equal((await direction.innerText()).trim(),"");
        await captureManagementScreenshot(page,"corrected-direction-icon.png");
      }else{
        await page.locator('.mobile-item .connection-direction').first().waitFor();
        await captureManagementScreenshot(page,"corrected-direction-mobile.png");
      }
    }finally{await context.close();}
  }
});

test("user detail shows only relevant actions and an outside click dismisses the drawer",async()=>{
  const {context,page}=await pageForViewport(1440,900,true);
  try{
    await page.locator('nav.side-scroll button[data-view="users"]').click();
    await page.locator('[data-action="entity-detail"][data-entity-type="user"]').first().click();
    const dialog=page.locator('.drawer');
    await dialog.locator('[data-action="entity-admin-edit"]').waitFor();
    assert.equal(await dialog.locator('[data-action="reset-password"]').count(),0);
    assert.equal(await dialog.locator('[data-action="reset-user-mfa"]').count(),0);
    assert.equal(await dialog.locator('[data-action="entity-open-list"]').count(),0);
    assert.equal(await dialog.locator('[data-action="entity-admin-edit"]').count(),1);
    await captureManagementScreenshot(page,"corrected-user-detail.png");
    await page.locator('#modal-overlay').click({position:{x:24,y:130}});
    await page.locator('#modal-overlay').waitFor({state:"detached"});
    await page.locator('[data-action="edit"]').first().click();
    await page.locator('.drawer [data-action="reset-password"]').waitFor();
    await captureManagementScreenshot(page,"corrected-user-editor.png");
    await page.locator('#modal-overlay').click({position:{x:24,y:130}});
    await page.locator('#modal-overlay').waitFor({state:"detached"});
  }finally{await context.close();}
});


test("desktop connection list stacks device names above IDs without clipping",async()=>{
  const {context,page}=await pageForViewport(1440,900,true);
  try{
    await page.locator('nav.side-scroll button[data-view="myconnections"]').click();
    await page.locator('.data-table td.cell-device-stack .entity-link-text').first().waitFor();
    const check=await page.evaluate(()=>{
      const cells=[...document.querySelectorAll('.data-table td.cell-device-stack')];
      return cells.map(cell=>{
        const name=cell.querySelector('.entity-link-name'),id=cell.querySelector('.entity-link-id');
        const nameBox=name?.getBoundingClientRect(),idBox=id?.getBoundingClientRect();
        return {name:name?.textContent,id:id?.textContent,
          stacked:!!(nameBox&&idBox&&idBox.top-nameBox.top>=8&&
            idBox.top>=nameBox.bottom-1),
          clipped:cell.scrollWidth>cell.clientWidth+2};
      });
    });
    assert.ok(check.length>=2&&check.every(item=>item.stacked),"device name and ID must appear on separate visible lines");
    assert.ok(check.every(item=>!item.clipped),"device ID column must not overflow");
    const bounds=await page.evaluate(()=>({width:document.documentElement.scrollWidth,screen:innerWidth}));
    assert.ok(bounds.width<=bounds.screen+2,"desktop content must fit the viewport");
    await captureManagementScreenshot(page,"desktop-connections-stacked.png");
  }finally{await context.close();}
});

test("user details show related groups and devices with navigable entries",async()=>{
  const {context,page}=await pageForViewport(1440,900,true);
  try{
    await page.locator('nav.side-scroll button[data-view="users"]').click();
    await page.locator('[data-action="entity-detail"][data-entity-type="user"]').first().click();
    await page.locator(".entity-related-section").first().waitFor();
    assert.match(await page.locator(".drawer").innerText(),/所属用户组/);
    assert.match(await page.locator(".drawer").innerText(),/名下设备/);
    await captureManagementScreenshot(page,"desktop-user-related-devices.png");
    await page.locator('.drawer [data-action="entity-detail"][data-entity-type="group"][data-entity-id="2"]').click();
    await page.locator(".drawer").getByText("分组成员").waitFor();
    await assertTwoLineUserIdentities(page.locator(".drawer .entity-related-item > .user-identity"));
    await captureManagementScreenshot(page,"desktop-user-group-detail.png");
    await page.locator('.drawer [data-action="entity-back"]').click();
    await page.locator(".drawer").getByText("名下设备").waitFor();
  }finally{await context.close();}
});

test("object picker stays on one line and nested server tabs stay usable on desktop",async()=>{
  const {context,page}=await pageForViewport(1440,900,true);
  try{
    await page.locator('nav.side-scroll button[data-view="controlAssignments"]').click();
    await page.locator('[data-action="create"]').first().click();
    const picker=page.locator('.drawer .picker-trigger-label').first();
    await picker.waitFor();
    const measurements=await picker.evaluate(node=>({
      height:node.getBoundingClientRect().height,
      lineHeight:parseFloat(getComputedStyle(node).lineHeight)||20,
      whiteSpace:getComputedStyle(node).whiteSpace
    }));
    assert.equal(measurements.whiteSpace,"nowrap");
    assert.ok(measurements.height<=measurements.lineHeight+3,"picker text unexpectedly wrapped");
    await captureManagementScreenshot(page,"desktop-control-role-picker.png");
    await page.locator('#modal-overlay').click({position:{x:22,y:130}});
    await page.locator('nav.side-scroll button[data-view="server"]').click();
    await page.locator('[data-action="server-tab"][data-tab="id"]').first().click();
    await page.locator('.server-categories .server-category').first().waitFor();
    await page.locator('[data-action="server-category"][data-category="访问与网络记录"]').click();
    assert.equal(await page.locator('[data-action="server-category"][data-category="访问与网络记录"]').getAttribute("aria-selected"),"true");
    await captureManagementScreenshot(page,"desktop-server-secondary-tabs.png");
  }finally{await context.close();}
});

test("desktop table columns can be dragged, fitted to content and saved",async()=>{
  const {context,page}=await pageForViewport(1440,900,true);
  try{
    await page.locator('nav.side-scroll button[data-view="devices"]').click();
    const handle=page.locator('.data-table th[data-column="id"] .column-resize-handle');
    await handle.waitFor();
    const first=page.locator('.data-table col[data-column="id"]');
    const initial=await first.evaluate(col=>parseFloat(col.style.width));
    const rect=await handle.boundingBox();
    assert.ok(rect);
    await page.mouse.move(rect.x+rect.width/2,rect.y+rect.height/2);
    await page.mouse.down();
    await page.mouse.move(rect.x+rect.width/2+84,rect.y+rect.height/2,{steps:8});
    await page.mouse.up();
    const resized=await first.evaluate(col=>parseFloat(col.style.width));
    assert.ok(resized>=initial+70,"manual adjustment must increase the column width");
    const saved=await page.evaluate(()=>JSON.parse(localStorage.getItem("rustdesk.console.table-widths")));
    assert.equal(saved.devices.id,resized);
    await handle.dblclick();
    const fitted=await first.evaluate(col=>parseFloat(col.style.width));
    assert.ok(fitted>=84&&fitted<=720,"double-click must fit the selected column");
    await page.locator('[data-action="table-autofit"]').click();
    const next=await first.evaluate(col=>parseFloat(col.style.width));
    assert.ok(next>=84&&next<=720);
  }finally{await context.close();}
});

test("login sessions distinguish registered devices from unregistered browser clients",async()=>{
  const {context,page}=await pageForViewport(1440,900,true);
  try{
    await page.route(/\/api\/admin\/user_token\/list(?:\?|$)/,route=>route.fulfill({
      status:200,contentType:"application/json",
      body:JSON.stringify({code:0,data:{list:[
        {id:61,user_id:3,username:"owner",device_id:"office",client:"rustdesk",
          device_uuid:"registered-device",login_ip:"192.0.2.1",active:true},
        {id:62,user_id:3,username:"owner",device_id:"webadmin",client:"webadmin",
          device_uuid:"",login_ip:"192.0.2.1",active:true}
      ],total:2}})
    }));
    await page.locator('nav.side-scroll button[data-view="sessions"]').click();
    const cells=page.locator('.data-table td[data-column="device_id"]');
    await cells.first().waitFor();
    assert.equal(await cells.count(),2);
    assert.equal(await cells.nth(0).locator(".device-status-dot").count(),1);
    assert.equal(await cells.nth(0).locator('[data-action="entity-detail"]').count(),1);
    assert.equal(await cells.nth(0).locator(".entity-link-id").textContent(),"office");
    assert.equal(await cells.nth(1).locator(".device-status-dot").count(),0);
    assert.equal(await cells.nth(1).locator('[data-action="entity-detail"]').count(),0);
    assert.equal(await cells.nth(1).locator(".device-reference-id").textContent(),"webadmin");
  }finally{await context.close();}
});

test("recent devices show names and IDs on separate lines with room for their dates",async()=>{
  const {context,page}=await pageForViewport(1440,900,true);
  try{
    await page.waitForFunction(()=>document.querySelector(".recent-device-row .entity-link-id"));
    const rows=await page.locator(".recent-device-row").evaluateAll(elements=>elements.map(row=>{
      const name=row.querySelector(".entity-link-name");
      const id=row.querySelector(".entity-link-id");
      const date=row.querySelector(".recent-device-time");
      const nameRect=name.getBoundingClientRect(),idRect=id.getBoundingClientRect();
      const dateRect=date.getBoundingClientRect();
      return {name:name.textContent,id:id.textContent,stacked:idRect.top>=nameRect.bottom-1,
        clipped:row.scrollWidth>row.clientWidth+2,
        dateInside:dateRect.right<=row.getBoundingClientRect().right+2};
    }));
    assert.ok(rows.length>=2);
    assert.ok(rows.every(row=>row.stacked&&!row.clipped&&row.dateInside),
      "Recent device names, IDs and dates must remain readable: "+JSON.stringify(rows));
  }finally{await context.close();}
});

test("WebClient remote controls remain accessible and desktop precedes settings on narrow screens",async()=>{
  for(const [width,height] of [[320,700],[375,812],[640,800],[1100,820]]){
    const {context,page}=await pageForViewport(width,height,true);
    try{
      await page.goto(baseUrl+"/webclient2/",{waitUntil:"networkidle"});
      const result=await page.evaluate(()=>{
        const header=document.querySelector(".top");
        const stage=document.querySelector(".stage");
        const aside=document.querySelector(".aside");
        const controls=[...document.querySelectorAll(".top-remote-actions button")];
        const brand=document.querySelector(".brand");
        return {
          viewport:innerWidth,scrollWidth:document.documentElement.scrollWidth,
          brandVisible:getComputedStyle(brand).display!=="none",
          stageY:stage.getBoundingClientRect().top,asideY:aside.getBoundingClientRect().top,
          buttons:controls.map(button=>({id:button.id,visible:button.getBoundingClientRect().width>35,
            top:button.getBoundingClientRect().top,right:button.getBoundingClientRect().right,
            text:button.innerText})),
          headerHeight:header.getBoundingClientRect().height
        };
      });
      assert.equal(result.buttons.length,3);
      assert.ok(result.buttons.every(x=>x.visible && x.top>=0 && x.right<=width+2),
        "Remote controls must be visible: "+JSON.stringify(result));
      assert.ok(result.scrollWidth<=width+2,"WebClient viewport overflow: "+JSON.stringify(result));
      if(width<=760){
        assert.equal(result.brandVisible,false);
        assert.ok(result.stageY<result.asideY,"Remote desktop must precede settings on mobile");
      }
      await captureManagementScreenshot(page,"webclient-top-controls-"+width+".png");
    }finally{await context.close();}
  }
});


test("GitHub SSO display name can be saved without changing the authentication identifier",async()=>{
  const {context,page}=await pageForViewport(1440,900,true);
  let saved=null;
  const provider={
    id:27,op:"github",display_name:"GitHub",oauth_type:"github",
    client_id:"oauth-client",client_secret:"",issuer:"",scopes:"",
    auto_register:false,pkce_enable:false,auto_group_ids:"",pkce_method:"S256"
  };
  try{
    await page.route("**/api/admin/oauth/list*",route=>route.fulfill({
      status:200,contentType:"application/json",
      body:JSON.stringify({code:0,data:{list:[provider],total:1}})
    }));
    await page.route("**/api/admin/oauth/update",async route=>{
      saved=route.request().postDataJSON();
      provider.display_name=saved.display_name;
      await route.fulfill({status:200,contentType:"application/json",
        body:JSON.stringify({code:0,data:{}})});
    });
    await page.locator('nav.side-scroll button[data-view="oauth"]').click();
    await page.locator('.data-table td[data-column="display_name"]').first().waitFor();
    await page.locator('.data-table [data-action="edit"]').first().click();
    const editor=page.locator('#edit-form');
    const label=editor.locator('input[name="display_name"]');
    await label.fill("企业 GitHub 登录");
    assert.equal(await editor.locator('input[name="op"]').inputValue(),"github");
    assert.equal(await editor.locator('input[name="op"]').getAttribute("readonly"),"");
    await page.locator('button[form="edit-form"]').click();
    await page.waitForFunction(()=>document.querySelector('.data-table td[data-column="display_name"]')?.textContent==="企业 GitHub 登录");
    assert.equal(saved.display_name,"企业 GitHub 登录");
    assert.equal(saved.op,"github");
    assert.equal(saved.oauth_type,"github");
  }finally{await context.close();}
});

test("browser retains login through new tabs and a temporary API outage",async()=>{
  const context=await browser.newContext({viewport:{width:1280,height:800}});
  const initial=await context.newPage();
  try{
    await initial.addInitScript(()=>sessionStorage.setItem("rustdesk.console.token","admin-token"));
    await initial.goto(baseUrl+"/_admin/",{waitUntil:"networkidle"});
    await initial.waitForFunction(()=>document.querySelector("h1")?.textContent==="控制台概览");
    assert.equal(await initial.evaluate(()=>localStorage.getItem("rustdesk.console.token")),"admin-token");
    const another=await context.newPage();
    await another.goto(baseUrl+"/_admin/",{waitUntil:"networkidle"});
    await another.waitForFunction(()=>document.querySelector("h1")?.textContent==="控制台概览");
    assert.equal(await another.evaluate(()=>sessionStorage.getItem("rustdesk.console.token")),"admin-token");

    const duringRestart=await context.newPage();
    await duringRestart.route("**/api/admin/user/current",route=>route.abort("failed"));
    await duringRestart.goto(baseUrl+"/_admin/",{waitUntil:"networkidle"});
    await duringRestart.locator('button[data-action="retry-session"]').waitFor();
    assert.equal(await duringRestart.evaluate(()=>localStorage.getItem("rustdesk.console.token")),"admin-token");
    await duringRestart.unroute("**/api/admin/user/current");
    await duringRestart.locator('button[data-action="retry-session"]').click();
    await duringRestart.waitForFunction(()=>document.querySelector("h1")?.textContent==="控制台概览");
  }finally{await context.close();}
});


test("wide desktop: device aliases share an ID column and timestamps remain compact",async()=>{
  const {context,page}=await pageForViewport(1988,1000,true);
  try{
    await page.route("**/api/admin/peer/list**",route=>route.fulfill({
      status:200,contentType:"application/json",body:JSON.stringify({code:0,data:{list:[
        {row_id:44,id:"1184774058",alias:"pc408",hostname:"desktop-i4ferju",user_id:5,
          last_online_time:1794624000,os:"Windows",last_online_ip:"192.0.2.1"}
      ],total:1}})
    }));
    await page.route("**/api/admin/user/list**",route=>route.fulfill({
      status:200,contentType:"application/json",body:JSON.stringify({code:0,data:{list:[
        {id:5,username:"408_server",nickname:"408服务器",status:1},
        {id:11,username:"alice",nickname:"Alice",status:1},
        {id:12,username:"disabled",nickname:"Disabled",status:0}
      ],total:3}})
    }));
    await page.locator('nav.side-scroll button[data-view="devices"]').click();
    await page.locator('.data-table td[data-column="id"] .entity-link-name').first().waitFor();
    const display=await page.evaluate(()=>{
      const table=document.querySelector(".data-table");
      const device=table.querySelector('td[data-column="id"]');
      const identity=device.querySelector(".entity-link-name");
      const identifier=device.querySelector(".entity-link-id");
      const time=table.querySelector('td[data-column="last_online_time"] .date-time-stack');
      const cols=[...table.querySelectorAll("colgroup col")];
      const width=key=>parseFloat(cols.find(c=>c.dataset.column===key)?.style.width||0);
      return {
        name:identity?.textContent,id:identifier?.textContent,
        lineGap:identifier?.getBoundingClientRect().top-identity?.getBoundingClientRect().bottom,
        timeLines:time?.children.length,
        day:time?.children[0]?.textContent,clock:time?.children[1]?.textContent,
        dateVertical:time?.children[1]?.getBoundingClientRect().top-time?.children[0]?.getBoundingClientRect().top,
        deviceWidth:width("id"),timeWidth:width("last_online_time"),
        aliasCol:!!table.querySelector('[data-column="alias"]'),
        hostnameCol:!!table.querySelector('[data-column="hostname"]')
      };
    });
    assert.equal(display.name,"pc408（desktop-i4ferju）");
    assert.equal(display.id,"1184774058");
    assert.ok(display.lineGap>=-1,"device name and ID overlap");
    assert.equal(display.timeLines,2);
    assert.ok(display.day?.includes("/"));
    assert.match(display.clock,/\d{1,2}:\d{2}/);
    assert.ok(display.dateVertical>10,"time should appear beneath date");
    assert.ok(display.timeWidth>=130&&display.timeWidth<=166);
    assert.ok(display.deviceWidth>display.timeWidth);
    assert.equal(display.aliasCol,false);
    assert.equal(display.hostnameCol,false);
    await captureManagementScreenshot(page,"wide-desktop-device-identity.png");

    await page.locator('button[data-action="transfer-device"]').first().click();
    assert.equal(await page.locator("#transfer-user-id").inputValue(),"");
    assert.match(await page.locator("#modal-overlay").innerText(),/当前所有者/);
    await page.locator('.drawer [data-action="picker-open"]').first().click();
    await page.locator('.picker-dialog .picker-result').first().waitFor();
    assert.match(await page.locator(".picker-dialog").innerText(),/Alice/);
    assert.doesNotMatch(await page.locator(".picker-dialog").innerText(),/408服务器|Disabled/);
    await captureManagementScreenshot(page,"wide-desktop-transfer-owner.png");
  }finally{await context.close();}
});


test("desktop data tables fill the available panel width with compact date columns",async()=>{
  const sample=[
    {row_id:101,id:"1858642980",hostname:"OnePlus-PJD110",os:"android / Android 16 PJD110",
      last_online_time:1794625818,last_online_ip:"113.201.75.48"},
    {row_id:102,id:"107173312",hostname:"lowdpi",os:"windows / Windows 10 Education",
      last_online_time:1794625818,last_online_ip:"124.115.69.229"},
    {row_id:103,id:"502268168",hostname:"excalibur",os:"windows / Windows 10 Enterprise LTSC",
      last_online_time:1792748836,last_online_ip:"171.120.23.218"},
    {row_id:104,id:"29999704",hostname:"revo",os:"windows / Windows 11 Enterprise",
      last_online_time:1794625804,last_online_ip:"221.11.67.245"}
  ];
  for(const {width,pageName} of [
    {width:1848,pageName:"mydevices"},
    {width:2560,pageName:"mydevices"},
    {width:1440,pageName:"mydevices"},
    {width:1024,pageName:"mydevices"},
    {width:1848,pageName:"shared"},
    {width:1848,pageName:"devices"},
    {width:1848,pageName:"users"}
  ]){
    const {context,page}=await pageForViewport(width,900,true);
    try{
      const reply=list=>({status:200,contentType:"application/json",
        body:JSON.stringify({code:0,data:{list,total:list.length}})});
      await page.route("**/api/admin/my/peer/list**",route=>route.fulfill(reply(sample)));
      await page.route("**/api/admin/peer/list**",route=>route.fulfill(reply(sample)));
      await page.route("**/api/admin/shared_devices/list**",route=>route.fulfill(reply(
        sample.slice(0,3).map(peer=>({...peer,user_id:11,owner_username:"alice",
          sources:[{type:"group",id:2,name:"实验室"}]})))));
      await page.locator('nav.side-scroll button[data-view="'+pageName+'"]').click();
      await page.locator('.data-table tbody tr:not(.table-detail-row)').first().waitFor();
      const geometry=await page.evaluate(()=>{
        const table=document.querySelector(".data-table"),region=table.closest(".table-scroll");
        const rect=table.getBoundingClientRect(),regionRect=region.getBoundingClientRect();
        const columns=[...table.querySelectorAll("colgroup col")];
        const width=key=>columns.find(item=>item.dataset.column===key)?.getBoundingClientRect().width??null;
        return {tableWidth:rect.width,regionWidth:regionRect.width,
          tableRight:rect.right,regionRight:regionRect.right,
          documentWidth:document.documentElement.scrollWidth,viewport:innerWidth,
          dateWidth:width("last_online_time"),systemWidth:width("os"),
          timeLines:table.querySelector('td[data-column="last_online_time"] .date-time-stack')?.children.length??0};
      });
      assert.ok(Math.abs(geometry.tableWidth-geometry.regionWidth)<=2,
        pageName+" at "+width+"px: table does not occupy its container: "+JSON.stringify(geometry));
      assert.ok(Math.abs(geometry.tableRight-geometry.regionRight)<=2,
        pageName+" at "+width+"px: table edge differs from container: "+JSON.stringify(geometry));
      assert.ok(geometry.documentWidth<=geometry.viewport+2,
        pageName+" at "+width+"px: document is wider than the viewport");
      if(geometry.dateWidth!==null){
        assert.ok(geometry.dateWidth>=130&&geometry.dateWidth<=168,
          pageName+" at "+width+"px: date column is too wide");
        assert.equal(geometry.timeLines,2,"date and time must remain on separate lines");
      }
      if((pageName==="mydevices"||pageName==="devices")&&width===1024)
        assert.ok(geometry.systemWidth!==null,"device system details must remain visible at 1024px");
      if(geometry.systemWidth!==null)assert.ok(geometry.systemWidth>=190,
        "operating system names require a readable column");
      await captureManagementScreenshot(page,"table-fullwidth-"+pageName+"-"+width+".png");
    }finally{await context.close();}
  }
});

test("mobile SSO callback finishes login when the original browser storage is unavailable",async()=>{
  const context=await browser.newContext({
    viewport:{width:390,height:844},deviceScaleFactor:2,
    isMobile:true,hasTouch:true,locale:"zh-CN"
  });
  try{
    const loginTab=await context.newPage();
    await loginTab.goto(baseUrl+"/_admin/",{waitUntil:"networkidle"});
    assert.equal(await loginTab.evaluate(()=>sessionStorage.getItem("rustdesk.console.oidc")),null);
    assert.equal(await loginTab.evaluate(()=>localStorage.getItem("rustdesk.console.token")),null);
    const page=await context.newPage();
    const requests=[];
    page.on("request",req=>{
      if(req.url().includes("/api/admin/oidc/auth-query"))requests.push(req.url());
    });
    await page.goto(baseUrl+"/_admin/#/oidc/complete?code=MobileCallbackState12345");
    await page.locator("main.content").waitFor();
    await page.waitForFunction(()=>localStorage.getItem("rustdesk.console.token")==="mobile-sso-token");
    assert.equal(await page.locator(".login-shell").count(),0);
    assert.equal(new URL(page.url()).hash,"#/overview");
    assert.equal(requests.length,1);
    assert.ok(requests[0].includes("MobileCallbackState12345"));
    const current=await page.evaluate(()=>({
      session:sessionStorage.getItem("rustdesk.console.token"),
      local:localStorage.getItem("rustdesk.console.token"),
      pending:sessionStorage.getItem("rustdesk.console.oidc")
    }));
    assert.deepEqual(current,{session:"mobile-sso-token",local:"mobile-sso-token",pending:null});
    await captureManagementScreenshot(page,"mobile-sso-login-success.png");
    await loginTab.bringToFront();
    await loginTab.locator("main.content").waitFor({timeout:15000});
    assert.equal(await loginTab.evaluate(()=>sessionStorage.getItem("rustdesk.console.token")),"mobile-sso-token");
    assert.equal(await loginTab.locator(".login-shell").count(),0);
    await captureManagementScreenshot(loginTab,"mobile-sso-original-tab-restored.png");
    await page.reload({waitUntil:"networkidle"});
    await page.locator("main.content").waitFor();
    assert.equal(requests.length,1,"reloading the dashboard must not redeem the OAuth code twice");
    assert.equal(await page.locator(".login-shell").count(),0);
  }finally{await context.close();}
});

test("mobile OAuth callback preserves the WebClient2 destination across tabs",async()=>{
  const context=await browser.newContext({
    viewport:{width:390,height:844},deviceScaleFactor:2,
    isMobile:true,hasTouch:true,locale:"zh-CN"
  });
  try{
    const page=await context.newPage();
    await page.goto(baseUrl+"/_admin/#/oidc/complete?code=MobileReturnState12345&return=webclient2");
    await page.waitForURL(url=>url.pathname==="/webclient2/");
    assert.equal(await page.evaluate(()=>sessionStorage.getItem("rustdesk.console.token")),"mobile-sso-token");
    assert.equal(await page.evaluate(()=>sessionStorage.getItem("rustdesk.console.return")),null);
    await captureManagementScreenshot(page,"mobile-sso-webclient-return.png");
  }finally{await context.close();}
});

test("expired mobile SSO authorization displays a clear error without redirecting again",async()=>{
  const context=await browser.newContext({
    viewport:{width:390,height:844},deviceScaleFactor:2,
    isMobile:true,hasTouch:true,locale:"zh-CN"
  });
  try{
    const page=await context.newPage();
    const requests=[];
    page.on("request",req=>{
      if(req.url().includes("/api/admin/oidc/auth-query"))requests.push(req.url());
    });
    await page.goto(baseUrl+"/_admin/#/oidc/complete?code=MobileExpiredState1234");
    await page.getByRole("alert").waitFor();
    assert.match(await page.getByRole("alert").innerText(),/单点登录未能完成：授权状态已过期/);
    assert.equal(requests.length,1);
    assert.equal(new URL(page.url()).hash,"#/overview");
    assert.equal(await page.evaluate(()=>sessionStorage.getItem("rustdesk.console.oidc")),null);
    await captureManagementScreenshot(page,"mobile-sso-login-error.png");
  }finally{await context.close();}
});


test("wide desktop: device actions stay on one row and auto-fit never creates horizontal overflow",async()=>{
  const sample=[{
    row_id:71,id:"long-device-71",alias:"Production workstation with long readable alias",
    hostname:"long-hostname-71",os:"Windows 11 Enterprise 24H2 (26100) Extended build",
    last_online_time:1794625818,last_online_ip:"203.0.113.99",note:"Notes with a long sentence that should fit or wrap",
    owner_username:"alice",sources:[{type:"group",name:"Production engineering devices"}]
  },{
    row_id:72,id:"device-72",alias:"Office",hostname:"pc-72",
    os:"Windows 10 Enterprise LTSC",last_online_time:1794625804,
    last_online_ip:"203.0.113.101",owner_username:"bob",
    sources:[{type:"group",name:"Office"}]
  }];
  for(const {width,pageName} of [
    {width:1848,pageName:"mydevices"},
    {width:1440,pageName:"mydevices"},
    {width:1024,pageName:"mydevices"},
    {width:1848,pageName:"shared"},
    {width:1440,pageName:"shared"}
  ]){
    const {context,page}=await pageForViewport(width,900,true);
    try{
      const reply=list=>({status:200,contentType:"application/json",
        body:JSON.stringify({code:0,data:{list,total:list.length}})});
      await page.route("**/api/admin/my/peer/list**",route=>route.fulfill(reply(sample)));
      await page.route("**/api/admin/shared_devices/list**",route=>route.fulfill(reply(sample)));
      await page.locator('nav.side-scroll button[data-view="'+pageName+'"]').click();
      await page.locator('.data-table tbody tr:not(.table-detail-row)').first().waitFor();
      const actionCell=page.locator('.data-table tbody tr:not(.table-detail-row) .cell-action-list').first();
      assert.equal(await actionCell.locator('[data-action="device-connect"]').count(),1);
      await page.locator('[data-action="table-autofit"]').click();
      const geometry=await page.evaluate(()=>{
        const table=document.querySelector(".data-table"),region=table.closest(".table-scroll");
        const actions=table.querySelector(".cell-action-list");
        const buttons=[...actions.querySelectorAll("button")].map(el=>el.getBoundingClientRect());
        const date=table.querySelector('col[data-column="last_online_time"]');
        return {
          tableWidth:table.getBoundingClientRect().width,
          regionWidth:region.clientWidth,
          scrollWidth:region.scrollWidth,
          actionRows:Math.round(Math.max(...buttons.map(r=>r.top))-Math.min(...buttons.map(r=>r.top))),
          clipped:buttons.some(r=>r.left<actions.getBoundingClientRect().left-1||
            r.right>actions.getBoundingClientRect().right+1),
          dateWidth:date?.getBoundingClientRect().width||null,
          pageScrollWidth:document.documentElement.scrollWidth,
          viewport:innerWidth
        };
      });
      assert.ok(geometry.scrollWidth<=geometry.regionWidth+2,
        pageName+" at "+width+"px: auto-fit created horizontal overflow: "+JSON.stringify(geometry));
      assert.ok(Math.abs(geometry.tableWidth-geometry.regionWidth)<=2,
        pageName+" at "+width+"px: table no longer fills the container: "+JSON.stringify(geometry));
      assert.ok(geometry.actionRows<=1,
        pageName+" at "+width+"px: action buttons wrapped: "+JSON.stringify(geometry));
      assert.equal(geometry.clipped,false,
        pageName+" at "+width+"px: action buttons were clipped");
      assert.ok(geometry.pageScrollWidth<=geometry.viewport+2);
      if(geometry.dateWidth!==null)assert.ok(geometry.dateWidth>=130&&geometry.dateWidth<=168);
      await captureManagementScreenshot(page,"device-actions-fit-"+pageName+"-"+width+".png");
    }finally{await context.close();}
  }
});
test("WebClient2 device links show compact server settings and WebRTC checked",async()=>{
  for(const {width,height} of [{width:390,height:844},{width:1440,height:900}]){
    const context=await browser.newContext({
      viewport:{width,height},deviceScaleFactor:1,isMobile:width<600,hasTouch:width<600
    });
    try{
      const page=await context.newPage();
      await page.addInitScript(()=>{
        localStorage.setItem("rustdesk.console.token","admin-token");
        sessionStorage.setItem("rustdesk.console.token","admin-token");
      });
      await page.goto(baseUrl+"/webclient2/?id=shared-device-123&name=Shared%20Machine",
        {waitUntil:"domcontentloaded"});
      await page.locator("#v2-id").waitFor();
      assert.equal(await page.locator("#v2-id").inputValue(),"shared-device-123");
      assert.equal(await page.locator("#v2-webrtc").isChecked(),true);
      const checkbox=await page.locator("#v2-webrtc").boundingBox();
      assert.ok(checkbox&&Math.abs(checkbox.width-18)<=1&&Math.abs(checkbox.height-18)<=1,
        "WebRTC checkbox should have equal 18px dimensions: "+JSON.stringify(checkbox));
      assert.equal(await page.locator("#v2-server-settings").evaluate(el=>el.open),false);
      if(width<600)await page.locator("#v2-server-settings").scrollIntoViewIfNeeded();
      await captureManagementScreenshot(page,"webclient2-linked-settings-"+width+".png");
      await page.locator("#v2-server-settings summary").click();
      assert.equal(await page.locator("#v2-server-settings").evaluate(el=>el.open),true);
      assert.equal(await page.locator("#v2-host").isVisible(),true);
      if(width<600)await page.locator("#v2-server-settings").scrollIntoViewIfNeeded();
      await captureManagementScreenshot(page,"webclient2-expanded-settings-"+width+".png");
      await page.goto(baseUrl+"/webclient2/",{waitUntil:"domcontentloaded"});
      assert.equal(await page.locator("#v2-server-settings").evaluate(el=>el.open),true);
      if(width<600)await page.locator("#v2-server-settings").scrollIntoViewIfNeeded();
      await captureManagementScreenshot(page,"webclient2-manual-settings-"+width+".png");
    }finally{await context.close();}
  }
});


test("linked WebClient settings stay closed when the server configuration request fails",async()=>{
  const context=await browser.newContext({
    viewport:{width:390,height:844},deviceScaleFactor:2,isMobile:true,hasTouch:true,locale:"zh-CN"
  });
  try{
    const page=await context.newPage();
    await page.addInitScript(()=>{
      localStorage.setItem("rustdesk.console.token","admin-token");
    });
    await page.route("**/api/admin/config/server",route=>route.fulfill({
      status:500,contentType:"application/json",
      body:JSON.stringify({code:101,message:"暂时无法读取服务器设置"})
    }));
    await page.goto(baseUrl+"/webclient2/?id=464956471&name=meili",
      {waitUntil:"networkidle"});
    const settings=page.locator("#v2-server-settings");
    assert.equal(await settings.evaluate(el=>el.open),false);
    assert.equal(await page.locator("#v2-id").inputValue(),"464956471");
    await settings.scrollIntoViewIfNeeded();
    await captureManagementScreenshot(page,"webclient2-linked-settings-no-server.png");
    await page.reload({waitUntil:"networkidle"});
    assert.equal(await settings.evaluate(el=>el.open),false,
      "reloaded deep links must keep server settings collapsed");
    await page.locator("#v2-connect").click();
    assert.equal(await settings.evaluate(el=>el.open),true);
    assert.equal(await page.locator("#v2-host").evaluate(el=>el===document.activeElement),true);
    assert.match(await page.locator("#v2-message").textContent(),/请填写服务器和设备 ID/);
    await page.goto(baseUrl+"/webclient2/",{waitUntil:"networkidle"});
    assert.equal(await settings.evaluate(el=>el.open),true,
      "manually opening WebClient2 should show server configuration");
  }finally{await context.close();}
});


test("device groups show useful columns and edit registered devices without deleting them",async()=>{
  const {context,page}=await pageForViewport(1680,920,true);
  page.on("dialog",dialog=>dialog.accept());
  try{
    await page.locator('nav.side-scroll button[data-view="devicegroups"]').click();
    await page.locator('.data-table tbody tr').first().waitFor();
    assert.match(await page.locator('.content').innerText(),/实验室安全策略/);
    assert.match(await page.locator('.content').innerText(),/设备控制角色/);
    const idWidth=await page.locator('.data-table th[data-column="id"]').first().evaluate(e=>e.getBoundingClientRect().width);
    assert.ok(idWidth<=116,"numeric identifier column occupies too much width: "+idWidth);
    await page.locator('[data-action="device-group-devices"]').first().click();
    await page.locator('.device-group-table tbody tr').first().waitFor();
    assert.equal(await page.locator('.device-group-table tbody tr').count(),2);
    await page.route('**/api/admin/geoip/lookup',route=>route.fulfill({json:{code:0,data:{device_status:{"lab-workstation-1":true}}}}));
    await page.locator('#device-group-query').press('Enter');
    await page.locator('.device-group-identity [data-device-id="lab-workstation-1"] .device-status-dot.online').waitFor();
    const submitBatch=async expected=>{
      await page.locator('.device-group-selected[value="'+expected.peer_row_ids[0]+'"]').check();
      const [response]=await Promise.all([
        page.waitForResponse(response=>response.url().endsWith("/api/admin/device_group/devices/batch")&&response.request().method()==="POST"),
        page.locator('[data-action="device-group-submit"]').click()
      ]);
      assert.ok(response.ok());
      assert.deepEqual(response.request().postDataJSON(),expected);
      assert.deepEqual(deviceGroupBatchPayload,expected);
      await page.getByRole('button',{name:'移出选中设备',exact:true}).waitFor();
      await page.locator('.device-group-table tbody tr').first().waitFor();
    };
    await submitBatch({group_id:3,peer_row_ids:[501],action:"remove"});
    await page.locator('[data-action="device-group-tab"][data-mode="add"]').click();
    await page.locator('[data-action="device-group-tab"][data-mode="add"][aria-pressed="true"]').waitFor();
    await submitBatch({group_id:3,peer_row_ids:[101],action:"add"});
    const shot=path.join(__dirname,"test-screenshots","device-group-editor-desktop.png");
    fs.mkdirSync(path.dirname(shot),{recursive:true});
    await page.screenshot({path:shot,animations:"disabled"});
  }finally{await context.close();}
});

test("device group management remains usable on narrow screens",async()=>{
  const {context,page}=await pageForViewport(390,844,true);
  try{
    await page.locator('[data-action="mobile-open"]').click();
    await page.locator('nav.side-scroll button[data-view="devicegroups"]').click();
    await page.locator('.mobile-list article').first().waitFor();
    await page.locator('.mobile-list [data-action="device-group-devices"]').first().click();
    await page.locator('.device-group-table tbody tr').first().waitFor();
    const widths=await page.evaluate(()=>({
      viewport:window.innerWidth,
      document:document.documentElement.scrollWidth,
      drawer:document.querySelector('.drawer-device-group').getBoundingClientRect().width
    }));
    assert.ok(widths.drawer<=widths.viewport+1,"group editor wider than phone: "+JSON.stringify(widths));
    assert.ok(widths.document<=widths.viewport+1,"unexpected page overflow: "+JSON.stringify(widths));
    const choices=page.locator('.device-group-selected');
    const selectAll=page.getByRole('checkbox',{name:'选择本页设备'});
    for(const width of [320,390]){
      await page.setViewportSize({width,height:844});
      const region=page.locator('.device-group-list-scroll');
      assert.ok(await region.evaluate(node=>node.scrollWidth<=node.clientWidth+1));
      assert.ok(await page.getByText('student',{exact:true}).first().isVisible());
    }
    await choices.first().focus();
    await page.keyboard.press('Space');
    assert.ok(await choices.first().evaluate(node=>node===document.activeElement));
    assert.ok(await selectAll.evaluate(node=>node.indeterminate));
    await selectAll.click();
    assert.equal(await page.locator('.device-group-selected:checked').count(),2);
    await selectAll.click();
    assert.equal(await page.locator('.device-group-selected:checked').count(),0);
    await page.route('**/api/admin/peer/list?**',route=>route.fulfill({json:{code:0,data:{total:1,list:[{row_id:501,id:'lab-workstation-1',group_id:3}]}}}));
    await page.locator('[data-action="device-group-tab"][data-mode="add"]').click();
    await page.waitForFunction(()=>document.querySelector('.device-group-selected')?.disabled);
    assert.ok(await selectAll.isDisabled());
    assert.equal(await selectAll.isChecked(),false);
    await page.locator('[data-action="device-group-tab"][data-mode="members"]').click();
    await choices.first().waitFor();
    const shot=path.join(__dirname,"test-screenshots","device-group-editor-mobile.png");
    fs.mkdirSync(path.dirname(shot),{recursive:true});
    await page.screenshot({path:shot,animations:"disabled"});
  }finally{await context.close();}
});


test("avatar editor crops locally, uploads a WebP and removes it",async()=>{
  uploadedAvatar=null;
  const {context,page}=await pageForViewport(1440,900,false);
  try{
    await page.locator('button.side-avatar[data-view="profile"] .user-avatar').click();
    await page.locator('[data-action="avatar-edit"]').click();
    const dialog=page.locator("dialog.avatar-editor");
    await dialog.waitFor({state:"visible"});
    const png=await page.evaluate(()=>{
      const canvas=document.createElement("canvas");canvas.width=1024;canvas.height=512;
      const ctx=canvas.getContext("2d");ctx.fillStyle="#ff0000";ctx.fillRect(0,0,512,512);ctx.fillStyle="#0000ff";ctx.fillRect(512,0,512,512);
      return canvas.toDataURL("image/png").split(",")[1];
    });
    await dialog.locator('input[type="file"]').setInputFiles({name:"source.png",mimeType:"image/png",buffer:Buffer.from(png,"base64")});
    const preview=dialog.locator("canvas");
    await preview.waitFor({state:"visible"});
    await preview.hover();
    await page.mouse.wheel(0,-200);
    await page.waitForFunction(()=>Number(document.querySelector("[data-avatar-zoom]").value)>1);
    await dialog.locator("[data-avatar-zoom]").fill("1");
    const box=await preview.boundingBox(),x=box.x+box.width/2,y=box.y+box.height/2;
    const touch=await context.newCDPSession(page);
    try{
      await touch.send("Emulation.setTouchEmulationEnabled",{enabled:true,maxTouchPoints:2});
      await touch.send("Input.dispatchTouchEvent",{type:"touchStart",touchPoints:[{x:x-20,y,id:1},{x:x+20,y,id:2}]});
      await touch.send("Input.dispatchTouchEvent",{type:"touchMove",touchPoints:[{x:x-55,y,id:1},{x:x+55,y,id:2}]});
      await page.waitForFunction(()=>Number(document.querySelector("[data-avatar-zoom]").value)>1.5);
      await touch.send("Input.dispatchTouchEvent",{type:"touchEnd",touchPoints:[]});
    }finally{
      await touch.send("Emulation.setTouchEmulationEnabled",{enabled:false});
      await touch.detach();
    }
    await dialog.locator("[data-avatar-zoom]").fill("2");
    await dialog.locator("[data-avatar-x]").fill("1000");
    assert.equal(uploadedAvatar,null);
    await dialog.locator("[data-avatar-save]").click();
    await dialog.waitFor({state:"detached"});
    assert.ok(uploadedAvatar);
    assert.equal(uploadedAvatar.subarray(0,4).toString(),"RIFF");
    assert.equal(uploadedAvatar.subarray(8,12).toString(),"WEBP");
    assert.ok(uploadedAvatar.length<256*1024);
    assert.equal(uploadedAvatar.readUInt32LE(4)+8,uploadedAvatar.length);
    for(let offset=12;offset<uploadedAvatar.length;){
      const kind=uploadedAvatar.toString("ascii",offset,offset+4),size=uploadedAvatar.readUInt32LE(offset+4);
      assert.ok(["VP8X","ALPH","VP8 ","VP8L"].includes(kind),kind);
      if(kind==="VP8X")assert.equal(uploadedAvatar[offset+8]&~0x10,0);
      offset+=8+size+(size&1);
      assert.ok(offset<=uploadedAvatar.length);
    }
    await page.locator(".profile-avatar img").waitFor({state:"visible"});
    const result=await page.locator(".profile-avatar img").evaluate(async img=>{
      await img.decode();
      const canvas=document.createElement("canvas");canvas.width=256;canvas.height=256;
      const ctx=canvas.getContext("2d");ctx.drawImage(img,0,0);
      return {width:img.naturalWidth,height:img.naturalHeight,pixel:[...ctx.getImageData(128,128,1,1).data]};
    });
    assert.equal(result.width,256);assert.equal(result.height,256);
    assert.ok(result.pixel[2]>240&&result.pixel[0]<20,JSON.stringify(result));
    assert.equal(await page.locator(".mini-avatar img").count(),1);
    page.once("dialog",d=>d.accept());
    await page.locator('[data-action="avatar-remove"]').click();
    await page.waitForFunction(()=>!document.querySelector(".profile-avatar img"));
    assert.equal(uploadedAvatar,null);
  }finally{await context.close();uploadedAvatar=null;}
});

test("table avatars adapt to single and double line rows",async()=>{
  for(const width of [1440,1920]){
    const {context,page}=await pageForViewport(width,900,true);
    try{
      await page.locator('nav.side-scroll button[data-view="users"]').click();
      await page.locator('.data-table tbody .user-avatar').first().waitFor();
      const geometry=await page.evaluate(()=>[...document.querySelectorAll(".data-table tbody tr:not(.table-detail-row) .user-avatar")].map(avatar=>{
        const row=avatar.closest("tr"),bounds=avatar.getBoundingClientRect();
        return {width:bounds.width,height:bounds.height,rowHeight:row.getBoundingClientRect().height,double:!!row.querySelector(".date-time-stack,.entity-link-text,.cell-sub,.ip-location")};
      }));
      assert.ok(geometry.length>0);
      for(const item of geometry){
        assert.equal(item.width,item.double?32:24);
        assert.equal(item.height,item.width);
        assert.ok(item.height<item.rowHeight,JSON.stringify({width,item}));
      }
    }finally{await context.close();}
  }
});


async function assertTwoLineUserIdentities(locator){
  await locator.first().waitFor({state:"visible"});
  const layouts=await locator.evaluateAll(nodes=>nodes.filter(node=>node.getClientRects().length).map(node=>{
    const avatar=node.querySelector(":scope > .user-avatar"),
      name=node.querySelector(".user-identity-name"),secondary=node.querySelector(".user-identity-secondary");
    const box=el=>{const {x,y,width,height}=el.getBoundingClientRect();return {x,y,width,height};};
    return {avatar:box(avatar),name:box(name),secondary:box(secondary),avatarCount:node.querySelectorAll(".user-avatar").length,
      nameText:name.textContent,secondaryText:secondary.textContent};
  }));
  assert.ok(layouts.length>0);
  for(const layout of layouts){
    const {avatar,name,secondary,avatarCount}=layout;
    assert.equal(avatarCount,1,JSON.stringify(layout));
    assert.equal(avatar.width,32,JSON.stringify(layout));
    assert.equal(avatar.height,32,JSON.stringify(layout));
    assert.ok(name.x>=avatar.x+avatar.width+5,JSON.stringify(layout));
    assert.ok(Math.abs(name.x-secondary.x)<=1,JSON.stringify(layout));
    assert.ok(secondary.y>=name.y+name.height,JSON.stringify(layout));
    assert.ok(Math.abs(avatar.y+avatar.height/2-(name.y+secondary.y+secondary.height)/2)<=2,JSON.stringify(layout));
    assert.ok(name.width>0&&secondary.width>0,JSON.stringify(layout));
  }
}
test("member, public member, contact and user search portraits span both text lines",async()=>{
  for(const width of [1440,768,320]){
    const {context,page}=await pageForViewport(width,900,false);
    try{
      const memberAvatar="/avatar/11/"+"a".repeat(48)+".webp";
      const member={id:11,username:"alice",nickname:"Alice "+"很长的账户显示名称".repeat(5),avatar:memberAvatar};
      const owner={id:3,username:"owner",nickname:"Owner",avatar:""};
      const reply=(route,data)=>route.fulfill({json:{code:0,data}});
      await page.route("**/api/admin/my/group/list?*",route=>reply(route,{list:[{id:7,name:"我的家庭设备",type:3,owner_user_id:3},{id:8,name:"已加入的群组",type:3,owner_user_id:11}],total:2}));
      await page.route("**/api/admin/my/group/members?*",route=>reply(route,{user_ids:[3,11],users:[owner,member]}));
      await page.route("**/api/admin/my/group/anchors?*",route=>reply(route,{user_ids:[11],users:[member]}));
      await page.route("**/api/admin/contact/list",route=>reply(route,{outgoing:[{...member,user_id:11}],incoming:[{...owner,user_id:3}]}));
      await page.route("**/api/admin/my/directory/users?*",route=>reply(route,{list:[member],total:1}));
      const webp=Buffer.from("UklGRiwBAABXRUJQVlA4TB8BAAAv/8A/AA/wU98rcR+Cdv7jAY5r23aSCxiGlEAplgalUQolMDRn3//HH8yuiP47ctvIkTinnGfW3icc/g0MhaC51COtJG2J+mJg8y8DG4ejtQRHq2sdnSOROXBGc2sES8IF57d6sCRcUIa995pwxYVlCbcljd5rwhUrSxdGYZHvZYcXvrVtPS87vPCNbQyhtg2etw3euMrWhVDYFIIEb2zrsr2/hcsyPo3LeH+1yxCfuUsfn8qlS0/hovyS0/71k/33Iv3vSvzfzfi/++F/l+L/3Qz/u85zQ/BcEj4X8dzFc1v4XMhzJ8+tPPfi3Bw+l/Pcz3sD7x28t/Deg3sT7128t/Hex3sj7p28t/Ley3sz7t28t/Pej/834P87/NgPBwA=","base64");
      await page.route("**"+memberAvatar,route=>route.fulfill({contentType:"image/webp",body:webp}));
      const navigate=async(view)=>{
        if(await page.locator('button[data-action="mobile-open"]').isVisible())await page.locator('button[data-action="mobile-open"]').click();
        await page.locator('nav.side-scroll button[data-view="'+view+'"]').click();
        await page.waitForFunction(()=>!document.querySelector(".content .loading-table"));
      };
      const metric=await page.locator(".metric-identity").evaluate(node=>{
        const avatar=node.querySelector(":scope > .user-avatar").getBoundingClientRect();
        const value=node.querySelector(".metric-value").getBoundingClientRect();
        const label=node.querySelector(".metric-label").getBoundingClientRect();
        return {size:avatar.width,avatarRight:avatar.right,center:avatar.y+avatar.height/2,
          textLeft:value.x,labelLeft:label.x,textCenter:(value.y+label.bottom)/2};
      });
      assert.equal(metric.size,32);
      assert.ok(metric.textLeft>=metric.avatarRight+5&&Math.abs(metric.textLeft-metric.labelLeft)<=1);
      assert.ok(Math.abs(metric.center-metric.textCenter)<=2,JSON.stringify(metric));
      await navigate("mygroups");
      for(const id of [8,7]){
        for(const action of ["members","anchors"]){
          await page.locator('[data-action="'+action+'"][data-id="'+id+'"]:visible').first().click();
          const identities=page.locator(".drawer-body .status-row > .user-identity");
          await assertTwoLineUserIdentities(identities);
          await page.locator(".drawer-body .user-identity .user-avatar img").first().waitFor({state:"visible"});
          await page.waitForFunction(()=>!!document.querySelector(".drawer-body .user-identity .avatar-loaded img"));
          if(id===7)assert.ok(await page.locator("#member-choices input[name=selected]").count()>0);
          else assert.equal(await page.locator("#member-choices input[name=selected]").count(),0);
          await page.locator('.drawer-footer [data-action="close-modal"]').click();
        }
      }
      await navigate("contacts");
      await assertTwoLineUserIdentities(page.locator(".content .status-row > .user-identity"));
      await page.locator('#contact-form [data-action="picker-open"]').click();
      await page.locator(".picker-dialog .picker-query").fill("Ali");
      await page.locator('.picker-dialog [data-action="picker-search"]').click();
      await assertTwoLineUserIdentities(page.locator(".picker-dialog .picker-result.user-identity"));
      await page.locator('.picker-dialog [data-action="picker-select"][data-id="11"]').click();
      assert.equal(await page.locator('#contact-form input[name="user_id"]').inputValue(),"11");
      const overflow=await page.evaluate(()=>document.documentElement.scrollWidth-innerWidth);
      assert.ok(overflow<=2,"account layouts must fit the viewport");
    }finally{await context.close();}
  }
});

test("editing drafts and keyboard focus survive related-record inspection",async()=>{
  const {context,page}=await pageForViewport(1360,860,true);
  try{
    await page.locator('nav [data-view="accessRules"]').click();
    await page.locator('[data-action="create"]').click();
    await page.locator('#edit-form [name="name"]').fill('Draft access rule');
    await page.locator('#edit-form [name="target_type"]').selectOption('device');
    assert.equal(await page.locator('[data-picker-field="target_id"] .picker-manual-value').count(),1);
    await page.locator('#edit-form [name="source_type"]').selectOption('user');
    await page.locator('[data-picker-field="source_id"] [data-action="picker-open"]').click();
    await page.locator('.picker-dialog [data-action="entity-detail"]').first().click();
    await page.locator('.drawer [data-action="entity-back"]').click();
    assert.equal(await page.locator('#edit-form [name="name"]').inputValue(),'Draft access rule');
    assert.equal(await page.locator('#edit-form [name="source_type"]').inputValue(),'user');
    await page.locator('.picker-dialog [data-action="picker-select"]').first().click();
    assert.notEqual(await page.locator('[data-picker-field="source_id"] .picker-id').inputValue(),'');
    await page.keyboard.press('Tab');
    assert.ok(await page.evaluate(()=>!!document.activeElement.closest('.drawer')));
    await page.keyboard.press('Escape');
    await page.locator('.drawer').waitFor({state:'detached'});
    await page.locator('nav [data-view="users"]').click();
    const searched=page.waitForResponse(res=>{
      const url=new URL(res.url());
      return url.pathname==='/api/admin/user/list'&&url.searchParams.get('keyword')==='alice'&&res.ok();
    });
    await page.locator('#table-search').fill('alice');
    await searched;
    await page.waitForFunction(()=>!document.querySelector('.loading-table')&&document.querySelector('.table-scroll')?.textContent.includes('alice'));
    assert.equal(await page.locator('#table-search').inputValue(),'alice');
    assert.equal(await page.evaluate(()=>document.activeElement.id),'table-search');
  }finally{await context.close();}
});

test("captcha refresh preserves the login form",async()=>{
  const context=await browser.newContext({viewport:{width:390,height:844}});
  const page=await context.newPage();
  try{
    await page.route('**/api/admin/login-options',route=>route.fulfill({json:{code:0,data:{ops:[],need_captcha:true}}}));
    let generation=0;
    await page.route('**/api/admin/captcha',route=>route.fulfill({json:{code:0,data:{captcha:{id:String(++generation),b64:'data:image/png;base64,iVBORw0KGgo='}}}}));
    await page.goto(baseUrl+'/_admin/',{waitUntil:'networkidle'});
    await page.locator('#username').fill('alice');await page.locator('#password').fill('test-password');
    await page.locator('[data-action="captcha"]').click();
    await page.waitForFunction(()=>document.querySelector('[name="captcha_id"]')?.value==='2');
    assert.equal(await page.locator('#username').inputValue(),'alice');assert.equal(await page.locator('#password').inputValue(),'test-password');
  }finally{await context.close();}
});

test("long account names and the avatar editor stay within narrow viewports",async()=>{
  const {context,page}=await pageForViewport(820,800,true);
  try{
    await page.route('**/api/admin/user/current',route=>route.fulfill({json:{code:0,data:{id:1,username:'a'.repeat(64),nickname:'超长显示名称'.repeat(12),route_names:['*']}}}));
    await page.reload({waitUntil:'networkidle'});
    const dimensions=await page.evaluate(()=>{
      const metric=document.querySelector('.metric:last-child .metric-value'),logout=document.querySelector('[data-action="logout"]').getBoundingClientRect();
      return {width:document.documentElement.scrollWidth,viewport:innerWidth,logoutRight:logout.right,metricWidth:metric.clientWidth,metricScroll:metric.scrollWidth};
    });
    assert.ok(dimensions.width<=dimensions.viewport+2&&dimensions.logoutRight<=dimensions.viewport&&dimensions.metricScroll<=dimensions.metricWidth+2);
    await page.locator('button[data-view="profile"]').first().click();
    await page.locator('[data-action="avatar-edit"]').click();await page.setViewportSize({width:320,height:640});
    const bounds=await page.locator('dialog.avatar-editor').evaluate(dialog=>({height:dialog.clientHeight,scroll:dialog.scrollHeight,bottom:dialog.querySelector('[data-avatar-save]').getBoundingClientRect().bottom,viewport:innerHeight}));
    assert.ok(bounds.scroll<=bounds.height+2&&bounds.bottom<=bounds.viewport);
  }finally{await context.close();}
});

test("typing immediately after navigation preserves the search and browser history",async()=>{
  const {context,page}=await pageForViewport(1360,860,true);
  try{
    await page.locator('nav [data-view="accessRules"]').click();
    await page.waitForFunction(()=>!document.querySelector('.loading-table'));
    const searched=page.waitForResponse(res=>{
      const url=new URL(res.url());
      return url.pathname==='/api/admin/user/list'&&url.searchParams.get('keyword')==='alice'&&res.ok();
    },{timeout:5000});
    await page.evaluate(()=>{
      document.querySelector('nav [data-view="users"]').click();
      const search=document.getElementById('table-search');
      search.focus();search.value='alice';search.dispatchEvent(new Event('input',{bubbles:true}));
    });
    await searched;
    await page.waitForFunction(()=>!document.querySelector('.loading-table')&&document.querySelector('.table-scroll')?.textContent.includes('alice'));
    assert.equal(await page.locator('#table-search').inputValue(),'alice');
    assert.equal(await page.evaluate(()=>document.activeElement.id),'table-search');
    await page.goBack();
    await page.waitForFunction(()=>document.querySelector('h1')?.textContent==='连接访问规则');
    await page.goForward();
    await page.waitForFunction(()=>document.querySelector('h1')?.textContent==='用户账户');
  }finally{await context.close();}
});


test("device and address book editors submit the selected ID and keep the row identifier",async()=>{
  const {context,page}=await pageForViewport(1440,900,true);
  try{
    await page.locator('nav.side-scroll button[data-view="devices"]').click();
    await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="设备管理");
    await page.getByText("office",{exact:true}).first().waitFor();
    await page.locator('button[data-action="create"]').click();
    const editor=page.locator('#edit-form');
    assert.equal(await editor.locator('[name="id"]').count(),1);
    await editor.locator('input[name="id"]').fill("new-office");
    const created=page.waitForRequest(req=>req.url().endsWith("/api/admin/peer/create")&&req.method()==="POST");
    await page.locator('button[form="edit-form"]').click();
    assert.equal((await created).postDataJSON().id,"new-office");
    await editor.waitFor({state:"detached"});
    await page.locator('button[data-action="edit"][data-id="101"]:visible').click();
    assert.equal(await editor.locator('[name="id"]').count(),1);
    await editor.locator('input[name="id"]').fill("renamed-office");
    const updated=page.waitForRequest(req=>req.url().endsWith("/api/admin/peer/update")&&req.method()==="POST");
    await page.locator('button[form="edit-form"]').click();
    const payload=(await updated).postDataJSON();
    assert.equal(payload.id,"renamed-office");
    assert.equal(payload.row_id,101);
    await editor.waitFor({state:"detached"});
  }finally{await context.close();}
  const personal=await pageForViewport(1440,900,false);
  try{
    const page=personal.page;
    await page.route("**/api/admin/my/address_book/list?*",route=>route.fulfill({json:{code:0,data:{list:[{row_id:71,id:"old-book-id",alias:"Saved device",collection_id:0}],total:1}}}));
    await page.locator('nav.side-scroll button[data-view="addressbooks"]').click();
    await page.getByText("Saved device",{exact:true}).first().waitFor();
    const editor=page.locator('#edit-form');
    await page.locator('button[data-action="create"]').click();
    assert.equal(await editor.locator('[name="id"]').count(),1);
    const picker=editor.locator('.entity-picker[data-picker-field="id"]');
    await picker.locator('.picker-manual-value').fill("new-book-id");
    await picker.locator('[data-action="picker-manual-single"]').click();
    const created=page.waitForRequest(req=>req.url().endsWith("/api/admin/my/address_book/create")&&req.method()==="POST");
    await page.locator('button[form="edit-form"]').click();
    assert.equal((await created).postDataJSON().id,"new-book-id");
    await editor.waitFor({state:"detached"});
    await page.locator('button[data-action="edit"][data-id="71"]:visible').click();
    await picker.locator('.picker-manual-value').fill("updated-book-id");
    await picker.locator('[data-action="picker-manual-single"]').click();
    const updated=page.waitForRequest(req=>req.url().endsWith("/api/admin/my/address_book/update")&&req.method()==="POST");
    await page.locator('button[form="edit-form"]').click();
    const payload=(await updated).postDataJSON();
    assert.equal(payload.id,"updated-book-id");
    assert.equal(payload.row_id,71);
    await editor.waitFor({state:"detached"});
  }finally{await personal.context.close();}
});

test("CSV dialogs preserve the selected file and block duplicate submissions",async()=>{
  for(const width of [390,1360]){
    const {context,page}=await pageForViewport(width,850,false);
    try{
      await page.evaluate(()=>{
        const previous=window.fetch;
        window.csvTest={requests:0,mode:"fail",bytes:[]};
        window.fetch=async(path,options={})=>{
          if(String(path).endsWith("/my/address_book/import")){
            const state=window.csvTest;
            state.requests++;
            state.bytes=Array.from(new Uint8Array(await options.body.arrayBuffer()));
            if(state.mode==="fail")return new Promise(resolve=>{
              state.finish=()=>resolve(new Response(JSON.stringify({error:"CSV import temporarily unavailable"}),{status:503,headers:{"Content-Type":"application/json"}}));
            });
            return new Response(JSON.stringify({code:0,data:{created:1,updated:0}}),{status:200,headers:{"Content-Type":"application/json"}});
          }
          if(String(path).endsWith("/my/address_book/export"))return new Response(JSON.stringify({code:101,message:"CSV export temporarily unavailable"}),{status:200,headers:{"Content-Type":"application/json"}});
          return previous(path,options);
        };
      });
      if(await page.locator('button[data-action="mobile-open"]').isVisible())await page.locator('button[data-action="mobile-open"]').click();
      await page.locator('nav button[data-view="addressbooks"]').click();
      await page.locator('button[data-action="csv-import"]').click();
      const file=page.locator('#csv-file'),submit=page.locator('[data-action="csv-submit"]');
      const status=page.locator('#csv-transfer-status');
      assert.ok(Math.abs((await file.boundingBox()).width-(await page.locator('.drawer .form-grid').boundingBox()).width)<2);
      const bytes=Buffer.from("\ufeffid,alias\ndesk-123,测试设备\n");
      await file.setInputFiles({name:"devices.csv",mimeType:"text/csv",buffer:bytes});
      await submit.click();
      await page.waitForFunction(()=>typeof window.csvTest.finish==="function");
      assert.equal(await submit.isDisabled(),true);
      assert.equal(await file.isDisabled(),true);
      assert.equal(await status.isVisible(),true);
      assert.equal(await submit.textContent(),"正在导入…");
      assert.ok((await page.locator('.drawer [data-action="close-modal"]').evaluateAll(buttons=>buttons.map(button=>button.disabled))).every(Boolean));
      await submit.evaluate(button=>button.click());
      assert.equal(await page.evaluate(()=>window.csvTest.requests),1);
      assert.deepEqual(await page.evaluate(()=>window.csvTest.bytes),Array.from(bytes));
      await page.evaluate(()=>window.csvTest.finish());
      await page.getByText("CSV import temporarily unavailable",{exact:true}).waitFor();
      await page.waitForFunction(()=>!document.querySelector('[data-action="csv-submit"]')?.disabled);
      assert.equal(await file.evaluate(input=>input.files[0]?.name),"devices.csv");
      assert.equal(await file.isDisabled(),false);
      assert.equal(await status.isVisible(),false);
      assert.equal(await submit.textContent(),"导入 CSV");
      assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+2));
      await page.evaluate(()=>{window.csvTest.mode="success";});
      await submit.click();
      await page.getByText(/CSV 导入完成：新增 1 条/).waitFor();
      await page.locator('#csv-file').waitFor({state:"detached"});
      await page.locator('button[data-action="csv-export"]').click();
      await submit.click();
      await page.getByText("CSV export temporarily unavailable",{exact:true}).waitFor();
      assert.equal(await submit.isDisabled(),false);
      assert.ok(await page.locator('#modal-overlay').isVisible());
    }finally{await context.close();}
  }
});

test("administrator CSV dialog identifies the account and uses the full drawer width",async()=>{
  for(const width of [320,768,1360]){
    const {context,page}=await pageForViewport(width,900,true);
    try{
      if(await page.locator('button[data-action="mobile-open"]').isVisible())await page.locator('button[data-action="mobile-open"]').click();
      await page.locator('nav button[data-view="addressbooks"]').click();
      await page.locator('button[data-action="csv-import"]').click();
      const drawer=page.locator('.drawer');
      assert.match(await drawer.locator('.picker-trigger-label').innerText(),/Administrator.*编号 1/);
      const field=drawer.locator('#csv-file'),grid=drawer.locator('.form-grid');
      assert.ok(Math.abs((await field.boundingBox()).width-(await grid.boundingBox()).width)<2);
      await field.setInputFiles({name:"设备地址簿-"+("长期设备管理资料".repeat(8))+".csv",mimeType:"text/csv",buffer:Buffer.from("id\ndesk-123\n")});
      assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+2));
      await captureManagementScreenshot(page,"csv-admin-"+width+".png");
      await drawer.locator('button[data-action="close-modal"]').first().click();
      await page.locator('button[data-action="csv-export"]').click();
      assert.ok(Math.abs((await drawer.locator('.field.full').boundingBox()).width-(await drawer.locator('.form-grid').boundingBox()).width)<2);
    }finally{await context.close();}
  }
});

test("object picker controls remain reachable in short viewports",async()=>{
  const page=await browser.newPage();
  try{
    const style=fs.readFileSync(path.join(__dirname,"style.css"),"utf8");
    for(const viewport of [{width:320,height:280},{width:667,height:240}]){
      await page.setViewportSize(viewport);
      await page.setContent('<style>'+style+'</style><div class="picker-overlay"><section class="picker-dialog">'+
        '<header class="picker-dialog-head"><div><h2>选择账户</h2><p>输入名称或编号搜索账户并选择匹配结果。</p></div><button class="btn btn-sm">关闭</button></header>'+
        '<div class="picker-dialog-body"><div class="picker-dialog-toolbar"><input class="picker-query" type="search"><button class="btn btn-primary">搜索</button></div>'+
        '<div class="picker-results">'+Array.from({length:30},(_,i)=>'<div class="picker-result-row"><button class="picker-result"><strong>账户 '+i+'</strong><span>编号 '+i+'</span></button></div>').join('')+'</div></div>'+
        '<footer class="picker-dialog-footer"><span>选择结果后将显示名称和编号</span><button class="btn">完成</button></footer></section></div>');
      const dialog=page.locator(".picker-dialog");
      assert.ok(await dialog.evaluate(node=>node.scrollHeight>node.clientHeight&&getComputedStyle(node).overflowY==="auto"));
      await page.locator(".picker-query").fill("账户");
      if(viewport.width===667){
        const input=await page.locator(".picker-query").boundingBox();
        const button=await page.locator(".picker-dialog-toolbar button").boundingBox();
        assert.ok(input&&button&&Math.abs(input.y-button.y)<=1&&Math.abs(input.height-button.height)<=1,
          "picker search input and button must align vertically");
      }
      await page.locator(".picker-dialog-toolbar button").click();
      await page.locator(".picker-result").last().click();
      await page.locator(".picker-dialog-footer button").click();
      assert.ok(await dialog.evaluate(node=>node.getBoundingClientRect().bottom<=innerHeight&&node.getBoundingClientRect().top>=0));
    }
  }finally{await page.close();}
});

test("group administrator permissions and shared management dialogs across viewports",async()=>{
  for(const [width,height,global] of [[1848,900,false],[1440,900,false],[390,844,false],[1440,900,true]]){
    const {context,page}=await pageForViewport(width,height,global);
    try{
      const account=global?1:3;
      const groups=[
        {id:7,name:"实验室",type:3,owner_user_id:account,personal_role:3},
        {id:8,name:"技术支持",type:3,owner_user_id:11,personal_role:2},
        {id:9,name:"研发协作",type:3,owner_user_id:11,personal_role:1},
        {id:10,name:"已加入的群组",type:2,owner_user_id:11,personal_role:0}
      ].map(group=>({...group,member_count:5,device_count:12,anchor_count:1,created_at:"2026-12-12 10:00:00"}));
      const roster=group=>[
        {id:group.owner_user_id,username:"creator",nickname:"创建者账户",group_role:3},
        {id:21,username:"support",nickname:"技术支持人员",group_role:1},
        {id:22,username:"engineer",nickname:"研发人员",group_role:0},
        {id:23,username:"senior",nickname:"另一位高级管理员",group_role:2},
        ...(group.owner_user_id===account?[]:[{id:account,username:"current",nickname:"当前账户",group_role:group.personal_role}])
      ];
      const root=global?"/group":"/my/group";
      let submitted=null;
      await page.route("**/api/admin"+root+"/**",async route=>{
        const request=route.request(),url=new URL(request.url());
        const group=groups.find(item=>item.id===Number(url.searchParams.get("group_id")))||groups[0];
        const users=roster(group);
        let data={};
        if(url.pathname.endsWith("/list"))data={list:groups,total:groups.length};
        else if(url.pathname.endsWith("/members"))data={user_ids:users.map(user=>user.id),users};
        else if(url.pathname.endsWith("/anchors"))data={user_ids:[22],users:users.filter(user=>user.id===22)};
        else if(url.pathname.endsWith("/administrators")&&request.method()==="POST"){
          submitted=request.postDataJSON();
        }else return route.continue();
        await route.fulfill({status:200,contentType:"application/json",body:JSON.stringify({code:0,data})});
      });
      if(width<600)await page.locator('button[data-action="mobile-open"]').click();
      await page.locator('nav.side-scroll button[data-view="'+(global?"groups":"mygroups")+'"]').click();
      await page.waitForFunction(title=>document.querySelector("h1")?.textContent===title,global?"用户分组":"我的群组");
      const action=(id,name)=>page.locator('button[data-action="'+name+'"][data-id="'+id+'"]:visible');
      const prefix="group-roles-"+(global?"global":"personal")+"-"+width;
      const close=async()=>page.locator('.drawer-footer [data-action="close-modal"]').click();
      await action(8,"group-administrators").waitFor();
      if(!global){
        for(const group of groups){
          assert.equal(await action(group.id,"edit").count(),Number(group.personal_role>0));
          assert.equal(await action(group.id,"delete").count(),Number(group.personal_role>0));
          assert.equal(await action(group.id,"group-administrators").count(),Number(group.personal_role>=2));
        }
      }
      await captureManagementScreenshot(page,prefix+"-list.png");
      await action(8,"group-administrators").click();
      const drawer=page.locator("section.drawer");
      await drawer.getByRole("button",{name:"保存管理员设置"}).waitFor();
      assert.equal(await drawer.locator('select[name="group-role"][data-user-id="11"]').count(),0);
      assert.equal(await drawer.locator('select[name="group-role"][data-user-id="'+account+'"]').count(),Number(global));
      const memberRole=drawer.locator('select[name="group-role"][data-user-id="22"]');
      assert.equal(await memberRole.inputValue(),"0");
      await assertTwoLineUserIdentities(drawer.locator(".status-row > .user-identity"));
      assert.ok((await memberRole.boundingBox()).height>=42,"group role selector must have a full-height touch target");
      const bounds=await drawer.evaluate(node=>({
        scroll:node.scrollWidth,client:node.clientWidth,document:document.documentElement.scrollWidth,viewport:innerWidth
      }));
      assert.ok(bounds.scroll<=bounds.client+2&&bounds.document<=bounds.viewport+2,JSON.stringify(bounds));
      await captureManagementScreenshot(page,prefix+"-administrators.png");
      await memberRole.selectOption("1");
      await drawer.getByRole("button",{name:"保存管理员设置"}).click();
      await drawer.waitFor({state:"detached"});
      assert.deepEqual(submitted,{group_id:8,changes:[{user_id:22,role:1}]});
      await page.locator(".toast").waitFor({state:"hidden"});
      if(!global){
        await action(9,"members").click();
        await drawer.locator("#member-form").waitFor();
        for(const id of [11,3,21,23]){
          assert.equal(await drawer.locator('input[name="selected"][value="'+id+'"]').isDisabled(),true);
        }
        assert.equal(await drawer.locator('input[name="selected"][value="22"]').isEnabled(),true);
        await assertTwoLineUserIdentities(drawer.locator(".status-row > .user-identity"));
        await captureManagementScreenshot(page,prefix+"-ordinary-admin-members.png");
        await close();
        await action(9,"edit").click();
        await drawer.locator("#edit-form").waitFor();
        assert.equal(await drawer.locator('[name="name"]').inputValue(),"研发协作");
        await captureManagementScreenshot(page,prefix+"-editor.png");
        await close();
        await action(10,"members").click();
        await drawer.getByText("创建者账户",{exact:true}).waitFor();
        assert.equal(await drawer.locator("#member-form").count(),0);
        await captureManagementScreenshot(page,prefix+"-ordinary-member.png");
        await close();
      }
    }finally{await context.close();}
  }
});

async function assertMessageRegionAndButton(page,region,button){
  const message=await region.boundingBox(),control=await button.boundingBox();
  assert.ok(message&&control,"message and operation button must be visible");
  const overlapX=Math.min(message.x+message.width,control.x+control.width)-Math.max(message.x,control.x);
  const overlapY=Math.min(message.y+message.height,control.y+control.height)-Math.max(message.y,control.y);
  assert.ok(overlapX<=0||overlapY<=0,JSON.stringify({message,control}));
  assert.equal(await button.evaluate(node=>{
    const r=node.getBoundingClientRect(),hit=document.elementFromPoint(r.x+r.width/2,r.y+r.height/2);
    return !!hit&&node.contains(hit);
  }),true,"operation button must receive pointer events");
}

test("operation messages leave drawer and page actions usable across viewport sizes",async()=>{
  for(const [width,height] of [[1440,900],[820,900],[375,650],[375,420]]){
    const {context,page}=await pageForViewport(width,height,true);
    try{
      let requests=0;
      const longMessage="保存失败："+("测试错误详情，保留完整信息。".repeat(70));
      await page.route("**/api/admin/group/update",async route=>{
        requests++;
        const data=requests<=2?{code:101,message:longMessage}:requests===3?{code:101,message:"请检查群组名称"}:{code:0,data:{}};
        await route.fulfill({status:200,contentType:"application/json",body:JSON.stringify(data)});
      });
      if(width<=800)await page.locator('button[data-action="mobile-open"]').click();
      await page.locator('nav button[data-view="groups"]').click();
      await page.locator('button[data-action="edit"]:visible').first().click();
      const form=page.locator("#edit-form");
      const name=form.locator('[name="name"]');
      await name.fill("消息测试分组");
      const submit=page.locator('.drawer-footer [form="edit-form"]');
      const region=page.locator(".drawer > .toast-wrap");
      await submit.click();
      await region.locator(".toast.error").waitFor();
      assert.equal(await region.locator(".toast-message").textContent(),longMessage);
      assert.equal(await name.inputValue(),"消息测试分组");
      await assertMessageRegionAndButton(page,region,submit);
      await region.evaluate(node=>{node.scrollTop=node.scrollHeight;});
      assert.ok(await region.evaluate(node=>node.scrollTop>0),"long error must be scrollable");
      await submit.click();
      await region.getByText("（重复 2 次）",{exact:false}).waitFor();
      assert.equal(await region.evaluate(node=>node.scrollTop),0,"new feedback must be readable");
      await region.evaluate(node=>{node.scrollTop=node.scrollHeight;});
      await submit.click();
      await region.getByText("请检查群组名称",{exact:true}).waitFor();
      assert.equal(await region.evaluate(node=>node.scrollTop),0,"latest error must be visible");
      assert.equal(await region.locator(".toast").count(),2);
      await assertMessageRegionAndButton(page,region,submit);
      const bounds=await region.evaluate(node=>({height:node.getBoundingClientRect().height,viewport:innerHeight,overflow:document.documentElement.scrollWidth>innerWidth+2}));
      assert.ok(bounds.height<=bounds.viewport*.24+2&&!bounds.overflow,JSON.stringify(bounds));
      await region.locator(".toast-close").first().click();
      assert.equal(await region.locator(".toast").count(),1);
      await submit.click();
      await page.locator(".drawer").waitFor({state:"detached"});
      const pageMessages=page.locator(".main > .toast-wrap");
      await pageMessages.getByText("保存成功",{exact:true}).waitFor();
      assert.equal(await pageMessages.locator(".toast.error").count(),0);
      await assertMessageRegionAndButton(page,pageMessages,page.locator(".top-actions [data-action='refresh']"));
      assert.equal(requests,4);
    }finally{await context.close();}
  }
});

test("operation messages remain scoped to nested pickers and preserve form focus",async()=>{
  const {context,page}=await pageForViewport(375,650,true,async page=>{
    await page.route("**/_admin/app.js",route=>{
      const script=fs.readFileSync(path.join(__dirname,"app.js"),"utf8")
        .replace("  bootstrap().catch","  window.testOperationMessages={toast}; bootstrap().catch");
      return route.fulfill({contentType:"application/javascript; charset=utf-8",body:script});
    });
  });
  try{
    await page.locator('button[data-action="mobile-open"]').click();
    await page.locator('nav button[data-view="groups"]').click();
    await page.locator('button[data-action="members"]:visible').first().click();
    const drawer=page.locator(".drawer");
    const pickerTrigger=drawer.locator(".entity-picker-multi [data-action='picker-open']");
    await pickerTrigger.waitFor();
    await page.evaluate(()=>window.testOperationMessages.toast("群组操作失败",true));
    await drawer.locator(".toast.error").waitFor();
    await pickerTrigger.click();
    const picker=page.locator(".picker-dialog");
    const query=picker.locator(".picker-query");
    await query.fill("alice");
    await query.focus();
    await page.evaluate(()=>window.testOperationMessages.toast("对象选择失败",true));
    const region=picker.locator(":scope > .toast-wrap");
    await region.getByText("对象选择失败",{exact:true}).waitFor();
    assert.equal(await query.evaluate(node=>document.activeElement===node),true);
    assert.equal(await drawer.locator(".toast-wrap").count(),0);
    await assertMessageRegionAndButton(page,region,picker.getByRole("button",{name:"完成",exact:true}));
    await picker.getByRole("button",{name:"完成",exact:true}).click();
    await drawer.getByText("群组操作失败",{exact:true}).waitFor();
    assert.equal(await page.locator(".toast-wrap").count(),1);
    await drawer.locator(".drawer-footer [data-action='close-modal']").click();
    assert.equal(await page.locator(".toast.error").count(),0);
  }finally{await context.close();}
});

test("operation messages stay inside login forms without covering retry controls",async()=>{
  for(const [width,height] of [[1440,900],[375,650],[375,420]]){
    const context=await browser.newContext({viewport:{width,height},isMobile:width<600,hasTouch:width<600,locale:"zh-CN"});
    const page=await context.newPage();
    try{
      let attempts=0;
      await page.route("**/api/admin/login",async route=>{
        attempts++;
        await route.fulfill({status:200,contentType:"application/json",body:JSON.stringify({code:101,message:"登录失败，请重试"})});
      });
      await page.goto(baseUrl+"/_admin/",{waitUntil:"networkidle"});
      await page.locator("#username").fill("test-user");
      await page.locator("#password").fill("test-password");
      const submit=page.locator("#login-form .login-submit");
      const options=page.waitForResponse(response=>response.url().endsWith("/api/admin/login-options"));
      await submit.click();
      const region=page.locator("#login-form > .toast-wrap");
      await region.getByText("登录失败，请重试",{exact:true}).waitFor();
      // A failed login refreshes the options and replaces the form.
      await options;
      await page.waitForFunction(()=>{
        const button=document.querySelector("#login-form .login-submit");
        const messages=document.querySelector("#login-form > .toast-wrap");
        if(!button||!messages)return false;
        const r=button.getBoundingClientRect(),m=messages.getBoundingClientRect();
        return r.top>=0&&r.bottom<=innerHeight&&m.top>=0&&m.bottom<=innerHeight;
      },null,{timeout:5000});
      // Read both rectangles and pointer hit from a single layout frame. Separate
      // boundingBox calls can sample different positions during mobile scrolling.
      const geometry=await page.evaluate(()=>{
        const button=document.querySelector("#login-form .login-submit");
        const messages=document.querySelector("#login-form > .toast-wrap");
        if(!button||!messages)return null;
        const r=button.getBoundingClientRect(),m=messages.getBoundingClientRect();
        const hit=document.elementFromPoint(r.x+r.width/2,r.y+r.height/2);
        return {message:{x:m.x,y:m.y,width:m.width,height:m.height},control:{x:r.x,y:r.y,width:r.width,height:r.height},
          overlapX:Math.min(m.right,r.right)-Math.max(m.left,r.left),
          overlapY:Math.min(m.bottom,r.bottom)-Math.max(m.top,r.top),hit:!!hit&&button.contains(hit)};
      });
      assert.ok(geometry&&geometry.message.width>0&&geometry.message.height>0&&geometry.control.width>0&&geometry.control.height>0,
        "message and operation button must be visible");
      assert.ok(geometry.overlapX<=0||geometry.overlapY<=0,JSON.stringify(geometry));
      assert.equal(geometry.hit,true,"operation button must receive pointer events");
      assert.equal(await page.locator("#username").inputValue(),"test-user");
      assert.equal(await page.locator("#password").inputValue(),"test-password");
      await submit.click();
      await region.getByText("（重复 2 次）",{exact:false}).waitFor();
      assert.equal(attempts,2);
    }finally{await context.close();}
  }
});

test("legacy profile completion preserves session and accepts an empty real name",async()=>{
  let account={id:3,username:"legacy@example.test",email:"legacy@example.test",nickname:"",route_names:[],profile_completion_required:true,token:"user-token"};
  const {context,page}=await pageForViewport(375,812,false,async page=>{
    await page.route("**/api/admin/user/current",route=>route.fulfill({json:{code:0,data:account}}));
    await page.route("**/api/admin/user/profile",route=>{
      const input=route.request().postDataJSON();
      assert.deepEqual(input,{username:"legacy-user",nickname:""});
      account={...account,...input,profile_completion_required:false};
      return route.fulfill({json:{code:0,data:account}});
    });
  });
  try{
    const dialog=page.getByRole("dialog",{name:"完善个人资料"});
    await dialog.waitFor({state:"visible"});
    assert.equal(await dialog.locator('[data-action="close-modal"]').count(),0);
    await page.keyboard.press("Escape");
    assert.equal(await dialog.isVisible(),true);
    await dialog.locator("#profile-username").fill("legacy-user");
    await dialog.locator('button[form="account-profile-form"]').click();
    await dialog.waitFor({state:"detached"});
    assert.equal(await page.evaluate(()=>sessionStorage.getItem("rustdesk.console.token")),"user-token");
  }finally{await context.close();}
});

test("public registration submits username and optional real name",async()=>{
  const context=await browser.newContext({viewport:{width:375,height:812}});
  const page=await context.newPage();
  try{
    await page.route("**/api/admin/login-options",route=>route.fulfill({json:{code:0,data:{ops:[],register:true}}}));
    await page.route("**/api/admin/user/register",route=>{
      const input=route.request().postDataJSON();
      assert.deepEqual(input,{username:"registered-user",nickname:"",email:"",password:"example-password",confirm_password:"example-password"});
      return route.fulfill({json:{code:0,data:{id:3,username:input.username,nickname:"",route_names:[],token:"user-token",profile_completion_required:false}}});
    });
    await page.goto(baseUrl+"/_admin/",{waitUntil:"networkidle"});
    await page.locator('[data-action="register-account"]').click();
    await page.locator("#registration-username").fill("registered-user");
    await page.locator("#registration-password").fill("example-password");
    await page.locator("#registration-confirm").fill("example-password");
    await page.locator('button[form="register-account-form"]').click();
    await page.locator("#register-account-form").waitFor({state:"detached"});
    assert.equal(await page.evaluate(()=>sessionStorage.getItem("rustdesk.console.token")),"user-token");
  }finally{await context.close();}
});

test("ordinary user verifies a signed new email on a narrow screen",async()=>{
  let account={id:3,username:"owner",nickname:"Owner",email:"old@example.test",has_local_password:true,route_names:[],token:"user-token"};
  let confirmations=0;
  const payload=Buffer.from(JSON.stringify({purpose:"change-address",destination:"new@example.test"})).toString("base64url");
  const token="fixture."+payload+".signature",invalid="fixture."+payload+".invalid";
  const {context,page}=await pageForViewport(375,812,false,async p=>{
    await p.route("**/api/admin/user/current",route=>route.fulfill({json:{code:0,data:account}}));
    await p.route("**/api/admin/mfa/email/status",route=>route.fulfill({json:{code:0,data:{email:account.email,enabled:true,verified:true,mail_configured:true}}}));
    await p.route("**/api/admin/mfa/email/change/begin",route=>{
      assert.deepEqual(route.request().postDataJSON(),{email:"new@example.test",current_password:"example-password"});
      return route.fulfill({json:{code:0,data:{sent:true,expires_in_seconds:86400}}});
    });
    await p.route("**/api/admin/mfa/email/address/confirm",route=>{
      confirmations++;
      const value=route.request().postDataJSON().token;
      if(value===invalid)return route.fulfill({json:{code:101,message:"确认链接无效"}});
      assert.equal(value,token);
      account={...account,email:"new@example.test"};
      return route.fulfill({json:{code:0,data:{email:account.email}}});
    });
  });
  try{
    await page.evaluate(()=>{location.hash="#/profile";});
    await page.locator('[data-action="email-change"]').click();
    await page.locator("#email-change-address").fill("new@example.test");
    await page.locator("#email-change-password").fill("example-password");
    await page.locator('button[form="email-change-form"]').click();
    await page.getByText("确认链接已发送，请检查邮箱。",{exact:true}).waitFor();
    assert.equal(account.email,"old@example.test");
    assert.equal(confirmations,0);
    await page.evaluate(x=>{location.hash="#/email-address?token="+x;},invalid);
    const modal=page.locator("#modal-overlay");
    const btn=modal.locator('[data-action="email-address-confirm"]');
    await btn.waitFor({state:"visible"});
    assert.equal(new URL(page.url()).hash,"#/overview");
    assert.equal(confirmations,0);
    await btn.click();
    await page.getByText("确认链接无效",{exact:true}).first().waitFor();
    assert.equal(account.email,"old@example.test");
    await modal.getByRole("button",{name:"取消",exact:true}).click();
    await page.evaluate(x=>{location.hash="#/email-address?token="+x;},token);
    await btn.click();
    await page.getByText("邮箱已确认",{exact:true}).waitFor();
    assert.equal(confirmations,2);
    await page.evaluate(()=>{location.hash="#/profile";});
    await page.locator(".profile-summary-meta").getByText("new@example.test",{exact:true}).waitFor();
    assert.equal(account.email,"new@example.test");
    assert.equal(await page.evaluate(()=>sessionStorage.getItem("rustdesk.console.token")),"user-token");
  }finally{await context.close();}
});

test("log dates combine with current filters and stay usable on desktop and phone",async()=>{
  for(const [width,height] of [[1440,900],[390,844],[320,740]]){
    const {context,page}=await pageForViewport(width,height,true);
    try{
      if(width<800)await page.locator('button[data-action="mobile-open"]').click();
      await page.locator('nav.side-scroll button[data-view="connections"]').click();
      await page.waitForFunction(()=>document.querySelector("h1")?.textContent==="全部连接记录");
      const form=page.locator('[data-log-date-form]');
      const from=form.locator('[name="from_date"]'),to=form.locator('[name="to_date"]');
      assert.match(await from.inputValue(),/^\d{4}-\d{2}-\d{2}$/);
      await from.fill("2024-03-01");
      await to.fill("2024-03-19");
      const update=page.waitForResponse(response=>{
        const url=new URL(response.url());
        return url.pathname==="/api/admin/audit_conn/list"&&url.searchParams.get("from_date")==="2024-03-01"&&url.searchParams.get("to_date")==="2024-03-19";
      });
      await form.getByRole("button",{name:"应用日期"}).click();
      await update;
      const layout=await (await page.waitForFunction(()=>{
        const el=document.querySelector('[data-log-date-form]');
        if(!el||el.getBoundingClientRect().width===0||document.querySelector('.loading-table'))return false;
        const controls=[...el.querySelectorAll("button,input")].map(x=>({width:x.getBoundingClientRect().width,right:x.getBoundingClientRect().right,height:x.getBoundingClientRect().height}));
        if(controls.some(x=>x.width===0))return false;
        return {viewport:window.innerWidth,screen:document.documentElement.scrollWidth,right:el.getBoundingClientRect().right,controls};
      })).jsonValue();
      assert.ok(layout.screen<=layout.viewport+2,JSON.stringify(layout));
      assert.ok(layout.controls.every(x=>x.width>24&&x.height>=32&&x.right<=layout.right+2),JSON.stringify(layout));
      await captureManagementScreenshot(page,"log-dates-"+width+".png");
      await page.locator('[data-action="audit-export"]').click();
      assert.equal(await page.locator("#audit-filter-from_date").inputValue(),"2024-03-01");
      assert.equal(await page.locator("#audit-filter-to_date").inputValue(),"2024-03-19");
    }finally{await context.close();}
  }
});

test("overview distinguishes partial reads and retries only on demand at three widths",async()=>{
  for(const admin of [true,false]){
    for(const [width,height] of [[320,720],[390,844],[1440,900]]){
      const paths=admin?["/api/admin/peer/list","/api/admin/user/list","/api/admin/group/list"]:["/api/admin/my/peer/list","/api/admin/my/address_book/list","/api/admin/contact/list"];
      let failing=true,calls=0;
      const {context,page}=await pageForViewport(width,height,admin,async page=>{
        for(const [index,endpoint] of paths.entries())await page.route(url=>url.pathname===endpoint,route=>{
          calls++;
          if(failing&&index!==1)return route.fulfill({status:503,json:{code:101,message:"Synthetic internal details"}});
          const data=index===0?{list:[],total:0}:index===1?{list:[],total:7}:admin?{list:[],total:3}:{incoming:[{user_id:1}],outgoing:[{user_id:1},{user_id:2}]};
          return route.fulfill({json:{code:0,data}});
        });
      });
      try{
        await page.getByText("设备读取失败，请手动重试。",{exact:true}).waitFor();
        assert.equal(await page.getByText("暂无设备",{exact:true}).count(),0);
        assert.deepEqual(await page.locator(".metric-value").allTextContents().then(values=>values.slice(0,3)),["读取失败","7","读取失败"]);
        assert.doesNotMatch(await page.locator(".content").innerText(),/Synthetic internal details/);
        assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth),width);
        assert.equal(await page.evaluate(()=>[...document.querySelectorAll(".metric-value")].every(el=>el.scrollWidth<=el.clientWidth+1)),true);
        assert.equal(calls,3);
        await page.waitForTimeout(350);
        assert.equal(calls,3);
        failing=false;
        await page.getByRole("button",{name:"重试",exact:true}).click();
        await page.getByText("暂无设备",{exact:true}).waitFor();
        assert.deepEqual(await page.locator(".metric-value").allTextContents().then(values=>values.slice(0,3)),["0","7",admin?"3":"2"]);
        assert.equal(await page.getByRole("button",{name:"重试",exact:true}).count(),0);
        await page.waitForTimeout(350);
        assert.equal(calls,6);
      }finally{await context.close();}
    }
  }
});

test("client builder discloses auxiliary read errors without losing manual input or tasks",async()=>{
  for(const [width,height] of [[320,720],[390,844],[1440,900]]){
    const paths=["/api/admin/client_builder/profiles","/api/admin/client_builder/tasks","/api/admin/client_builder/versions","/api/admin/config/server"];
    let mode="failed",calls=0;
    const key=Buffer.alloc(32).toString("base64");
    const {context,page}=await pageForViewport(width,height,true,async page=>{
      await page.route(url=>paths.includes(url.pathname),route=>{
        calls++;
        const url=new URL(route.request().url()),index=paths.indexOf(url.pathname);
        if(index<2)return route.continue();
        if(mode==="failed")return route.fulfill({status:503,json:{code:101,message:"Synthetic private diagnostic"}});
        const data=index===2?(mode==="empty"?{list:[]}:{list:[{version:"1.5.3",platforms:["windows-x64"]}]}):(mode==="empty"?{}:{id_server:"synthetic.example.test",key});
        return route.fulfill({json:{code:0,data}});
      });
    });
    try{
      if(width<600)await page.locator('button[data-action="mobile-open"]').click();
      await page.locator('nav.side-scroll button[data-view="clientBuilder"]').click();
      await page.getByText("官方版本列表读取失败。",{exact:false}).waitFor();
      await page.getByText("服务器配置读取失败。",{exact:false}).waitFor();
      assert.equal(await page.getByText("Office Windows",{exact:true}).count(),1);
      assert.equal(await page.getByRole("button",{name:"下载安装程序",exact:true}).count(),1);
      assert.doesNotMatch(await page.locator(".content").innerText(),/Synthetic private diagnostic/);
      assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth),width);
      assert.equal(await page.evaluate(()=>[...document.querySelectorAll("#client-profile-form [role=status]")].every(el=>el.scrollWidth<=el.clientWidth+1)),true);
      assert.equal(calls,4);
      await page.locator("#client-version").fill("1.4.5");
      await page.locator("#client-host").fill("manual.example.test");
      await page.locator("#client-public_key").fill(key);
      assert.equal(await page.locator("#client-version").evaluate(el=>el.checkValidity()),true);
      assert.equal(await page.locator("#client-version").inputValue(),"1.4.5");
      assert.equal(await page.locator("#client-host").inputValue(),"manual.example.test");
      assert.equal(await page.locator("#client-public_key").inputValue(),key);
      await page.waitForTimeout(350);
      assert.equal(calls,4);
      mode="empty";
      await page.locator('button[data-action="refresh"]').first().click();
      await page.getByText("暂无可选官方版本。",{exact:false}).waitFor();
      await page.getByText("服务器当前未提供完整的默认地址和公钥",{exact:false}).waitFor();
      assert.equal(calls,8);
      mode="ok";
      await page.locator('button[data-action="refresh"]').first().click();
      await page.getByText("新建配置时自动填写本 API 服务器的地址和公钥",{exact:false}).waitFor();
      assert.equal(await page.locator("#client-version").inputValue(),"1.5.3");
      assert.equal(await page.locator("#client-host").inputValue(),"synthetic.example.test");
      assert.equal(await page.locator("#client-public_key").inputValue(),key);
      assert.equal(await page.getByRole("button",{name:"下载安装程序",exact:true}).count(),1);
      await page.waitForTimeout(350);
      assert.equal(calls,12);
    }finally{await context.close();}
  }
});

test("group detail separates unavailable members from empty and preserves nested back at three widths",async()=>{
  for(const [width,height] of [[320,720],[390,844],[1440,900]]){
    let mode="failed",calls=0;
    const {context,page}=await pageForViewport(width,height,true,async page=>{
      await page.route(url=>["/api/admin/group/detail/2","/api/admin/group/members"].includes(url.pathname),route=>{
        calls++;
        if(new URL(route.request().url()).pathname.endsWith("/detail/2"))return route.continue();
        if(mode==="failed")return route.fulfill({status:503,json:{code:101,message:"Synthetic private diagnostic"}});
        const data=mode==="empty"?{user_ids:[],users:[]}:{user_ids:[17],users:[{id:17,username:"synthetic_member",nickname:"合成成员"}]};
        return route.fulfill({json:{code:0,data}});
      });
    });
    try{
      if(width<600)await page.locator('button[data-action="mobile-open"]').click();
      await page.locator('nav.side-scroll button[data-view="users"]').click();
      await page.locator('[data-action="entity-detail"][data-entity-type="user"]:visible').first().click();
      const drawer=page.locator(".drawer"),group=drawer.locator('[data-action="entity-detail"][data-entity-type="group"][data-entity-id="2"]');
      await drawer.getByText("名下设备",{exact:false}).waitFor();
      await group.click();
      await drawer.getByText("成员详情暂不可用。可关闭后重新打开查看。",{exact:true}).waitFor();
      assert.equal(await drawer.getByText("没有关联成员。",{exact:true}).count(),0);
      assert.doesNotMatch(await drawer.innerText(),/Synthetic private diagnostic/);
      assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth),width);
      assert.equal(await drawer.locator('[role=status]').evaluate(x=>x.scrollWidth<=x.clientWidth+1),true);
      assert.equal(calls,2);
      await page.waitForTimeout(350);
      assert.equal(calls,2);
      await drawer.locator('[data-action="entity-back"]').click();
      await drawer.getByText("名下设备",{exact:false}).waitFor();
      mode="empty";await group.click();
      await drawer.getByText("没有关联成员。",{exact:true}).waitFor();
      assert.equal(await drawer.getByText("0 人",{exact:true}).count(),1);
      assert.equal(calls,4);
      await drawer.locator('[data-action="entity-back"]').click();
      mode="ok";await group.click();
      await drawer.getByText("合成成员",{exact:true}).waitFor();
      assert.equal(await drawer.getByText("1 人",{exact:true}).count(),1);
      await page.waitForTimeout(350);
      assert.equal(calls,6);
      await drawer.locator('[data-action="entity-back"]').click();
      await drawer.getByText("名下设备",{exact:false}).waitFor();
    }finally{await context.close();}
  }
});

test("ordinary log default and keyboard sorting compose with date and pagination at three widths",async()=>{
  for(const [width,height] of [[320,720],[390,844],[1440,900]]){
    const queries=[];
    const {context,page}=await pageForViewport(width,height,true,async page=>{
      await page.route(url=>url.pathname==="/api/admin/audit_conn/list",route=>{
        queries.push(new URL(route.request().url()).searchParams);
        return route.fulfill({json:{code:0,data:{list:[{id:21,peer_id:"fixture-desk",from_peer:"fixture-source",created_at:"2026-12-15 23:59:59"}],total:121}}});
      });
    });
    try{
      if(width<600)await page.locator('button[data-action="mobile-open"]').click();
      await page.locator('nav.side-scroll button[data-view="connections"]').click();
      const rendered=()=>page.waitForFunction(()=>!document.querySelector(".loading-table")&&!!document.querySelector(".mobile-sort"));
      await rendered();
      const last=()=>queries.at(-1);
      assert.equal(queries.length,1);
      assert.equal(last().has("sort_by"),false);
      if(width<600){
        assert.equal(await page.locator("#mobile-sort-column").inputValue(),"id");
        assert.match(await page.locator('[data-action="mobile-sort-dir"]').innerText(),/降序/);
      }else assert.equal(await page.locator('th[data-column="id"]').getAttribute("aria-sort"),"descending");
      const form=page.locator('[data-log-date-form]');
      await form.locator('[name="from_date"]').fill("2026-12-15");
      await form.locator('[name="to_date"]').fill("2026-12-15");
      const keyLoad=async(control,key)=>{
        const response=page.waitForResponse(r=>new URL(r.url()).pathname==="/api/admin/audit_conn/list");
        await control.focus();await control.press(key);await response;await rendered();
      };
      await keyLoad(form.getByRole("button",{name:"应用日期",exact:true}),"Enter");
      assert.equal(last().has("sort_by"),false);
      assert.equal(last().get("from_date"),"2026-12-15");
      const direction=width<600?page.locator('[data-action="mobile-sort-dir"]'):page.locator('[data-action="sort-table"][data-column="id"]');
      await keyLoad(direction,"Enter");
      assert.equal(last().get("sort_by"),"id");
      assert.equal(last().get("sort_dir"),"asc");
      const selector=page.locator(width<600?"#mobile-sort-column":"#table-sort-column");
      await keyLoad(selector,"End");
      assert.equal(last().get("sort_by"),"created_at");
      assert.equal(last().get("sort_dir"),"asc");
      await keyLoad(page.getByRole("button",{name:"第 2 页",exact:true}),"Enter");
      assert.equal(last().get("page"),"2");
      assert.equal(last().get("sort_by"),"created_at");
      assert.equal(last().get("sort_dir"),"asc");
      assert.equal(last().get("from_date"),"2026-12-15");
      assert.equal(last().get("to_date"),"2026-12-15");
      // Existing reference/presence hydration may replace the table after the
      // main list response. Sample the live sort control and document together,
      // without relaxing the no-overflow assertion.
      const geometry=await (await page.waitForFunction(selector=>{
        const control=document.querySelector(selector);
        if(!control?.isConnected)return false;
        const r=control.getBoundingClientRect();
        if(r.width<=0||r.height<=0)return false;
        return {doc:document.documentElement.scrollWidth,viewport:innerWidth,width:r.width,left:r.left,right:r.right};
      },width<600?"#mobile-sort-column":"#table-sort-column")).jsonValue();
      assert.equal(geometry.doc,width,JSON.stringify(geometry));
      assert.ok(geometry.width>24&&geometry.left>=0&&geometry.right<=width+1,JSON.stringify({width,geometry}));
      await page.waitForTimeout(350);
      assert.equal(queries.length,5);
    }finally{await context.close();}
  }
});

test("settings bounded same-day previews state their caps without changing existing refreshes",async()=>{
  const histories=Array.from({length:18},(_,i)=>({id:18-i,setting_key:"synthetic_setting_"+(18-i),storage:"application",enabled:true,changed_at:"2026-12-15 12:00:00"}));
  const failures=Array.from({length:33},(_,i)=>({id:33-i,status:"failed",attempts:1,last_error:"synthetic failure",created_at:"2026-12-15 12:00:00"}));
  const paths=["/api/admin/settings/effective","/api/admin/settings/overview","/api/admin/settings/history","/api/admin/settings/outbox"];
  for(const [width,height] of [[320,720],[390,844],[1440,900]]){
    const calls=[];
    const {context,page}=await pageForViewport(width,height,true,async page=>{
      await page.route(url=>paths.includes(url.pathname),route=>{
        const u=new URL(route.request().url());calls.push({path:u.pathname,q:u.searchParams});
        if(u.pathname===paths[0])return route.continue();
        const data=u.pathname===paths[1]?{summary:{},outbox:{push:{pending:0,failed:33},notification:{pending:0,failed:2}}}:u.pathname===paths[2]?{list:histories.slice(0,Number(u.searchParams.get("limit")))}:{list:failures.slice(0,u.searchParams.get("category")==="push"?30:2)};
        return route.fulfill({json:{code:0,data}});
      });
    });
    try{
      if(width<600)await page.locator('button[data-action="mobile-open"]').click();
      await page.locator('nav.side-scroll button[data-view="settings"]').click();
      await page.locator('button[data-action="settings-tab"][data-tab="overview"]').click();
      const notes=page.locator(".settings-preview-limit");
      await notes.first().waitFor();
      assert.equal(await notes.count(),2);
      assert.equal(calls.length,4);
      for(const key of ["settings","settingsOutbox"]){
        const form=page.locator('[data-log-date-form][data-log-key="'+key+'"]');
        await form.locator('[name="from_date"]').fill("2026-12-15");
        await form.locator('[name="to_date"]').fill("2026-12-15");
        const response=page.waitForResponse(r=>new URL(r.url()).pathname===paths[2]);
        await form.getByRole("button",{name:"应用日期",exact:true}).click();
        await response;
        await notes.first().waitFor();
      }
      assert.equal(calls.length,12);
      assert.match(await notes.filter({hasText:"最多显示 15 条"}).innerText(),/已达到显示上限/);
      assert.match(await notes.filter({hasText:"最多显示 30 条"}).innerText(),/已达到显示上限/);
      assert.equal(await page.locator(".settings-history .status-row").count(),15);
      assert.equal(await page.locator(".settings-failed-list .status-row").count(),30);
      const geometry=await page.evaluate(()=>({doc:document.documentElement.scrollWidth,notes:[...document.querySelectorAll(".settings-preview-limit")].map(el=>({left:el.getBoundingClientRect().left,right:el.getBoundingClientRect().right,scroll:el.scrollWidth,client:el.clientWidth}))}));
      assert.equal(geometry.doc,width,JSON.stringify(geometry));
      assert.ok(geometry.notes.length===2&&geometry.notes.every(r=>r.left>=0&&r.right<=width+1&&r.scroll<=r.client+1),JSON.stringify(geometry));
      await page.waitForTimeout(350);
      assert.equal(calls.length,12);
      await page.locator('[data-action="settings-outbox-category"][data-category="notification"]').click();
      await page.waitForFunction(()=>document.querySelectorAll(".settings-failed-list .status-row").length===2);
      assert.equal(calls.length,16);
      assert.doesNotMatch(await notes.filter({hasText:"最多显示 30 条"}).innerText(),/已达到显示上限/);
      assert.match(await notes.filter({hasText:"最多显示 15 条"}).innerText(),/已达到显示上限/);
      for(const path of paths.slice(2)){
        const q=calls.filter(x=>x.path===path).at(-1).q;
        assert.equal(q.get("from_date"),"2026-12-15");
        assert.equal(q.get("to_date"),"2026-12-15");
        if(path===paths[2])assert.equal(q.get("limit"),"15");
        else{assert.equal(q.get("category"),"notification");assert.equal(q.has("limit"),false);}
      }
      await page.locator('button[data-action="refresh"]').first().click();
      await page.waitForTimeout(350);
      assert.equal(calls.length,20);
      assert.equal(await page.locator(".settings-failed-list .status-row").count(),2);
    }finally{await context.close();}
  }
});

test("settings preview loading hides unconfirmed rows and limits during ordinary delayed reads",async()=>{
  const histories=Array.from({length:15},(_,i)=>({id:15-i,setting_key:"synthetic_setting_"+i,storage:"application",enabled:true}));
  const push=Array.from({length:30},(_,i)=>({id:30-i,status:"failed",last_error:"synthetic push event"}));
  const paths=["/api/admin/settings/effective","/api/admin/settings/overview","/api/admin/settings/history","/api/admin/settings/outbox"];
  for(const [width,height] of [[320,720],[390,844],[1440,900]]){
    const held=[],calls=[],mutations=[];let empty=false,fail=false;
    const {context,page}=await pageForViewport(width,height,true,async page=>{
      await page.route(url=>url.pathname==="/api/admin/settings/outbox/retry",route=>{mutations.push(route.request().method());return route.abort();});
      await page.route(url=>paths.includes(url.pathname),async route=>{
        const u=new URL(route.request().url());calls.push({path:u.pathname,q:u.searchParams,method:route.request().method()});
        if(u.pathname===paths[0])return route.continue();
        if(u.pathname===paths[1])return route.fulfill({json:{code:0,data:{summary:{},outbox:{push:{pending:0,failed:30},notification:{pending:0,failed:1}}}}});
        await new Promise(resolve=>held.push(resolve));
        if(fail)return route.fulfill({json:{code:101,message:"synthetic status unavailable"}});
        const list=empty?[]:u.pathname===paths[2]?histories:u.searchParams.get("category")==="push"?push:[{id:65,status:"failed",last_error:"synthetic email event"}];
        return route.fulfill({json:{code:0,data:{list}}});
      });
    });
    const release=()=>held.splice(0).forEach(resolve=>resolve());
    const pending=async()=>{
      await page.locator('.settings-preview-loading').first().waitFor();
      assert.equal(await page.locator('.settings-preview-loading').count(),2);
      for(const selector of ['.settings-preview-limit','.settings-history .status-row','.settings-failed-list .status-row','[data-action="settings-outbox-retry"]'])assert.equal(await page.locator(selector).count(),0,selector);
      assert.equal(await page.getByText('此日期范围内没有设置修改记录。',{exact:true}).count(),0);
      assert.equal(await page.getByText('此类别暂无处理失败的事件。',{exact:true}).count(),0);
      const geometry=await page.evaluate(()=>({doc:document.documentElement.scrollWidth,loaders:[...document.querySelectorAll('.settings-preview-loading')].map(x=>({left:x.getBoundingClientRect().left,right:x.getBoundingClientRect().right,scroll:x.scrollWidth,client:x.clientWidth}))}));
      assert.equal(geometry.doc,width);assert.ok(geometry.loaders.length===2&&geometry.loaders.every(r=>r.left>=0&&r.right<=width+1&&r.scroll<=r.client+1),JSON.stringify(geometry));
      // Wait for both intentionally-held reads to reach the fixture without sending another request.
      for(let i=0;i<60&&held.length!==2;i++)await new Promise(resolve=>setTimeout(resolve,20));assert.equal(held.length,2);
    };
    try{
      if(width<600)await page.locator('button[data-action="mobile-open"]').click();
      await page.locator('nav.side-scroll button[data-view="settings"]').click();
      await page.locator('button[data-action="settings-tab"][data-tab="overview"]').click();
      await pending();release();await page.locator('.settings-preview-limit').first().waitFor();
      assert.equal(await page.locator('.settings-history .status-row').count(),15);assert.equal(await page.locator('.settings-failed-list .status-row').count(),30);
      for(const key of ["settings","settingsOutbox"]){
        const form=page.locator('[data-log-date-form][data-log-key="'+key+'"]');
        await form.locator('[name="from_date"]').fill('2026-12-15');await form.locator('[name="to_date"]').fill('2026-12-15');
        await form.getByRole('button',{name:'应用日期',exact:true}).click();await pending();release();await page.locator('.settings-preview-limit').first().waitFor();
      }
      await page.locator('[data-action="settings-outbox-category"][data-category="notification"]').click();await pending();release();await page.getByText('synthetic email event',{exact:false}).waitFor();
      assert.equal(await page.locator('.settings-failed-list .status-row').count(),1);assert.equal(await page.locator('.settings-preview-limit').filter({hasText:'已达到显示上限'}).count(),1);
      empty=true;await page.locator('button[data-action="refresh"]').first().click();await pending();release();await page.getByText('此类别暂无处理失败的事件。',{exact:true}).waitFor();assert.equal(await page.getByText('此日期范围内没有设置修改记录。',{exact:true}).count(),1);assert.equal(await page.locator('.settings-preview-limit').filter({hasText:'已达到显示上限'}).count(),0);
      fail=true;await page.locator('button[data-action="refresh"]').first().click();await pending();release();await page.getByText('读取数据失败',{exact:true}).waitFor();assert.equal(await page.locator('.settings-preview-limit').count(),0);assert.equal(await page.locator('[data-action="settings-outbox-retry"]').count(),0);
      empty=false;fail=false;await page.getByRole('button',{name:'重试',exact:true}).click();await pending();release();await page.getByText('synthetic email event',{exact:false}).waitFor();
      assert.equal(calls.length,28);assert.ok(calls.every(c=>c.method==='GET'));assert.deepEqual(mutations,[]);
      for(const path of paths.slice(2)){
        const q=calls.filter(c=>c.path===path).at(-1).q;assert.equal(q.get('from_date'),'2026-12-15');assert.equal(q.get('to_date'),'2026-12-15');assert.equal(q.get(path===paths[2]?'limit':'category'),path===paths[2]?'15':'notification');
      }
      await page.waitForTimeout(350);assert.equal(calls.length,28);assert.deepEqual(mutations,[]);
    }finally{release();await context.close();}
  }
});


// Normal authenticated console UI only; mock preferences/profiles and synthetic local image bytes.
test("avatar policy matrix uses real profile, theme and responsive modal",async()=>{
  fs.mkdirSync(path.join(__dirname,"test-screenshots"),{recursive:true});
  const policyLabel="设置个人头像";
  for(const width of [320,390,1440])for(const theme of ["light","dark"])for(const policy of ["none","recommend","required"])for(const set of [false,true]){
    const {context,page}=await pageForViewport(width,900,false,async p=>{
      await p.addInitScript(theme=>localStorage.setItem("rustdesk.console.theme",theme),theme);
      await p.route("**/api/admin/config/admin*",r=>r.fulfill({json:{code:0,data:{title:"Synthetic",avatar_policy:policy}}}));
      await p.route("**/api/admin/user/current",r=>r.fulfill({json:{code:0,data:{id:3,username:"fixture",nickname:"合成用户",avatar:set?avatarVersion:"",route_names:[],token:"user-token"}}}));
    });
    try{
      const prompt=page.getByRole("dialog",{name:policyLabel,exact:true});
      const expected=!set&&policy!=="none";
      assert.equal(await prompt.count(),expected?1:0,`${width}/${theme}/${policy}/${set}`);
      if(!expected)continue;
      await prompt.waitFor();
      assert.equal(await prompt.locator('[data-action="avatar-edit"]').count(),1);
      assert.equal(await prompt.locator('[data-action="close-modal"]').count(),policy==="recommend"?2:0);
      const upload=await prompt.locator('[data-action="avatar-edit"]').boundingBox();assert.ok(upload&&upload.height>=44);
      assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1),true);
      assert.equal(await page.evaluate(()=>document.querySelector('#modal-overlay .drawer').contains(document.activeElement)),true);
      await page.screenshot({path:path.join(__dirname,"test-screenshots","avatar-policy-"+policy+"-"+theme+"-"+width+".png"),animations:"disabled"});
      if(policy==="recommend"){
        await prompt.getByRole("button",{name:"暂不设置"}).click();await prompt.waitFor({state:"detached"});
        await page.reload({waitUntil:"networkidle"});assert.equal(await prompt.count(),0,"session dismissal must survive refresh");
      }else{
        await page.keyboard.press("Escape");assert.equal(await prompt.count(),1);
        await page.locator("#modal-overlay").dispatchEvent("click");assert.equal(await prompt.count(),1);
        await prompt.getByRole("button",{name:"设置头像"}).click();
        const editor=page.locator("dialog.avatar-editor");await editor.waitFor();
        await editor.getByRole("button",{name:"取消",exact:true}).click();await editor.waitFor({state:"detached"});
        assert.equal(await prompt.count(),1,"crop cancellation must retain required explanation");
      }
    }finally{await context.close();}
  }
});

test("avatar policy required waits for real upload and confirmed profile",async()=>{
  let saved="",bytes=null,mode="failed",posts=0,reads=0;
  const {context,page}=await pageForViewport(390,900,false,async p=>{
    await p.route("**/api/admin/config/admin*",r=>r.fulfill({json:{code:0,data:{title:"Synthetic",avatar_policy:"required"}}}));
    await p.route("**/api/admin/user/current",r=>{reads++;return r.fulfill({json:{code:0,data:{id:3,username:"fixture",nickname:"合成用户",avatar:saved,route_names:[],token:"user-token"}}});});
    await p.route("**/api/admin/user/avatar",r=>{
      posts++;const body=r.request().postDataBuffer();assert.ok(body&&body.subarray(8,12).toString()==="WEBP");assert.ok(body.length<=256*1024);
      if(mode==="failed")return r.fulfill({status:503,json:{code:101,message:"合成上传失败"}});
      if(mode==="invalid")return r.fulfill({json:{code:0,data:{avatar:""}}});
      if(mode==="unconfirmed")return r.fulfill({json:{code:0,data:{avatar:avatarVersion}}});
      saved=avatarVersion;bytes=body;return r.fulfill({json:{code:0,data:{avatar:avatarVersion}}});
    });
    await p.route("**"+avatarVersion,r=>bytes?r.fulfill({contentType:"image/webp",body:bytes}):r.fulfill({status:404,body:""}));
  });
  try{
    const prompt=page.getByRole("dialog",{name:"设置个人头像",exact:true});await prompt.waitFor();
    await prompt.getByRole("button",{name:"设置头像"}).focus();await page.keyboard.press("Shift+Tab");
    assert.equal(await page.evaluate(()=>document.activeElement?.textContent),"退出登录");
    await page.keyboard.press("Tab");assert.equal(await page.evaluate(()=>document.activeElement?.textContent),"设置头像");
    await prompt.getByRole("button",{name:"设置头像"}).click();const editor=page.locator("dialog.avatar-editor");await editor.waitFor();
    const png=await page.evaluate(()=>{const c=document.createElement("canvas");c.width=c.height=256;const x=c.getContext("2d");x.fillStyle="#2356de";x.fillRect(0,0,256,256);return c.toDataURL("image/png").split(",")[1];});
    await editor.locator('input[type="file"]').setInputFiles({name:"fixture.png",mimeType:"image/png",buffer:Buffer.from(png,"base64")});
    await editor.locator("canvas").waitFor();
    for(const [next,error] of [["failed",/合成上传失败/],["invalid",/未返回有效头像/],["unconfirmed",/暂未确认头像已保存/]]){
      mode=next;await editor.getByRole("button",{name:"保存头像"}).click();
      await editor.locator(".avatar-crop-error").filter({hasText:error}).waitFor();assert.equal(await prompt.count(),1);
    }
    const before=reads;mode="success";await editor.getByRole("button",{name:"保存头像"}).click();
    await editor.waitFor({state:"detached"});await prompt.waitFor({state:"detached"});
    assert.ok(reads>before);assert.equal(posts,4);assert.equal(saved,avatarVersion);assert.ok(bytes);
    const storedImage=page.locator(".mini-avatar img");await storedImage.waitFor({state:"attached"});assert.equal(await storedImage.getAttribute("src"),avatarVersion);await page.reload({waitUntil:"networkidle"});assert.equal(await prompt.count(),0);
  }finally{await context.close();}
});

test("avatar policy settings use normal administrator revision save and no restart",async()=>{
  fs.mkdirSync(path.join(__dirname,"test-screenshots"),{recursive:true});
  let mode="none",version=1,changes=[];
  const {context,page}=await pageForViewport(1440,900,true,async p=>{
    await p.route("**/api/admin/config/admin*",r=>r.fulfill({json:{code:0,data:{title:"Synthetic",avatar_policy:mode}}}));
    await p.route("**/api/admin/user/current",r=>r.fulfill({json:{code:0,data:{id:1,username:"fixture-admin",avatar:avatarVersion,route_names:["*"],token:"admin-token"}}}));
    await p.route("**/api/admin/settings/effective*",r=>r.fulfill({json:{code:0,data:{bootstrap_version:0,database_version:version,items:[{key:"admin.avatar-policy",name:"头像策略",description:"仅管理网页提示",category:"常规与登录",value_type:"string",current_value:mode,stored_value:mode,override_enabled:true,active:true,requires_restart:false,source:"网页设置",environment:"RUSTDESK_API_ADMIN_AVATAR_POLICY"}]}}}));
    await p.route("**/api/admin/settings/overrides",r=>{const body=r.request().postDataJSON();assert.equal(body.database_version,version);assert.equal(body.changes[0].key,"admin.avatar-policy");mode=body.changes[0].value;changes.push(mode);version++;return r.fulfill({json:{code:0,data:{saved:true}}});});
  });
  try{
    await page.locator('[data-view="settings"]').first().click();await page.locator('[data-action="settings-category"][data-category="常规与登录"]').click();const item=page.locator('[data-setting-item="admin.avatar-policy"]');await item.waitFor();
    const select=item.locator("select");assert.deepEqual(await select.locator("option").allTextContents(),["不做要求","建议设置头像","必须设置头像"]);
    for(const value of ["recommend","required","none"]){
      await select.selectOption(value);page.once("dialog",d=>d.accept());await item.locator('[data-action="setting-save"]').click();
      await page.waitForFunction(v=>document.querySelector('[data-setting-item="admin.avatar-policy"] select')?.value===v&&document.querySelector('[data-setting-item="admin.avatar-policy"] .settings-current-value')?.textContent===({none:"不做要求",recommend:"建议设置头像",required:"必须设置头像"})[v],value);
      assert.doesNotMatch(await item.innerText(),/重启/);
    }
    assert.deepEqual(changes,["recommend","required","none"]);
    await page.screenshot({path:path.join(__dirname,"test-screenshots","avatar-policy-settings.png"),animations:"disabled"});
  }finally{await context.close();}
});


test("avatar policy unknown read shows ordinary retry and restores required",async()=>{
  fs.mkdirSync(path.join(__dirname,"test-screenshots"),{recursive:true});
  for(const width of [320,390,1440])for(const failure of ["db","transport"]){
    let attempts=0;
    const {context,page}=await pageForViewport(width,900,false,async p=>{
      await p.addInitScript(theme=>localStorage.setItem("rustdesk.console.theme",theme),failure==="db"?"light":"dark");
      await p.route("**/api/admin/config/admin*",r=>{
        const opt=new URL(r.request().url()).searchParams.get("avatar_policy")==="1";
        if(!opt)return r.fulfill({json:{code:0,data:{title:"Synthetic",avatar_policy:"none"}}});
        attempts++;
        if(attempts===1){if(failure==="transport")return r.abort("failed");return r.fulfill({json:{code:0,data:{title:"Synthetic",avatar_policy:""}}});}
        return r.fulfill({json:{code:0,data:{title:"Synthetic",avatar_policy:"required"}}});
      });
      await p.route("**/api/admin/user/current",r=>r.fulfill({json:{code:0,data:{id:3,username:"fixture",avatar:"",route_names:[],token:"user-token"}}}));
    });
    try{
      const notice=page.locator(".avatar-policy-notice"),prompt=page.getByRole("dialog",{name:"设置个人头像",exact:true});
      await notice.waitFor();assert.equal(attempts,1);assert.equal(await prompt.count(),0);
      assert.match(await notice.innerText(),/暂时无法读取头像策略/);
      assert.equal(await page.locator(".login-shell").count(),0);
      assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1),true);
      const retry=notice.getByRole("button",{name:"重试读取头像策略"});assert.ok((await retry.boundingBox()).height>=44);
      await page.locator('[data-action="theme"]').click();assert.equal(attempts,1,"render does not silently retry");
      await page.screenshot({path:path.join(__dirname,"test-screenshots","avatar-policy-unknown-"+failure+"-"+width+".png"),animations:"disabled"});
      await retry.click();await prompt.waitFor();await notice.waitFor({state:"detached"});
      assert.equal(attempts,2);assert.equal(await prompt.locator('[data-action="close-modal"]').count(),0);
      assert.equal(await page.locator(".login-shell").count(),0);
    }finally{await context.close();}
  }
});

test("log page-only keyword filter is explicit and retains date pagination at three widths",async()=>{
  for(const [admin,key,path] of [[true,"connections","/api/admin/audit_conn/list"],[false,"myconnections","/api/admin/my/audit_conn/list"]]){
    for(const [width,height] of [[320,720],[390,844],[1440,900]]){
      const queries=[];let empty=false;
      const {context,page}=await pageForViewport(width,height,admin,async page=>{
        await page.route(url=>url.pathname===path,route=>{
          const q=new URL(route.request().url()).searchParams;queries.push(q);
          const list=empty?[]:q.get("page")==="2"?[{id:43,peer_id:"not-present-on-first-page"}]:[
            {id:41,peer_id:"alpha-workstation"},{id:42,peer_id:"beta-workstation"}
          ];
          return route.fulfill({json:{code:0,data:{list,total:empty?0:121}}});
        });
      });
      try{
        if(width<600)await page.locator('button[data-action="mobile-open"]').click();
        await page.locator('nav.side-scroll button[data-view="'+key+'"]').click();
        const form=page.locator('[data-log-date-form]');
        await form.waitFor({state:"visible"});
        await page.getByText("共 121 项",{exact:true}).first().waitFor();
        const from=form.locator('[name="from_date"]'),to=form.locator('[name="to_date"]');
        await from.fill("2026-12-15");await to.fill("2026-12-17");
        const load=async(control)=>{
          const response=page.waitForResponse(r=>new URL(r.url()).pathname===path);
          await control.click();await response;
          await page.waitForFunction(()=>!document.querySelector('.loading-table'));
        };
        await load(form.getByRole("button",{name:"应用日期",exact:true}));
        const n=queries.length,search=page.getByRole("textbox",{name:"筛选本页内容",exact:true});
        await search.fill("alpha-workstation");
        await page.getByText("本页匹配 1 / 2 项 · 日期范围共 121 项",{exact:true}).waitFor();
        assert.equal(queries.length,n);
        await search.fill("not-present");
        await page.getByText("本页匹配 0 / 2 项 · 日期范围共 121 项",{exact:true}).waitFor();
        await page.getByRole("heading",{name:"本页无匹配记录"}).waitFor();
        assert.equal(queries.length,n);
        const geometry=await page.evaluate(()=>({viewport:innerWidth,doc:document.documentElement.scrollWidth,meta:document.querySelector('.toolbar-meta').getBoundingClientRect().right}));
        assert.ok(geometry.doc<=geometry.viewport+2&&geometry.meta<=geometry.viewport+2,JSON.stringify(geometry));
        await captureManagementScreenshot(page,"log-page-filter-empty-"+key+"-"+width+".png");
        await load(page.getByRole("button",{name:"第 2 页",exact:true}));
        await page.getByText("本页匹配 1 / 1 项 · 日期范围共 121 项",{exact:true}).waitFor();
        const last=queries.at(-1);
        assert.equal(last.get("page"),"2");assert.equal(last.get("from_date"),"2026-12-15");assert.equal(last.get("to_date"),"2026-12-17");
        await search.fill("");empty=true;
        await load(form.getByRole("button",{name:"应用日期",exact:true}));
        await page.getByRole("heading",{name:"暂无记录",exact:true}).waitFor();
        assert.equal(await page.getByText("可调整日期范围或清除筛选条件后重新查询。",{exact:true}).count(),1);
        assert.equal(await page.getByText("请调整筛选条件或创建新的记录。",{exact:true}).count(),0);
      }finally{await context.close();}
    }
  }
});
test("settings log cursor pages reach same-day overflow without clipping at three widths",async()=>{
  const history=Array.from({length:18},(_,i)=>({id:18-i,setting_key:"cursor_history_"+(18-i),storage:"application",enabled:true,changed_at:"2026-12-15 12:00:00"}));
  const failed=Array.from({length:33},(_,i)=>({id:33-i,status:"failed",attempts:1,last_error:"synthetic",created_at:"2026-12-15 12:00:00"}));
  for(const [width,height] of [[320,720],[390,844],[1440,900]]){
    const calls=[];const historyPath="/api/admin/settings/history",outboxPath="/api/admin/settings/outbox";
    const {context,page}=await pageForViewport(width,height,true,async page=>{
      await page.route(url=>[historyPath,outboxPath].includes(url.pathname),route=>{
        const url=new URL(route.request().url()),q=url.searchParams;calls.push({path:url.pathname,q});
        const rows=q.get("from_date")!=="2026-12-15"?[]:url.pathname===historyPath?history:q.get("category")==="push"?failed:failed.slice(0,2);
        const limit=Number(q.get("page_size")||q.get("limit")||30),before=q.get("before_id");
        const suffix=before?rows.filter(x=>x.id<Number(before)):rows;
        const list=suffix.slice(0,limit),has_more=suffix.length>limit;
        return route.fulfill({json:{code:0,data:{list,total:rows.length,has_more,next_before_id:has_more?String(list.at(-1).id):""}}});
      });
    });
    try{
      if(width<600)await page.locator('button[data-action="mobile-open"]').click();
      await page.locator('nav.side-scroll button[data-view="settings"]').click();
      await page.locator('[data-action="settings-tab"][data-tab="overview"]').click();
      const latest=path=>calls.filter(c=>c.path===path).at(-1).q;
      const apply=async(key,path)=>{
        const form=page.locator('[data-log-date-form][data-log-key="'+key+'"]');
        await form.locator('[name="from_date"]').fill("2026-12-15");await form.locator('[name="to_date"]').fill("2026-12-15");
        const response=page.waitForResponse(r=>{const u=new URL(r.url());return u.pathname===path&&u.searchParams.get("from_date")==="2026-12-15";});
        await form.getByRole("button",{name:"应用日期",exact:true}).click();await response;
        await page.locator('[data-action="settings-log-page"][data-key="'+key+'"][data-direction="next"]').waitFor();
      };
      await apply("settings",historyPath);await apply("settingsOutbox",outboxPath);
      await page.getByText(/日期范围共 18 条 · 第 1 批，本批显示 15 条/).waitFor();
      await page.getByText(/日期范围共 33 条 · 第 1 批，本批显示 30 条/).waitFor();
      assert.equal(latest(historyPath).get("page_size"),"15");assert.equal(latest(outboxPath).get("page_size"),"30");
      const click=async(key,dir,path,before)=>{
        const resp=page.waitForResponse(r=>{const u=new URL(r.url());return u.pathname===path&&u.searchParams.get("before_id")===before;});
        await page.locator('[data-action="settings-log-page"][data-key="'+key+'"][data-direction="'+dir+'"]').click();await resp;
      };
      await click("settings","next",historyPath,"4");
      const hNote=page.getByText(/日期范围共 18 条 · 第 2 批，本批显示 3 条/);await hNote.waitFor();
      await page.getByText("cursor_history_3",{exact:true}).waitFor();assert.equal(await page.getByText("cursor_history_18",{exact:true}).count(),0);
      assert.equal(latest(outboxPath).has("before_id"),false);
      const hNext=page.locator('[data-action="settings-log-page"][data-key="settings"][data-direction="next"]');assert.equal(await hNext.isDisabled(),true);
      await hNote.scrollIntoViewIfNeeded();await captureManagementScreenshot(page,"settings-history-cursor-last-"+width+".png");
      await click("settingsOutbox","next",outboxPath,"4");
      const oNote=page.getByText(/日期范围共 33 条 · 第 2 批，本批显示 3 条/);await oNote.waitFor();
      await page.getByText("事件 #3",{exact:true}).waitFor();assert.equal(await page.getByText("事件 #33",{exact:true}).count(),0);
      assert.equal(latest(historyPath).get("before_id"),"4");
      for(const path of [historyPath,outboxPath]){assert.equal(latest(path).get("from_date"),"2026-12-15");assert.equal(latest(path).get("to_date"),"2026-12-15");}
      const geom=await page.evaluate(()=>({view:innerWidth,doc:document.documentElement.scrollWidth,controls:[...document.querySelectorAll('[data-action="settings-log-page"]')].map(x=>x.getBoundingClientRect().right)}));assert.ok(geom.doc<=geom.view+2&&geom.controls.every(x=>x<=geom.view+2),JSON.stringify(geom));
      await oNote.scrollIntoViewIfNeeded();await captureManagementScreenshot(page,"settings-outbox-cursor-last-"+width+".png");
      const categoryResponse=page.waitForResponse(r=>{const u=new URL(r.url());return u.pathname===outboxPath&&u.searchParams.get("category")==="notification";});
      await page.locator('[data-action="settings-outbox-category"][data-category="notification"]').click();await categoryResponse;
      await page.getByText(/日期范围共 2 条 · 第 1 批，本批显示 2 条/).waitFor();assert.equal(latest(outboxPath).has("before_id"),false);
    }finally{await context.close();}
  }
});
const keyboardRoutes=[
 {page:"notifications",path:"/api/admin/notification/list",row:{id:14,event_type:"audit.file",recipient:"keyboard-fixture@example.test",status:"sent"},text:"keyboard-fixture@example.test"},
 {page:"push",path:"/api/admin/push/history",row:{id:14,title:"Keyboard fake push",status:"sent"},text:"Keyboard fake push"},
 {page:"clientBuilder",path:"/api/admin/client_builder/tasks",row:{id:14,platform:"windows-x64",version:"1.5.3",status:"ready"},text:"任务 #14"}
];
for(const spec of keyboardRoutes)test("isolated history keyboard focus "+spec.page,async()=>{
 const negative=[];
 const {page,context}=await pageForViewport(1024,800,true,async p=>{
  await p.route("**/*",async rt=>{
   const req=rt.request(),u=new URL(req.url());
   if(u.origin!==baseUrl){negative.push("outside");return rt.abort();}
   if(req.method()!=="GET"){ if(u.pathname.match(/\/api\/admin\/(notification|push|client_builder)/))negative.push("mutation");return rt.abort();}
   if(u.pathname!==spec.path)return rt.continue();
   if(u.searchParams.get("from_date")==="2026-12-03")return rt.fulfill({status:503,contentType:"application/json",body:JSON.stringify({error:"synthetic focus read error"})});
   return rt.fulfill({json:{code:0,data:{list:[spec.row],total:1}}});
  });
 });
 try{
  page.setDefaultTimeout(7000);
  await page.evaluate(a=>{location.hash="#/"+a;},spec.page);
  await page.getByText(spec.text).and(page.locator(":visible")).first().waitFor();
  const toolbar=page.locator('[data-log-key="'+spec.page+'"]');
  const start=toolbar.locator('[name="from_date"]'),end=toolbar.locator('[name="to_date"]');
  const apply=toolbar.getByRole("button",{name:"应用日期"});
  await start.fill("2026-12-03");await end.fill("2026-12-04");
  await apply.focus();
  assert(await apply.evaluate(b=>document.activeElement===b));
  await page.keyboard.press("Enter");
  await page.getByText(/synthetic focus read error/).and(page.locator(":visible")).first().waitFor();
  assert(await apply.evaluate(b=>document.activeElement===b),"keyboard submit must keep focus at the replaced date toolbar");
  await page.keyboard.press("Shift+Tab");
  assert(await end.evaluate(b=>document.activeElement===b));
  assert.deepEqual(negative,[]);
 }finally{await context.close();}
});

test("mobile navigation is out of the tab order when closed and returns focus",async()=>{
  for(const width of [320,390,768]){
    const {context,page}=await pageForViewport(width,850,false,async p=>{
      await p.route(url=>url.origin!==baseUrl,route=>route.abort());
    });
    try{
      const menu=page.getByRole("button",{name:"打开导航",exact:true});
      const nav=page.getByRole("navigation",{name:"导航",exact:true});
      assert.equal(await nav.count(),0,"the closed menu is neither visible nor accessibility-exposed");
      await page.keyboard.press("Tab");
      assert.equal(await menu.evaluate(e=>e===document.activeElement),true);
      assert.equal(await menu.getAttribute("aria-expanded"),"false");
      await menu.press("Enter");
      await nav.waitFor();
      const close=page.getByRole("button",{name:"关闭导航",exact:true});
      assert.equal(await close.evaluate(e=>e===document.activeElement),true);
      assert.equal(await page.locator(".workspace>.main").evaluate(e=>e.inert),true);
      await page.locator("#mobile-nav-toggle").evaluate(e=>e.focus());
      assert.equal(await close.evaluate(e=>e===document.activeElement),true,"background focus is inert while the drawer is open");
      const cdp=await context.newCDPSession(page);
      try{
        const {root:doc}=await cdp.send("DOM.getDocument");
        const {nodeId}=await cdp.send("DOM.querySelector",{nodeId:doc.nodeId,selector:"#mobile-nav-toggle"});
        const {nodes}=await cdp.send("Accessibility.getPartialAXTree",{nodeId,fetchRelatives:false});
        assert.equal(nodes[0]?.ignored,true,"the inert opener is excluded from the actual Chromium accessibility tree");
      }finally{await cdp.detach();}
      assert.equal(await page.locator("#mobile-nav-toggle").getAttribute("aria-expanded"),"true");
      for(let i=0;i<6;i++){
        await page.keyboard.press("Tab");
        assert.equal(await page.evaluate(()=>!!document.activeElement.closest("#console-sidebar")),true);
      }
      await page.keyboard.press("Escape");
      await menu.waitFor();
      assert.equal(await nav.count(),0);
      assert.equal(await menu.evaluate(e=>e===document.activeElement),true);
      await menu.press("Enter");
      await nav.getByRole("button",{name:"联系人",exact:true}).click();
      await page.getByRole("heading",{name:"联系人",exact:true}).waitFor();
      assert.equal(await nav.count(),0);
      assert.equal(await menu.evaluate(e=>e===document.activeElement),true);
      await menu.press("Enter");
      await close.press("Space");
      assert.equal(await menu.evaluate(e=>e===document.activeElement),true);
      assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1),true);
      if(width===390){
        await menu.press("Enter");
        await page.setViewportSize({width:1440,height:850});
        await page.waitForFunction(()=>!document.querySelector(".workspace>.main").inert);
        await nav.waitFor();
        assert.equal(await close.count(),0);
        await page.setViewportSize({width,height:850});
        await menu.waitFor();
        assert.equal(await nav.count(),0);
        assert.equal(await menu.getAttribute("aria-expanded"),"false");
      }
    }finally{await context.close();}
  }
});

test("mobile navigation restores menu focus on the loading and completed contact view",async()=>{
  const {context,page}=await pageForViewport(320,850,false,async p=>{
    await p.route(url=>url.origin!==baseUrl,route=>route.abort());
  });
  let release;
  const held=new Promise(resolve=>{release=resolve;});
  try{
    let requestStarted;
    const pending=new Promise(resolve=>{requestStarted=resolve;});
    let contactReads=0;
    await page.route("**/api/admin/contact/list",async route=>{
      contactReads++;requestStarted();await held;
      await route.fulfill({json:{code:0,data:{incoming:[],outgoing:[]}}});
    });
    const menu=page.getByRole("button",{name:"打开导航",exact:true});
    await menu.press("Enter");
    await page.evaluate(()=>{
      window.fixtureNavTransitions=[];
      document.addEventListener("focusin",event=>{
        if(event.target.id==="mobile-nav-toggle"){
          window.fixtureNavTransitions.push({
            loading:!!document.querySelector(".content .loading-table"),
            contacts:document.querySelector(".crumb-current")?.textContent==="联系人"
          });
        }
      });
    });
    await page.getByRole("navigation",{name:"导航",exact:true}).getByRole("button",{name:"联系人",exact:true}).tap();
    await pending;
    await page.getByText("加载中…",{exact:true}).first().waitFor();
    assert.equal(await menu.evaluate(e=>e===document.activeElement),true,"opener is focused during the real loading draw");
    assert.deepEqual(await page.evaluate(()=>window.fixtureNavTransitions),[{contacts:true,loading:true}],
      "do not hand focus to a transient contacts shell that is immediately replaced");
    release();
    await page.getByText("暂无联系人",{exact:true}).first().waitFor();
    assert.equal(await menu.evaluate(e=>e===document.activeElement),true,"async loaded page preserves the same visible opener");
    assert.equal(contactReads,1);
  }finally{release();await context.close();}
});

test("audit export never sends invalid dates or cursor and explains them inside drawer",async()=>{
  for(const [width,height] of [[320,740],[390,844],[1440,900]]){
    const queries=[];
    const {context,page}=await pageForViewport(width,height,true,async page=>{
      await page.route(url=>url.origin!==baseUrl,route=>route.abort());
      await page.route(url=>url.pathname==="/api/admin/audit/export",route=>{
        queries.push(Object.fromEntries(new URL(route.request().url()).searchParams));
        return route.fulfill({status:503,json:{code:101,message:"合成导出不可用"}});
      });
    });
    try{
      if(width<800)await page.locator('button[data-action="mobile-open"]').click();
      await page.locator('nav.side-scroll button[data-view="connections"]').click();
      await page.locator('[data-action="audit-export"]').click();
      const drawer=page.getByRole("dialog",{name:"筛选并导出审计记录"});
      const start=drawer.locator("#audit-filter-from_date"),end=drawer.locator("#audit-filter-to_date");
      const cursor=drawer.locator("#audit-filter-from_id");
      const submit=drawer.getByRole("button",{name:"下载 CSV",exact:true});
      const alert=drawer.getByRole("alert");
      await start.fill("2026-10-07");await end.fill("2026-10-06");
      await submit.press("Enter");
      await alert.filter({hasText:"开始日期不能晚于结束日期"}).waitFor({timeout:3000});
      assert.equal(await end.getAttribute("aria-invalid"),"true");
      assert.equal(await end.evaluate(e=>document.activeElement===e),true);
      assert.equal(await end.getAttribute("aria-describedby"),await alert.getAttribute("id"));
      assert.equal(await end.evaluate(e=>e.closest(".field").contains(document.getElementById(e.getAttribute("aria-describedby")))),true);
      assert.equal(await drawer.getByLabel("结束日期（含当日）",{exact:true}).count(),1);
      assert.deepEqual(queries,[]);
      await end.fill("2026-10-07");await cursor.fill("0");
      await submit.press("Enter");
      await alert.filter({hasText:"续页 ID 必须是有效的正整数记录编号"}).waitFor({timeout:3000});
      assert.equal(await end.getAttribute("aria-invalid"),null);
      assert.equal(await cursor.getAttribute("aria-invalid"),"true");
      assert.equal(await cursor.evaluate(e=>document.activeElement===e),true);
      assert.deepEqual(queries,[]);
      await cursor.fill("42");
      await drawer.getByLabel("连接事件",{exact:true}).selectOption("close");
      const sent=page.waitForResponse(r=>new URL(r.url()).pathname==="/api/admin/audit/export");
      await submit.press("Enter");await sent;
      assert.deepEqual(queries,[{kind:"audit_conn",from_date:"2026-10-07",to_date:"2026-10-07",action:"close",from_id:"42"}]);
      assert.equal(await cursor.getAttribute("aria-invalid"),null);
      assert.equal(await drawer.evaluate(e=>e.scrollWidth<=e.clientWidth+1),true);
    }finally{await context.close();}
  }
});
