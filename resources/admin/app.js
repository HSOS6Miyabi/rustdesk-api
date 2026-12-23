"use strict";
(() => {
  const root = document.getElementById("app");
  if (!root) return;

  const controlPermissionFields = [
    ["keyboard","键盘和鼠标"],["remote_printer","远程打印机"],
    ["clipboard","剪贴板"],["file","文件传输"],
    ["audio","音频"],["camera","摄像头"],
    ["terminal","远程终端"],["tunnel","TCP 隧道"],
    ["restart","远程重启"],["recording","会话录制"],
    ["block_input","禁止远程设备本地输入"],["remote_modify","修改远程设置"],
    ["privacy_mode","隐私模式"],["usb","USB 设备"]
  ].map(([name,label])=>[name,label,"permission_state"]);
  const permissionFieldNames=new Set(controlPermissionFields.map(field=>field[0]));
  const administratorPermissions = [
    ["users.view","查看用户"],["users.create","创建用户"],["users.delete","删除用户"],
    ["users.edit","编辑用户信息"],["users.edit_password","修改用户密码"],
    ["users.force_logout","结束账户会话"],["users.manage_2fa","管理双重认证"],
    ["devices.view","查看设备"],["devices.create","创建设备"],
    ["devices.edit_info","修改设备信息"],["devices.delete","删除设备"],["devices.transfer","转移设备所有者"],
    ["user_groups.view","查看用户分组"],["user_groups.edit","管理用户分组"],
    ["device_groups.view","查看设备组"],["device_groups.edit","管理设备组"],
    ["audits.view","查看连接和操作记录"],["audits.edit","管理审计记录"],
    ["strategies.view","查看设备策略"],["strategies.edit","管理设备策略"],
    ["control_roles.view","查看控制角色"],["control_roles.edit","管理控制角色"],

    ["address_books.view","查看地址簿"],["address_books.edit","管理地址簿"],
    ["api_tokens.view","查看 API 令牌"],["api_tokens.edit","管理 API 令牌"],
    ["smtp.view","查看 SMTP 设置"],["smtp.edit","修改 SMTP 设置"],
    ["notifications.view","查看邮件通知"],["notifications.edit","管理邮件通知"],
    ["relay_nodes.view","查看中继节点"],["relay_nodes.edit","管理中继节点"],
    ["access_rules.view","查看连接访问规则"],["access_rules.edit","管理连接访问规则"],
    ["device_deployment.view","查看设备部署"],["device_deployment.edit","管理设备部署"],
    ["sessions.view","查看活动连接"],["sessions.edit","结束活动连接"]
  ];
  const pagePrivileges = {
    users:{view:"users.view",create:"users.create",edit:"users.edit",delete:"users.delete"},
    devices:{view:"devices.view",create:"devices.create",edit:"devices.edit_info",delete:"devices.delete"},
    groups:{view:"user_groups.view",create:"user_groups.edit",edit:"user_groups.edit",delete:"user_groups.edit"},
    devicegroups:{view:"device_groups.view",create:"device_groups.edit",edit:"device_groups.edit",delete:"device_groups.edit"},
    connections:{view:"audits.view",edit:"audits.edit"},
    transfers:{view:"audits.view",edit:"audits.edit"},
    alarms:{view:"audits.view",edit:"audits.edit"},
    operations:{view:"audits.view"},
    loginlogs:{view:"audits.view",edit:"audits.edit"},
    policies:{view:"strategies.view",create:"strategies.edit",edit:"strategies.edit",delete:"strategies.edit"},
    policyAssignments:{view:"strategies.view",create:"strategies.edit",edit:"strategies.edit",delete:"strategies.edit"},
    userPolicyAssignments:{view:"strategies.view",create:"strategies.edit",edit:"strategies.edit",delete:"strategies.edit"},
    groupPolicyAssignments:{view:"strategies.view",create:"strategies.edit",edit:"strategies.edit",delete:"strategies.edit"},
    controlRoles:{view:"control_roles.view",create:"control_roles.edit",edit:"control_roles.edit",delete:"control_roles.edit"},
    controlAssignments:{view:"control_roles.view",create:"control_roles.edit",edit:"control_roles.edit",delete:"control_roles.edit"},
    relayNodes:{view:"relay_nodes.view",create:"relay_nodes.edit",edit:"relay_nodes.edit",delete:"relay_nodes.edit"},
    accessRules:{view:"access_rules.view",create:"access_rules.edit",edit:"access_rules.edit",delete:"access_rules.edit"},
    apiTokens:{view:"api_tokens.view",create:"api_tokens.edit",delete:"api_tokens.edit"},
    mail:{view:"smtp.view",edit:"smtp.edit"},
    notifications:{view:"notifications.view",edit:"notifications.edit"},
    deployed:{view:"device_deployment.view",edit:"device_deployment.edit"},
    activeSessions:{view:"sessions.view",edit:"sessions.edit"},
    disconnectHistory:{view:"sessions.view"},
    sessions:{view:"users.force_logout"},
  };
  const pages = {
    overview: {name:"概览",icon:"home",section:"工作空间"},
    devices: {name:"设备管理",icon:"monitor",section:"设备管理",endpoint:"peer",admin:true,search:"keyword",columns:[["id","设备 ID"],["alias","备注"],["hostname","主机名"],["os","系统"],["last_online_time","最后在线"],["last_online_ip","最近上线 IP"],["note","设备备注"]],fields:[["id","设备 ID","text",true],["alias","备注"],["hostname","主机名"],["username","操作系统用户"],["os","操作系统"],["group_id","设备组 ID","number"],["note","设备备注","textarea"]]},
    mydevices: {name:"我的设备",icon:"monitor",section:"工作空间",endpoint:"my/peer",noCreate:true,search:"keyword",columns:[["id","设备 ID"],["alias","备注"],["hostname","主机名"],["os","系统"],["last_online_time","最后在线"],["last_online_ip","最近上线 IP"],["note","设备备注"]],fields:[["alias","备注"],["note","设备备注","textarea"]]},
    shared: {name:"共享设备",icon:"share",section:"工作空间",columns:[["id","设备 ID"],["alias","备注"],["hostname","主机名"],["owner_username","设备所有者"],["sources","共享来源"],["last_online_time","最后在线"]]},
    contacts: {name:"联系人",icon:"users",section:"工作空间"},
    addressbooks: {name:"地址簿",icon:"book",section:"工作空间",endpoint:"address_book",search:"keyword",columns:[["id","设备 ID"],["alias","备注"],["hostname","主机名"],["username","登录账户"],["platform","平台"]],fields:[["id","设备 ID","text",true],["alias","备注"],["hostname","主机名"],["username","登录账户"],["password","连接密码","password"],["platform","平台"],["user_id","所有者 ID","number"],["collection_id","地址簿 ID","number"],["forceAlwaysRelay","强制使用中继","checkbox"]]},
    collections: {name:"地址簿分类",icon:"folder",section:"工作空间",endpoint:"address_book_collection",search:"keyword",columns:[["id","编号"],["name","分类名称"],["user_id","所有者 ID"],["created_at","创建时间"]],fields:[["name","名称","text",true],["user_id","所有者 ID","number",true]]},
    tags: {name:"设备标签",icon:"tag",section:"工作空间",endpoint:"tag",columns:[["id","编号"],["name","标签名称"],["color","颜色"],["collection_id","地址簿 ID"],["created_at","创建时间"]],fields:[["name","名称","text",true],["color","颜色","color",true],["user_id","所有者 ID","number"],["collection_id","地址簿 ID","number"]]},
    mygroups: {name:"我的群组",icon:"layers",section:"个人管理",endpoint:"my/group",search:"keyword",columns:[["id","编号"],["name","群组名称"],["type","分组类型"],["personal_role","我的角色"],["member_count","成员数"],["device_count","成员设备数"],["anchor_count","公共成员数"],["created_at","创建时间"]],fields:[["name","名称","text",true],["type","类型","group_type",true]]},
    groups: {name:"用户分组",icon:"layers",section:"成员管理",endpoint:"group",search:"keyword",admin:true,columns:[["id","编号"],["name","分组名称"],["type","分组类型"],["member_count","成员数"],["device_count","成员设备数"],["anchor_count","公共成员数"],["owner_user_id","创建者"],["created_at","创建时间"]],fields:[["name","名称","text",true],["type","类型","group_type",true]]},
    users: {name:"用户账户",icon:"users",section:"成员管理",endpoint:"user",admin:true,search:"keyword",columns:[["id","编号"],["username","用户名"],["nickname","真实姓名"],["email","邮箱"],["group_id","主要分组"],["device_count","设备数"],["is_admin","账户类型"],["status","状态"],["created_at","创建时间"]],fields:[["username","用户名","text",true],["password","初始密码","password",true],["nickname","真实姓名"],["email","邮箱","email"],["group_id","主要分组 ID","number",true],["is_admin","管理员","checkbox"],["status","账户状态","status"],["remark","备注","textarea"]]},
    deployed: {name:"设备部署记录",icon:"monitor",section:"设备管理",endpoint:"device_deployment",admin:true,readonly:true,columns:[["id","编号"],["device_id","设备 ID"],["owner_user_id","部署账户 ID"],["status","部署状态"],["created_at","部署时间"]]},
    devicegroups: {name:"设备分组",icon:"grid",section:"设备管理",endpoint:"device_group",search:"keyword",admin:true,columns:[["id","编号"],["name","名称"],["device_count","设备数"],["policy_name","安全策略"],["control_role_name","控制角色"],["created_at","创建时间"]],fields:[["name","名称","text",true]]},
    oauth: {name:"OIDC / SSO",icon:"key",section:"系统管理",endpoint:"oauth",admin:true,columns:[["id","编号"],["display_name","显示名称"],["op","认证标识"],["oauth_type","类型"],["issuer","颁发者"],["auto_group_ids","自动加入分组"],["auto_register","自动注册"],["pkce_enable","PKCE"],["created_at","创建时间"]],fields:[["display_name","登录按钮名称"],["op","认证标识"],["oauth_type","登录类型","oauth_type",true],["issuer","Issuer URL"],["scopes","Scopes"],["client_id","Client ID","text",true],["client_secret","Client Secret","password",true],["auto_register","允许自动注册","checkbox"],["auto_group_ids","自动加入的用户分组"],["pkce_enable","启用 PKCE","checkbox"],["pkce_method","PKCE 方法"]]},
    trash: {name:"地址簿回收站",icon:"book",section:"个人管理",endpoint:"my/address_book/trash",readonly:true,columns:[["id","设备 ID"],["alias","别名"],["hostname","主机名"],["collection_id","地址簿编号"],["deleted_at","删除时间"]]},
    myRules: {name:"我的地址簿共享规则",icon:"shield",section:"个人管理",endpoint:"my/address_book_collection_rule",columns:[["id","编号"],["collection_id","地址簿 ID"],["type","分享对象"],["to_id","对象 ID"],["rule","权限"]],fields:[["collection_id","地址簿 ID","number",true],["type","对象类型","rule_type",true],["to_id","对象 ID（所有用户填 0）","number",true],["rule","权限级别","rule",true]]},
    rules: {name:"地址簿共享权限",icon:"shield",section:"系统管理",endpoint:"address_book_collection_rule",admin:true,columns:[["id","编号"],["collection_id","地址簿 ID"],["type","对象类型"],["to_id","对象 ID"],["rule","权限级别"]],fields:[["collection_id","地址簿 ID","number",true],["type","对象类型","rule_type",true],["to_id","对象 ID","number",true],["rule","权限级别","rule",true],["user_id","所有者 ID","number"]]},
    server: {name:"服务器管理",icon:"network",section:"服务器管理",admin:true},
    settings: {name:"设置中心",icon:"settings",section:"系统管理",admin:true},
    myconnections: {name:"我的连接记录",icon:"link",section:"我的审计记录",endpoint:"my/audit_conn",readonly:true,columns:[["id","编号"],["direction","方向"],["from_peer","连接方设备 ID"],["from_device_name","连接方设备"],["from_account","连接方账户"],["from_name","设备登录用户名"],["peer_id","被连接设备 ID"],["to_device_name","被连接设备"],["to_account","被连接方账户"],["ip","来源 IP"],["primary_auth","认证方式"],["two_factor","双重认证"],["conn_audit_ref","连接关联标识"],["note","连接备注"],["created_at","时间"]]},
    mytransfers: {name:"我的文件传输",icon:"file",section:"我的审计记录",endpoint:"my/audit_file",readonly:true,columns:[["id","编号"],["direction","方向"],["from_peer","连接方设备 ID"],["from_account","连接方账户"],["peer_id","被连接设备 ID"],["to_account","被连接方账户"],["conn_id","连接编号"],["path","文件路径"],["ip","来源 IP"],["created_at","时间"]]},
    myalarms: {name:"我的安全告警",icon:"shield",section:"我的审计记录",endpoint:"my/audit_alarm",readonly:true,columns:[["id","编号"],["typ","告警类别"],["peer_id","设备 ID"],["conn_id","连接编号"],["info","告警详情"],["created_at","时间"]]},
    alarms: {name:"安全告警",icon:"shield",section:"审计管理",endpoint:"audit_alarm",admin:true,readonly:true,columns:[["id","编号"],["typ","告警类别"],["peer_id","设备 ID"],["from_user_id","发起方用户 ID"],["to_user_id","接收方用户 ID"],["conn_id","连接编号"],["source_ip","来源 IP"],["info","告警详情"],["created_at","时间"]]},
    operations: {name:"管理操作记录",icon:"clock",section:"审计管理",endpoint:"audit_operation",admin:true,readonly:true,columns:[["id","编号"],["account","操作账户"],["method","请求方法"],["path","操作内容"],["client_ip","来源 IP"],["success","结果"],["created_at","时间"]]},
    policies: {name:"设备安全策略",icon:"shield",section:"设备管理",endpoint:"device_policy",admin:true,columns:[["id","编号"],["name","策略名称"],["id_whitelist","设备 ID 白名单"],["ip_whitelist","IP 白名单"],["enable_webrtc","启用 WebRTC"],["trust_duration_days","可信设备有效期（天）"],["status","策略状态"]],fields:[["name","策略名称","text",true],["status","策略状态","status"],["id_whitelist","设备 ID 白名单","textarea"],["ip_whitelist","IP 白名单（单个地址或 CIDR）","textarea"],["enable_webrtc","允许 WebRTC 连接","checkbox"],["trust_duration_days","可信设备有效期（天）","trusted_days"],
      ["access_mode","允许的远程连接方式","policy_access"],
      ["enable_keyboard","允许远程键盘和鼠标","policy_bool"],
      ["enable_clipboard","允许远程剪贴板","policy_bool"],
      ["enable_file_transfer","允许远程文件传输","policy_bool"],
      ["approval_mode","远程连接确认方式","policy_approve"]]},
    policyAssignments: {name:"设备策略分配",icon:"grid",section:"设备管理",endpoint:"device_policy/assignment",admin:true,columns:[["id","编号"],["device_id","设备 ID"],["policy_id","安全策略编号"],["created_at","创建时间"]],fields:[["device_id","设备 ID","text",true],["policy_id","安全策略编号","number",true]]},
    userPolicyAssignments: {name:"用户策略分配",icon:"users",section:"设备管理",endpoint:"device_policy/user_assignment",admin:true,columns:[["id","编号"],["user_id","用户 ID"],["policy_id","策略编号"]],fields:[["user_id","用户 ID","number",true],["policy_id","策略编号","number",true]]},
    groupPolicyAssignments: {name:"设备组策略分配",icon:"grid",section:"设备管理",endpoint:"device_policy/group_assignment",admin:true,columns:[["id","编号"],["group_id","设备组 ID"],["policy_id","策略编号"],["created_at","创建时间"]],fields:[["group_id","设备组 ID","number",true],["policy_id","策略编号","number",true]]},
    retention: {name:"日志保留设置",icon:"settings",section:"审计管理",admin:true},
    myloginlogs: {name:"我的登录记录",icon:"clock",section:"我的审计记录",endpoint:"my/login_log",readonly:true,columns:[["id","编号"],["client","客户端"],["ip","IP 地址"],["platform","平台"],["created_at","时间"]]},
    loginlogs: {name:"登录记录",icon:"clock",section:"审计管理",endpoint:"login_log",admin:true,readonly:true,columns:[["id","编号"],["user_id","用户 ID"],["client","客户端"],["ip","IP 地址"],["platform","平台"],["created_at","时间"]]},
    connections: {name:"全部连接记录",icon:"link",section:"审计管理",endpoint:"audit_conn",admin:true,readonly:true,columns:[["id","编号"],["direction","方向"],["from_peer","连接方设备 ID"],["from_device_name","连接方设备"],["from_account","连接方账户"],["from_name","设备登录用户名"],["peer_id","被连接设备 ID"],["to_device_name","被连接设备"],["to_account","被连接方账户"],["ip","来源 IP"],["primary_auth","认证方式"],["two_factor","双重认证"],["conn_audit_ref","连接关联标识"],["note","连接备注"],["created_at","时间"]]},
    transfers: {name:"全部文件传输",icon:"file",section:"审计管理",endpoint:"audit_file",admin:true,readonly:true,columns:[["id","编号"],["direction","方向"],["from_peer","连接方设备 ID"],["from_account","连接方账户"],["peer_id","被连接设备 ID"],["to_account","被连接方账户"],["conn_id","连接编号"],["path","文件路径"],["ip","来源 IP"],["created_at","时间"]]},
    invitations: {name:"成员邮件邀请",icon:"users",section:"成员管理",endpoint:"invite",admin:true,columns:[["id","编号"],["email","收件邮箱"],["group_id","用户组 ID"],["expires_at","有效期截止"],["accepted_at","接受时间"],["revoked_at","撤销时间"]],fields:[["email","成员邮箱","email",true],["group_id","加入的用户组 ID（默认 1）","number"],["expires_in_days","有效天数（默认 7）","number"]]},
    relayNodes: {name:"中继节点管理",icon:"network",section:"系统管理",endpoint:"relay",admin:true,
      columns:[["id","编号"],["name","节点名称"],["address","中继服务器地址"],["subnets","优先使用的网络范围"],["countries","优先使用的国家代码"],["priority","优先级"],["enabled","是否启用"]],
      fields:[["name","节点名称","text",true],["address","中继服务器地址","text",true],
        ["subnets","优先使用的 IP 网络（每行一个 CIDR）","textarea"],["countries","优先使用的国家代码（例如 JP,US）","textarea"],["priority","优先级（越小越高）","number"],
        ["enabled","是否启用","checkbox"]]},
    accessRules: {name:"连接访问规则",icon:"shield",section:"设备管理",endpoint:"access_rule",admin:true,
      columns:[["id","编号"],["name","规则名称"],["source_type","访问方类型"],["source_id","访问方编号"],["target_type","目标类型"],["target_id","目标编号"],["effect","访问结果"],["enabled","是否启用"]],
      fields:[["name","规则名称","text",true],
        ["source_type","允许访问的用户范围","access_source",true],["source_id","来源用户或用户组编号（所有用户填写 0）","number"],
        ["target_type","目标设备范围","access_target",true],["target_id","目标设备 ID 或用户/设备组编号（所有设备留空）"],
        ["effect","匹配时的操作","access_effect",true],["enabled","启用此规则","checkbox"]]},
    adminRoles: {name:"管理员角色",icon:"shield",section:"成员管理",endpoint:"admin_role",admin:true,
      columns:[["id","编号"],["name","角色名称"],["scope_type","管理范围"],["scope_id","范围编号"],["permissions","允许的操作"],["enabled","是否启用"]],
      fields:[["name","角色名称","text",true],["permissions","管理权限","admin_permissions",true],
        ["scope_type","权限适用范围","admin_scope",true],["scope_id","指定用户或群组编号（全局填 0）","number"],
        ["enabled","启用此角色","checkbox"]]},
    adminRoleAssignments: {name:"管理员角色分配",icon:"users",section:"成员管理",endpoint:"admin_role_assignment",admin:true,
      columns:[["id","编号"],["user_id","成员用户 ID"],["role_id","管理员角色 ID"]],
      fields:[["user_id","成员用户 ID","number",true],["role_id","管理员角色 ID","number",true]]},
    controlRoles: {name:"远程控制角色",icon:"shield",section:"设备管理",endpoint:"control_role",admin:true,
      columns:[["id","编号"],["name","角色名称"],["keyboard","键盘和鼠标"],["clipboard","剪贴板"],["file","文件传输"],["terminal","远程终端"],["remote_modify","修改远程设置"]],
      fields:[["name","角色名称","text",true],...controlPermissionFields]},
    controlAssignments: {name:"远程控制角色分配",icon:"grid",section:"设备管理",endpoint:"control_assignment",admin:true,
      columns:[["id","编号"],["target_type","分配范围"],["target_id","设备或账户编号"],["role_id","控制角色编号"]],
      fields:[["target_type","分配范围","control_target",true],["target_id","设备 ID 或用户/设备组编号","text",true],
        ["role_id","控制角色编号","number",true]]},
    mail: {name:"SMTP 邮件服务",icon:"file",section:"系统管理",admin:true},
    clientBuilder: {name:"客户端安装包构建",icon:"package",section:"系统管理",admin:true},
    notifications: {name:"邮件事件通知",icon:"bell",section:"系统管理",endpoint:"notification",admin:true,readonly:true,columns:[["id","编号"],["event_type","事件类型"],["recipient","收件邮箱"],["status","发送状态"],["attempts","尝试次数"],["sent_at","发送时间"],["last_error","最近一次错误"]]},
    apiTokens: {name:"API 管理令牌",icon:"key",section:"系统管理",admin:true,endpoint:"api_token",columns:[["id","编号"],["name","用途"],["prefix","令牌前缀"],["user_id","所属账户 ID"],["permissions","允许的操作"],["expires_at","过期时间"],["revoked_at","撤销时间"],["last_used_at","最近使用"]],fields:[["name","令牌名称","text",true],["user_id","所属账户 ID（留空为自己）","number"],["permissions","允许的操作（以逗号分隔，例如 devices.read）","text"],["expires_in_days","有效天数（0 表示长期有效）","number"]]},
    activeSessions: {name:"活动远程连接",icon:"link",section:"设备管理",admin:true,readonly:true,endpoint:"session",columns:[["device_id","被连接设备 ID"],["to_device_name","被连接设备名称"],["to_account","被连接设备所有者"],["from_peer","连接方设备 ID"],["from_device_name","连接方设备名称"],["from_account","连接方设备所有者"],["from_name","连接方系统用户"],["ip","连接 IP"],["conn_id","连接编号"],["last_seen_at","最后一次心跳"]]},
    disconnectHistory: {name:"结束连接记录",icon:"clock",section:"设备管理",admin:true,readonly:true,endpoint:"session/disconnect",columns:[["device_id","设备 ID"],["conn_id","连接编号"],["status","处理状态"],["requested_by","操作账户 ID"],["created_at","请求时间"],["delivered_at","通知时间"],["completed_at","结束时间"]]},
    sessions: {name:"全部登录会话",icon:"lock",section:"系统管理",endpoint:"user_token",admin:true,noCreate:true,columns:[["id","会话编号"],["username","登录账户"],["device_id","设备 ID"],["device_uuid","终端标识"],["login_ip","登录 IP"],["client","客户端"],["platform","系统"],["created_at","登录时间"],["expired_at","有效期截止"],["active","状态"],["current","当前会话"]]},
    mysessions: {name:"我的登录会话",icon:"lock",section:"个人管理",endpoint:"my/user_token",readonly:true,columns:[["id","会话编号"],["device_id","设备 ID"],["device_uuid","终端标识"],["login_ip","登录 IP"],["client","客户端"],["platform","系统"],["created_at","登录时间"],["expired_at","有效期截止"],["active","状态"],["current","当前会话"]]},
    myactiveSessions: {name:"我的活动远程连接",icon:"link",section:"我的审计记录",endpoint:"my/session",readonly:true,columns:[["device_id","被连接设备 ID"],["to_device_name","被连接设备名称"],["to_account","被连接设备所有者"],["from_peer","连接方设备 ID"],["from_device_name","连接方设备名称"],["from_account","连接方设备所有者"],["from_name","连接方系统用户"],["ip","连接 IP"],["conn_id","连接编号"],["last_seen_at","最近活动时间"]]},
    myDisconnectHistory: {name:"我的结束连接记录",icon:"clock",section:"我的审计记录",endpoint:"my/session/disconnect",readonly:true,columns:[["device_id","设备 ID"],["conn_id","连接编号"],["status","处理状态"],["created_at","请求时间"],["delivered_at","通知时间"],["completed_at","结束时间"]]},
    push: {name:"消息推送",icon:"bell",section:"账户"},
    profile: {name:"个人设置",icon:"settings",section:"账户"}
  };
  const drawings = {
    home:'<path d="M3 10 12 3l9 7v11h-6v-7H9v7H3z"/>',
    monitor:'<rect x="3" y="4" width="18" height="14" rx="2"/><path d="M8 22h8m-4-4v4"/>',
    users:'<circle cx="9" cy="7" r="4"/><path d="M2 21v-2a5 5 0 0 1 5-5h4a5 5 0 0 1 5 5v2m0-16a4 4 0 0 1 0 8m6 8v-2a5 5 0 0 0-3-4.5"/>',
    share:'<circle cx="18" cy="5" r="3"/><circle cx="6" cy="12" r="3"/><circle cx="18" cy="19" r="3"/><path d="m8.7 13.4 6.6 4.2M15.3 6.5l-6.6 4.1"/>',
    book:'<path d="M4 19.5A2.5 2.5 0 0 1 6.5 17H20M6.5 2H20v20H6.5A2.5 2.5 0 0 1 4 19.5v-15A2.5 2.5 0 0 1 6.5 2z"/>',
    folder:'<path d="M3 7a2 2 0 0 1 2-2h5l2 2h7a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/>',
    tag:'<path d="M20.6 13.4 13.4 20.6a2 2 0 0 1-2.8 0L2 12V2h10l8.6 8.6a2 2 0 0 1 0 2.8z"/><circle cx="7" cy="7" r="1"/>',
    layers:'<path d="m12 2 10 5-10 5L2 7zm-10 10 10 5 10-5M2 17l10 5 10-5"/>',
    grid:'<rect x="3" y="3" width="7" height="7" rx="1"/><rect x="14" y="3" width="7" height="7" rx="1"/><rect x="3" y="14" width="7" height="7" rx="1"/><rect x="14" y="14" width="7" height="7" rx="1"/>',
    shield:'<path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/><path d="m9 12 2 2 4-4"/>',
    key:'<circle cx="7.5" cy="15.5" r="5.5"/><path d="m21 2-9.6 9.6M16 4l4 4m-2 2 3 3"/>',
    clock:'<circle cx="12" cy="12" r="9"/><path d="M12 6v6l4 2"/>',
    link:'<path d="M10 13a5 5 0 0 0 7.1 0l3-3A5 5 0 0 0 13 2.9l-1.7 1.7M14 11a5 5 0 0 0-7.1 0l-3 3A5 5 0 0 0 11 21.1l1.7-1.7"/>',
    file:'<path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><path d="M14 2v6h6M8 13h8m-8 4h8"/>',
    lock:'<rect x="4" y="11" width="16" height="11" rx="2"/><path d="M8 11V7a4 4 0 0 1 8 0v4"/>',
    terminal:'<rect x="2" y="3" width="20" height="18" rx="2"/><path d="m6 8 4 4-4 4m7 4h5"/>',
    settings:'<circle cx="12" cy="12" r="3"/><path d="M20 12a8 8 0 0 0-.2-1.9l2-1.5-2-3.4-2.4 1a9 9 0 0 0-3.4-2V2h-4v2.2a9 9 0 0 0-3.4 2l-2.4-1-2 3.4 2 1.5a8 8 0 0 0 0 3.8l-2 1.5 2 3.4 2.4-1a9 9 0 0 0 3.4 2V22h4v-2.2a9 9 0 0 0 3.4-2l2.4 1 2-3.4-2-1.5A8 8 0 0 0 20 12z"/>',
    search:'<circle cx="11" cy="11" r="7"/><path d="m20 20-4-4"/>',
    plus:'<path d="M12 5v14M5 12h14"/>',
    refresh:'<path d="M20 7v5h-5M4 17v-5h5"/><path d="M5 9a8 8 0 0 1 13-3l2 3M4 15l2 3a8 8 0 0 0 13-3"/>',
    menu:'<path d="M4 6h16M4 12h16M4 18h16"/>',
    check:'<path d="m5 12 4 4L19 6"/>',
    alert:'<circle cx="12" cy="12" r="9"/><path d="M12 7v6m0 4h.01"/>',
    close:'<path d="M5 5l14 14M19 5 5 19"/>',
    sun:'<circle cx="12" cy="12" r="4"/><path d="M12 2v2m0 16v2M2 12h2m16 0h2M5 5l1.5 1.5M18 18l1.5 1.5M5 19l1.5-1.5M18 6l1.5-1.5"/>',
    moon:'<path d="M20 15.4A8 8 0 0 1 8.6 4a8.5 8.5 0 1 0 11.4 11.4z"/>',
    logout:'<path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4M16 17l5-5-5-5m5 5H9"/>',
    arrow:'<path d="M5 12h14m-7-7 7 7-7 7"/>',
    directionOut:'<path d="M5 19 19 5M10 5h9v9"/>',
    directionIn:'<path d="M19 5 5 19M14 19H5v-9"/>',
    directionBoth:'<path d="m7 7-4 4 4 4m-4-4h18M17 3l4 4-4 4M21 7H3"/>',
    info:'<circle cx="12" cy="12" r="10"/><path d="M12 11v6m0-10h.01"/>',
    chevron:'<path d="m6 9 6 6 6-6"/>'
  };
  function icon(name,size=20) { return '<svg width="'+size+'" height="'+size+'" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">'+(drawings[name]||drawings.info)+'</svg>'; }
  function esc(v) {return String(v===undefined||v===null?"":v).replace(/[&<>"']/g,c=>({"&":"&amp;","<":"&lt;",">":"&gt;",'"':"&quot;","'":"&#39;"}[c]));}
  function txt(v) {return v===null||v===undefined||v===""?"—":Array.isArray(v)?v.join(", "):typeof v==="object"?JSON.stringify(v):String(v);}
  function date(v) {if(!v)return "—";if(typeof v==="number"||/^[0-9]{10,13}$/.test(String(v))){const n=Number(v);return new Date(n<1e12?n*1000:n).toLocaleString("zh-CN",{hour12:false});}return esc(txt(v));}
  const dateTimeFields=new Set(["sent_at","created_at","updated_at","last_online_time","expire","expired_at","expires_at","revoked_at","last_used_at","last_seen_at","delivered_at","completed_at","deleted_at","accepted_at"]);
  function dateTime(v){
    const display=date(v);
    const parts=String(display).match(/^(\d{4}[-/]\d{1,2}[-/]\d{1,2})[\s,T]+(\d{1,2}:\d{2}(?::\d{2})?)/);
    if(!parts)return display;
    return '<span class="date-time-stack"><span class="date-time-day">'+esc(parts[1])+'</span><span class="date-time-clock">'+esc(parts[2])+'</span></span>';
  }
  const geoIPFields=new Set(["ip","login_ip","client_ip","source_ip","last_online_ip","remote_ip","public_ip","private_ip","device_ip"]);
  const deviceReferenceFields=new Set(["device_id","peer_id","from_peer","to_peer"]);
  const loginSessionPages=new Set(["sessions","mysessions"]);
  const deviceNamePairs={from_peer:"from_device_name",peer_id:"to_device_name",device_id:"to_device_name",to_peer:"to_device_name"};
  function storedPreferences(key){
    try{
      const saved=JSON.parse(localStorage.getItem(key)||"{}");
      return saved&&typeof saved==="object"&&!Array.isArray(saved)?saved:{};
    }catch{return {};}
  }
  function registeredDevice(id,row={},key=""){
    const value=String(id??"").trim();
    if(!value)return false;
    if(Object.prototype.hasOwnProperty.call(state.deviceNames,value))return true;
    return key==="id"&&["devices","mydevices","shared"].includes(state.page)&&String(row.id)===value;
  }
  function clientDescription(id){
    return /^(?:web|webadmin|webclient|windows[-_](?:chrome|edge|firefox)|.*(?:chrome|firefox|safari|browser))$/i.test(id)?"浏览器客户端":"未登记的设备标识";
  }
  function deviceName(row,id,nameKey=""){
    const direct=[nameKey&&row?.[nameKey],row?.alias,row?.hostname,state.deviceNames[id]];
    if(loginSessionPages.has(state.page)&&!registeredDevice(id,row))return clientDescription(id);
    for(const value of direct){
      const name=String(value??"").trim();
      if(name&&name!==id&&name!=="—")return name;
    }
    return registeredDevice(id,row,"id")?"未设置设备名称":clientDescription(id);
  }
  function deviceReference(row,key,id,nameKey=""){
    const value=String(id??"").trim();
    if(!value)return "—";
    const alias=String(row?.alias||"").trim(),hostname=String(row?.hostname||"").trim();
    const deviceList=key==="id"&&deviceRowPages.has(state.page);
    const name=deviceList&&alias&&hostname&&alias!==hostname&&hostname!==value?
      alias+"（"+hostname+"）":deviceName(row,value,nameKey);
    if(registeredDevice(value,row,key))return entityLink("device",value,name,true,value);
    return '<span class="device-reference" title="此标识未关联已登记的设备，无法查看设备在线状态或详情">'+
      '<span class="device-reference-name">'+esc(name)+'</span><span class="device-reference-id">'+esc(value)+'</span></span>';
  }
  const deviceRowPages=new Set(["devices","mydevices","shared","addressbooks","trash"]);
  function deviceStatusDot(id){
    const key=String(id??"").trim();
    if(!key)return "";
    const active=state.devicePresence[key];
    const appearance=active===true?"online":active===false?"offline":"unknown";
    const label=active===true?"在线":active===false?"离线":"状态暂不可用";
    return '<span class="device-status-dot '+appearance+'" role="img" aria-label="'+label+'" title="'+label+'"></span>';
  }
  function collectDeviceIDs(raw,out,deviceRows=false){
    if(Array.isArray(raw)){
      for(const item of raw)collectDeviceIDs(item,out,deviceRows);
      return;
    }
    if(!raw||typeof raw!=="object")return;
    for(const [key,value] of Object.entries(raw)){
      if(typeof value==="string"&&(deviceReferenceFields.has(key)||(deviceRows&&key==="id"))){
        const deviceID=value.trim();
        if(deviceID&&deviceID.length<=253)out.add(deviceID);
      }else if(key==="id_whitelist"&&typeof value==="string"){
        for(const id of value.split(/[,;\s]+/).filter(Boolean).slice(0,256))if(id.length<=253)out.add(id);
      }else if(key==="target_id"&&raw.target_type==="device"&&typeof value==="string"&&value)out.add(value);
      else if(value&&typeof value==="object"){
        collectDeviceIDs(value,out,deviceRows);
      }
    }
  }
  function findDisplayIP(value){
    const raw=String(value||"").trim();
    if(/^(?:\d{1,3}\.){3}\d{1,3}$/.test(raw)||/^[a-fA-F0-9:]+:[a-fA-F0-9:]+$/.test(raw))return raw;
    const bracket=raw.match(/\[([a-fA-F0-9:]+)\]/);
    if(bracket)return bracket[1];
    const ipv4=raw.match(/(?:^|[/:])((?:\d{1,3}\.){3}\d{1,3})(?::\d+)?(?:\/|$)/);
    return ipv4?ipv4[1]:"";
  }
  function geoIPText(ip){
    const name=String(state.geoLocations[ip]||"位置未知");
    return '<span class="ip-location" title="'+esc(name)+'" aria-label="IP 归属地：'+esc(name)+'">（'+esc(name)+'）</span>';
  }
  function showIP(value){
    const raw=String(value||"").trim();
    if(!raw)return "—";
    if(raw.includes("/")&&raw.match(/\/\d{1,3}$/))return esc(raw)+'<span class="ip-location">（IP 地址段）</span>';
    const ip=findDisplayIP(raw);
    if(!ip)return esc(raw);
    return esc(raw)+geoIPText(ip);
  }
  function showIPList(value){
    const raw=String(value||"").trim();
    if(!raw)return "—";
    return raw.split(/[,;\n\r]+/).map(part=>showIP(part)).join("<span>, </span>");
  }
  function showServerAddress(value){
    const raw=String(value||"").trim();
    const ip=findDisplayIP(raw);
    return esc(txt(value))+(ip?geoIPText(ip):"");
  }
  function collectGeoIP(raw,out){
    if(Array.isArray(raw)){for(const item of raw)collectGeoIP(item,out);return;}
    if(!raw||typeof raw!=="object")return;
    for(const [key,value] of Object.entries(raw)){
      if(geoIPFields.has(key) && typeof value==="string"){
        const ip=findDisplayIP(value);
        if(ip)out.add(ip);
      }else if(key==="ip_whitelist"&&typeof value==="string"){
        for(const part of value.split(/[,;\n\r]+/)){
          if(!part.includes("/")){
            const ip=findDisplayIP(part);
            if(ip)out.add(ip);
          }
        }
      }else if(["id_server","relay_server","api_server","host"].includes(key)&&typeof value==="string"){
        const ip=findDisplayIP(value);
        if(ip)out.add(ip);
      }else if(value&&typeof value==="object"){
        collectGeoIP(value,out);
      }
    }
  }
  async function loadGeoIPLocations(){
    const epoch=accountEpoch,generation=seq,candidates=new Set(),devices=new Set();
    const hasRows=state.page==="shared"||Boolean(pages[activeKey()]?.endpoint);
    if(hasRows){
      collectGeoIP(state.rows,candidates);
      collectDeviceIDs(state.rows,devices,deviceRowPages.has(state.page));
    }
    if(state.page==="overview"){
      collectGeoIP(state.metrics?.recent,candidates);
      collectDeviceIDs(state.metrics?.recent,devices,true);
    }
    if(state.page==="server")collectGeoIP(state.server,candidates);
    const ipList=[...candidates].filter(ip=>!(ip in state.geoLocations)).slice(0,256);
    const deviceIDs=[...devices].slice(0,256);
    if(!ipList.length&&!deviceIDs.length)return false;
    for(const id of deviceIDs)state.devicePresence[id]=null;
    try{
      const result=await request("/geoip/lookup","POST",{ips:ipList,device_ids:deviceIDs});
      if(epoch!==accountEpoch||generation!==seq)return false;
      Object.assign(state.geoLocations,result.locations||{});
      const statuses=result.device_status||{},names=result.device_names||{};
      for(const id of deviceIDs){
        state.devicePresence[id]=Object.prototype.hasOwnProperty.call(statuses,id)?statuses[id]===true:null;
        if(Object.prototype.hasOwnProperty.call(names,id))state.deviceNames[id]=names[id];
        else delete state.deviceNames[id];
      }
      return true;
    }catch{/* A subsequent load retries unresolved IP addresses. */}
    return false;
  }
  const userReferenceFields=new Set(["user_id","owner_user_id","from_user_id","to_user_id","requested_by"]);
  const accountReferenceFields=new Set(["owner_username","from_account","to_account","account"]);
  let avatarDirectory=null,avatarEditor=null,avatarMutation=false,avatarRevision=0;
  function safeAvatarURL(raw){
    if(window.RustDeskAvatar)return window.RustDeskAvatar.safeURL(raw);
    const value=String(raw||"").trim();
    return /^\/avatar\/[1-9][0-9]{0,19}\/[0-9a-f]{48}\.webp$/.test(value)||/^https:\/\/[^\s\\]+$/.test(value)?value:"";
  }
  function userAvatar(id,label,variant="",options={}){
    const identity=String(id??"").trim();
    const byName=options.byName||!/^[1-9][0-9]{0,15}$/.test(identity);
    const ref=identity&&identity!=="0"?(byName?"name:":"id:")+identity:"";
    const self=state.user&&identity&&(byName?identity===String(state.user.username):identity===String(state.user.id));
    const raw=self?state.user.avatar:options.url;
    const known=self||raw!==undefined||!ref;
    const url=safeAvatarURL(raw);
    const letter=Array.from(String(label||"").trim())[0]?.toUpperCase()||"U";
    return '<span class="user-avatar '+esc(variant)+'" aria-hidden="true"'+
      (ref?' data-avatar-ref="'+esc(ref)+'"':"")+(known?' data-avatar-known="1"':"")+'>'+
      '<span class="user-avatar-initial">'+esc(letter)+'</span>'+
      (url?'<img data-user-avatar src="'+esc(url)+'" alt="" loading="lazy" decoding="async" referrerpolicy="no-referrer">':"")+'</span>';
  }
  function hydrateAvatars(scope=root){
    if(!window.RustDeskAvatar)return;
    avatarDirectory ||= window.RustDeskAvatar.directory(data=>request("/my/directory/avatars","POST",data));
    avatarDirectory.hydrate(scope,state.token);
  }
  function identityOptions(row,key){
    if(["username","nickname"].includes(key)&&state.page==="users")return {url:row?.avatar};
    if(key==="username"&&loginSessionPages.has(state.page))return {url:row?.avatar,byName:!row?.user_id};
    if(key==="owner_username")return {url:row?.owner_avatar,byName:!(row?.owner_user_id||row?.user_id)};
    if(key==="from_account")return {url:row?.from_avatar,byName:!row?.from_user_id};
    if(key==="to_account")return {url:row?.to_avatar,byName:!row?.to_user_id};
    if(key==="account")return {byName:!row?.user_id};
    return {};
  }
  function userIdentityContent(id,label,secondary,options={}){
    return userAvatar(id,options.avatarLabel||label,"",options)+
      '<span class="user-identity-text"><strong class="user-identity-name" title="'+esc(label)+'">'+esc(label)+'</strong>'+
      '<span class="user-identity-secondary" title="'+esc(secondary)+'">'+esc(secondary)+'</span></span>';
  }
  function entityLink(kind,id,text,showStatus=false,secondary="",avatarOptions={}){
    if(id===undefined||id===null||String(id).trim()==="")return esc(txt(text));
    const label=String(text??id);
    const stackedUser=kind==="user"&&secondary&&!avatarOptions.hide;
    return '<button type="button" class="entity-link'+(stackedUser?' user-identity':'')+'" data-action="entity-detail" data-entity-type="'+esc(kind)+
      '" data-entity-id="'+esc(id)+'" data-entity-label="'+esc(label)+'" title="查看'+({device:"设备",user:"用户",group:"用户分组",device_group:"设备分组"}[kind]||"对象")+'信息">'+
      (showStatus?deviceStatusDot(id):"")+(stackedUser?userIdentityContent(id,label,secondary,avatarOptions):
        (kind==="user"&&!avatarOptions.hide?userAvatar(id,label,"",avatarOptions):"")+(secondary?
          '<span class="entity-link-text"><span class="entity-link-name">'+esc(label)+'</span><span class="entity-link-id">'+esc(secondary)+'</span></span>':
          '<span>'+esc(label)+'</span>'))+'</button>';
  }
  function linkedDeviceID(row,k,v){
    if(deviceReferenceFields.has(k))return String(v??"");
    if(k==="id"&&deviceRowPages.has(state.page)&&typeof v==="string")return v;
    if(["alias","hostname"].includes(k)&&deviceRowPages.has(state.page))return String(row?.id??"");
    if(k==="from_device_name")return String(row?.from_peer||"");
    if(k==="to_device_name")return String(row?.peer_id||row?.device_id||"");
    if(k==="target_id"&&row?.target_type==="device")return String(v??"");
    return "";
  }
  function linkedAccountID(row,k,v){
    if(userReferenceFields.has(k))return String(v??"");
    if(k==="id"&&state.page==="users")return String(v??"");
    if(["username","nickname"].includes(k)&&state.page==="users")return String(row?.id||v||"");
    if(k==="username"&&loginSessionPages.has(state.page))return String(row?.user_id||v||"");
    if(k==="owner_username")return String(row?.owner_user_id||row?.user_id||v||"");
    if(k==="from_account")return String(row?.from_user_id||v||"");
    if(k==="to_account")return String(row?.to_user_id||v||"");
    if(k==="account")return String(row?.user_id||v||"");
    if(["source_id","target_id"].includes(k)&&
      (k==="source_id"?row?.source_type==="user":row?.target_type==="user"))return String(v??"");
    if(k==="to_id"&&Number(row?.type)===1)return String(v??"");
    return "";
  }

  const referenceSources={
    user_group:{path:"/group/list",name:"name"},
    device_group:{path:"/device_group/list",name:"name"},
    user:{path:"/user/list",name:"nickname",fallback:"username"},
    collection:{path:"/address_book_collection/list",name:"name"},
    policy:{path:"/device_policy/list",name:"name"},
    control_role:{path:"/control_role/list",name:"name"},
    admin_role:{path:"/admin_role/list",name:"name"}
  };
  function referenceKind(key,row={}){
    if(key==="group_id"||key==="auto_group_ids")return ["devices","groupPolicyAssignments"].includes(state.page)?"device_group":"user_group";
    if(["user_id","owner_user_id","from_user_id","to_user_id","requested_by"].includes(key))return "user";
    if(key==="collection_id")return "collection";
    if(key==="policy_id")return "policy";
    if(key==="role_id")return state.page==="adminRoleAssignments"?"admin_role":"control_role";
    if(key==="to_id")return Number(row.type)===2?"user_group":Number(row.type)===1?"user":"";
    if(key==="source_id")return row.source_type==="group"?"user_group":row.source_type==="user"?"user":"";
    if(key==="target_id")return row.target_type==="device_group"?"device_group":row.target_type==="user"?"user":"";
    if(key==="scope_id")return row.scope_type==="group"?"user_group":row.scope_type==="individual"?"user":"";
    return "";
  }
  function referenceText(kind,id){
    if(id===undefined||id===null||String(id)===""||String(id)==="0")return "未设置";
    const ownUser=kind==="user"&&String(state.user?.id)===String(id)?state.user.nickname||state.user.username:"";
    const name=state.referenceNames[kind]?.[String(id)]||ownUser;
    return name?name+"（编号 "+id+"）":"编号 "+id;
  }
  async function loadPageReferences(page){
    const epoch=accountEpoch;
    const fields=[...(page?.columns||[]).map(c=>c[0]),...(page?.fields||[]).map(c=>c[0])];
    const examples=[{},...state.rows.slice(0,200)];
    const kinds=[...new Set(fields.flatMap(key=>examples.map(row=>referenceKind(key,row))).filter(Boolean))];
    const cache=state.referenceLoaded;
    const changed=await Promise.all(kinds.map(kind=>{
      if(cache[kind]===true)return false;
      if(cache[kind])return cache[kind];
      const source=referenceSources[kind];if(!source)return;
      if(kind==="user"&&!canPageAction("users","view"))return;
      const path=kind==="user_group"&&!canPageAction("groups","view")?"/my/group/list":
        kind==="collection"&&!state.isAdmin?"/my/address_book_collection/list":source.path;
      const pending=(async()=>{
        try{
          const groupReference=kind==="user_group"||kind==="device_group";
          const data=await request(path+"?page=1&page_size=200"+(groupReference?"&summary=0":""));
          const rows=Array.isArray(data)?data:data?.list||[];
          if(epoch!==accountEpoch||cache!==state.referenceLoaded)return;
          state.referenceRows[kind]=rows;
          state.referenceNames[kind]={...state.referenceNames[kind],...Object.fromEntries(rows.map(row=>[
            String(row.id),String(row[source.name]||row[source.fallback]||row.username||row.id)
          ]))};
          cache[kind]=true;
          return true;
        }catch{
          if(epoch!==accountEpoch||cache!==state.referenceLoaded)return false;
          delete cache[kind];
          return false;
        }
      })();
      cache[kind]=pending;
      return pending;
    }));
    return changed.some(Boolean);
  }
  function invalidateReferences(){
    state.referenceLoaded={};state.referenceNames={};state.referenceRows={};
  }
  function colValue(v,k,row){
    if(k==="display_name"&&state.page==="oauth")return esc(String(v||row?.op||"—"));
    if(k==="to_id"&&Number(row?.type)===3)return "所有用户";
    if(k==="source_id"&&row?.source_type==="all")return "所有已登录用户";
    if(k==="target_id"&&row?.target_type==="all")return "所有设备";
    if(k==="scope_id"&&row?.scope_type==="global")return "全部账户";
    if(k==="auto_group_ids"){
      const ids=Array.isArray(v)?v:String(v||"").split(/[,;，\s]+/).filter(Boolean);
      return ids.length?ids.map(id=>'<span class="reference-label" title="'+esc(referenceText("user_group",id))+'">'+
        esc(state.referenceNames.user_group?.[String(id)]||referenceText("user_group",id))+'</span>').join("、"):"—";
    }
    const refKind=referenceKind(k,row);
    if(refKind&&v!==undefined&&v!==null&&String(v)!==""){
      const name=referenceText(refKind,v);
      if(refKind==="user"&&String(v)!=="0")return entityLink("user",v,name);
      const brief=state.referenceNames[refKind]?.[String(v)]||name;
      return '<span class="reference-label" title="'+esc(name)+'">'+esc(brief)+'</span>';
    }
    if(k==="id_whitelist"&&typeof v==="string"&&v.trim()){
      return v.split(/[,;\s]+/).filter(Boolean).map(id=>deviceReference({},k,id)).join('<span class="entity-separator">, </span>');
    }
    const device=linkedDeviceID(row,k,v);
    if(device&&v){
      if(deviceReferenceFields.has(k)||(k==="id"&&deviceRowPages.has(state.page)))
        return deviceReference(row,k,device,deviceNamePairs[k]||(k==="id"?"alias":""));
      return registeredDevice(device,row,"id")?entityLink("device",device,v,true):esc(txt(v));
    }
    const account=linkedAccountID(row,k,v);
    if(account&&v!==undefined&&v!==null&&String(v)!=="")return entityLink("user",account,v,false,"",k==="id"?{hide:true}:identityOptions(row,k));
    if(geoIPFields.has(k))return showIP(v);
    if(k==="ip_whitelist")return showIPList(v);
    if(k==="sources"&&Array.isArray(v))return v.map(x=>'<span class="pill '+(x.type==="contact"?"good":"")+'" style="margin:2px">'+(x.type==="contact"?userAvatar(x.id||x.name,x.name,"",{url:x.avatar,byName:!x.id}):"")+esc(x.type==="contact"?"联系人："+x.name:"群组："+x.name)+'</span>').join("");
    if(k==="personal_role")return groupRoleLabel(personalGroupRole(row));
    if(k==="type"&&(v===1||v===2||v===3))return ["","普通组","共享组","公共锚点组"][v];
    if(permissionFieldNames.has(k))return ["沿用设备设置","禁止","允许"][Number(v)]||"—";
    if(k==="target_type")return ({device:"单台设备",user:"设备所有者",device_group:"设备组"}[v]||v);
    if(k==="scope_type")return ({global:"全部账户",group:"指定用户组",individual:"指定用户"}[v]||v);
    if(k==="source_type")return ({all:"所有已登录用户",user:"指定用户",group:"指定用户组"}[v]||v);
    if(k==="target_type")return ({all:"全部设备",device:"指定设备",user:"指定所有者",device_group:"指定设备组"}[v]||v);
    if(k==="effect")return ({allow:"允许访问",deny:"禁止访问"}[v]||v);
    if(k==="direction") {
      const name=directionLabel(v);
      const symbol=v==="outgoing"?"directionOut":v==="incoming"?"directionIn":v==="both"?"directionBoth":"info";
      return '<span class="connection-direction" data-direction="'+esc(v)+'" title="'+esc(name)+'" role="img" aria-label="'+esc(name)+'">'+icon(symbol,19)+'</span>';
    }
    if(["type","method","auth_type","login_type"].includes(k)&&v==="passkey")return "通行密钥";
    if(k==="primary_auth")return (["未报告","点击授权","临时密码","永久密码","切换控制方向"][Number(v)]||"其他方式")+" ("+esc(txt(v))+")";
    if(k==="two_factor")return (["未报告","TOTP 动态验证码","可信设备"][Number(v)]||"其他方式")+" ("+esc(txt(v))+")";
    if(k==="typ")return ({0:"IP 白名单拒绝",1:"密码尝试次数过多",2:"短时间连续登录失败",6:"IPv6 地址段登录尝试过多",7:"系统账户登录暂缓",8:"系统账户登录并发限制",9:"会话权限违规",10:"设备 ID 白名单拒绝"}[Number(v)]||"其他告警")+" ("+esc(txt(v))+")";
    if(k==="success")return v?'<span class="pill good">成功</span>':'<span class="pill warn">失败</span>';
    if(k==="is_admin")return v?"管理员":"普通用户";
    if(k==="auto_register"||k==="pkce_enable")return v?'<span class="pill good">已启用</span>':'<span class="pill muted">未启用</span>';
    if(["member_count","device_count","anchor_count"].includes(k))return '<span class="table-count">'+esc(v??0)+'</span>';
    if(k==="enable_webrtc")return v?"启用":"停用";
    if(k==="enabled")return v?"已启用":"已停用";
    if(k==="event_type")return esc({
      "login.failure":"登录失败","deployment.changed":"设备登记变更",
      "session.disconnect_requested":"远程连接结束请求",
      "session.ended":"远程连接已结束","audit.file":"文件传输"
    }[v]||v);
    if(k==="color"&&v!==undefined&&v!==null){
      const argb=Number(v)>>>0;
      const rgb="#"+(argb&0xffffff).toString(16).padStart(6,"0");
      const alpha=(argb>>>24).toString(16).padStart(2,"0");
      return '<span class="color-label"><span class="color-swatch" style="background:'+rgb+alpha+'"></span>'+esc("#"+argb.toString(16).padStart(8,"0").toUpperCase())+'</span>';
    }
    if(k==="active")return v?'<span class="pill good">有效</span>':'<span class="pill muted">已过期</span>';
    if(k==="current")return v?'<span class="pill good">当前登录</span>':"—";
    if(k==="login_ip")return v?showIP(v):"未记录";
    if(k==="device_uuid"&&!v)return "未提供终端标识";
    if(k==="status"&&typeof v==="string")return esc({
      approved:"已登记",revoked:"已撤销",pending:"等待处理",
      delivered:"已通知客户端",completed:"连接已结束",expired:"已过期",
      sending:"正在发送",retry:"等待重试",sent:"发送成功",failed:"发送失败"
    }[v]||v);
    if(k==="status")return '<span class="pill '+(Number(v)===1?"good":"warn")+'">'+(Number(v)===1?"启用":"停用")+"</span>";
    if(dateTimeFields.has(k))return dateTime(v);
    if(typeof v==="boolean")return v?"是":"否";
    return esc(txt(v));
  }
  function directionLabel(value){
    return value==="outgoing"?"我发起的连接":value==="incoming"?"连接我的设备":
      value==="both"?"双方均为我的设备":"未记录连接方向";
  }
  function columnTitle(key,value){
    if(key==="direction")return directionLabel(value);
    if(geoIPFields.has(key)){
      const ip=findDisplayIP(value),location=ip?state.geoLocations[ip]:"";
      return String(value||"")+(location?" · "+location:"");
    }
    return txt(value);
  }
  const consoleTokenKey="rustdesk.console.token";
  function saveConsoleToken(token){
    localStorage.setItem(consoleTokenKey,token);
    sessionStorage.setItem(consoleTokenKey,token);
  }
  function clearConsoleToken(){
    localStorage.removeItem(consoleTokenKey);
    sessionStorage.removeItem(consoleTokenKey);
  }
  function initialState(){return {
    token:localStorage.getItem(consoleTokenKey)||sessionStorage.getItem(consoleTokenKey)||"",user:null,isAdmin:false,
    connectionUnavailable:false,ssoError:"",authorization:null,avatarPolicyChecked:false,avatarPolicyLoading:false,avatarPolicyUnavailable:false,
    page:"overview",bookTab:"entries",pageNo:1,
    pageSize:[20,50,100].includes(Number(localStorage.getItem("rustdesk.console.page-size")))?
      Number(localStorage.getItem("rustdesk.console.page-size")):100,rows:[],total:0,loading:false,error:"",
    sort:{},logRanges:{},navScroll:0,navCollapsed:storedPreferences("rustdesk.console.nav-collapsed"),
    query:"",sourceType:"all",sourceId:"0",contacts:{outgoing:[],incoming:[]},
    groups:[],sharedSourcesError:"",sharedSourcesLoading:false,referenceNames:{},referenceLoaded:{},referenceRows:{},showAllColumns:{},tableWidths:storedPreferences("rustdesk.console.table-widths"),server:{},serverTab:"overview",serverCategory:"",serverResults:{},serverError:"",serverBusy:false,serverPendingCommand:"",serverResultPage:1,commands:[],commandSelected:"id-relay-read",commandOutput:"",pickerDialog:null,modal:null,mobile:false,metrics:null,settings:null,settingsOverview:null,settingsHistory:[],settingsFailed:[],settingsLogCursors:{settings:{stack:[""],total:null,next:""},settingsOutbox:{stack:[""],total:null,next:""}},settingsFailedCategory:"push",settingsSearch:"",settingsTab:"general",settingsCategory:"",retention:null,cleanupPreview:null,cleanupRequest:{kind:"all",mode:"retention",days:30},mail:null,notifications:null,pushChannels:[],pushEvents:[],pushHistory:[],pushTotal:0,pushEditing:null,pushStreamKeys:[],pushStreamSecret:"",geoLocations:{},devicePresence:{},deviceNames:{},clientProfiles:[],clientTasks:[],clientProfilesTotal:0,clientTasksTotal:0,clientProfilePageNo:1,clientTaskPageNo:1,clientEditing:null,mfa:null,emailVerification:null,passkeys:[],passkeySort:"recent",passkeyDefaultName:"通行密钥",passkeyDraft:null,passkeyRename:null,passkeyRenameDraft:null,passkeyBusy:false,passkeysError:"",
    options:{ops:[],need_captcha:false},captcha:null,config:{},
    theme:localStorage.getItem("rustdesk.console.theme")==="dark"?"dark":"light"
  };}
  const state=initialState();
  document.documentElement.dataset.theme=state.theme;
  const API="/api/admin";
  let seq=0,debounce=0,accountEpoch=0;
  function setAccountToken(token){
    if(token===state.token)return;
    const config=state.config,pending=authorizationRoute(sessionStorage.getItem(authorizationStorageKey));
    accountEpoch++;seq++;clearTimeout(debounce);dialogOpener=null;
    sessionStorage.removeItem("rustdesk.console.avatar-recommend-dismissed");
    clearToastMessages();
    avatarEditor?.close();avatarDirectory?.clear();clientInstallerFile=null;
    for(const key of Object.keys(state))delete state[key];
    Object.assign(state,initialState(),{token,user:null,config,authorization:pending?{...pending,status:"loading",info:null,error:"",busy:false}:null});
    root.innerHTML="";
  }
  async function request(route,method="GET",body) {
    const epoch=accountEpoch,ctl=new AbortController(), timer=setTimeout(()=>ctl.abort(),18000);
    const headers={"Accept":"application/json","Accept-Language":"zh-CN"};
    if(state.token)headers["api-token"]=state.token;
    const binary=typeof Blob!=="undefined"&&body instanceof Blob;
    if(body!==undefined)headers["Content-Type"]=binary?body.type:"application/json";
    try{
      const res=await fetch(API+route,{method,headers,body:body===undefined?undefined:binary?body:JSON.stringify(body),signal:ctl.signal,credentials:"same-origin"});
      let data={};try{data=await res.json();}catch{if(res.ok)throw Error("服务器返回的数据无法读取");}
      if(epoch!==accountEpoch)throw Error("登录状态已变更");
      if(!res.ok){
        const error=Error(data.error||data.message||"HTTP "+res.status);
        error.httpStatus=res.status;
        throw error;
      }
      if(typeof data.code==="number"&&data.code!==0){
        const error=Error(data.message||"操作失败");
        error.apiCode=data.code;
        throw error;
      }
      return data.data===undefined?data:data.data;
    }catch(e){
      if(epoch!==accountEpoch)throw Error("登录状态已变更");
      if(e.name==="AbortError")throw Error("请求超时");
      throw e;
    }finally{clearTimeout(timer);}
  }
  const toastDurations={success:3000,info:4000,warning:8000,error:0};
  const toastPriority={success:0,info:1,warning:2,error:3};
  const toastMessages=new Map();
  let toastRegion=null,toastSequence=0;

  function toastBaseScope(){
    if(!state.token||!state.user)return "login";
    return state.authorization||"page:"+activeKey();
  }
  function toastScope(){
    if(state.pickerDialog?.dialog?.isConnected)return state.pickerDialog;
    return state.modal||toastBaseScope();
  }
  function retainedToastScopes(){
    const scopes=new Set([toastBaseScope()]);
    for(let modal=state.modal;modal&&!scopes.has(modal);modal=modal.previous){
      scopes.add(modal);
      if(modal.savedView?.picker)scopes.add(modal.savedView.picker);
    }
    if(state.pickerDialog?.dialog?.isConnected)scopes.add(state.pickerDialog);
    return scopes;
  }
  function disposeToast(entry){
    if(entry.timer!==null)clearTimeout(entry.timer);
    entry.timer=null;
    entry.node?.remove();
  }
  function clearToastMessages(){
    for(const entries of toastMessages.values())for(const entry of entries)disposeToast(entry);
    toastMessages.clear();
    toastRegion?.remove();
    toastRegion=null;
  }
  function toastHost(scope){
    let before=null,parent=null;
    if(scope===state.pickerDialog){
      before=scope.dialog.querySelector(".picker-dialog-footer");
      parent=before?.parentElement;
    }else if(scope===state.modal){
      before=root.querySelector("#modal-overlay .drawer-footer");
      parent=before?.parentElement;
    }else if(scope==="login"){
      const form=root.querySelector("#login-form");
      if(form){
        parent=form;
        before=null;
      }else{
        before=root.querySelector(".login-card .login-options");
        parent=before?.parentElement||root.querySelector(".login-card");
      }
    }else if(scope===state.authorization){
      before=root.querySelector(".authorization-actions");
      parent=before?.parentElement;
    }else{
      before=root.querySelector(".main > .content");
      parent=before?.parentElement;
    }
    return parent?{parent,before}:null;
  }
  function dismissToast(scope,entry,restoreFocus=false){
    const entries=toastMessages.get(scope),index=entries?.indexOf(entry)??-1;
    if(index<0)return;
    const focused=restoreFocus&&entry.node?.contains(document.activeElement);
    entries.splice(index,1);
    disposeToast(entry);
    if(!entries.length)toastMessages.delete(scope);
    syncToastRegion();
    if(focused){
      const target=entry.returnFocus;
      if(target?.isConnected&&!target.disabled&&!target.closest?.("[inert]"))target.focus?.({preventScroll:true});
      else if(toastRegion?.isConnected)toastRegion.querySelector("button")?.focus({preventScroll:true});
      else if(scope===toastScope()){
        const host=toastHost(scope);
        host?.parent.querySelector("button:not([disabled]),input:not([type=hidden]):not([disabled])")?.focus({preventScroll:true});
      }
    }
  }
  function armToast(scope,entry){
    if(entry.timer!==null)clearTimeout(entry.timer);
    entry.timer=null;
    const duration=toastDurations[entry.kind];
    if(!duration)return;
    const expire=()=>{
      if(!toastMessages.get(scope)?.includes(entry))return;
      if(entry.node?.isConnected&&(entry.node.contains(document.activeElement)||document.activeElement===toastRegion)){
        entry.timer=setTimeout(expire,1000);
        return;
      }
      dismissToast(scope,entry);
    };
    entry.timer=setTimeout(expire,duration);
  }
  function toastNode(scope,entry){
    if(!entry.node){
      const node=document.createElement("div");
      node.className="toast "+entry.kind;
      const message=document.createElement("div");
      message.className="toast-message";
      message.setAttribute("role",entry.kind==="error"?"alert":"status");
      const close=document.createElement("button");
      close.type="button";close.className="toast-close";
      close.setAttribute("aria-label","关闭消息");
      close.textContent="×";
      close.addEventListener("click",()=>dismissToast(scope,entry,true));
      node.append(message,close);
      entry.node=node;entry.messageNode=message;
    }
    const message=entry.message+(entry.count>1?"（重复 "+entry.count+" 次）":"");
    if(entry.messageNode.textContent!==message)entry.messageNode.textContent=message;
    return entry.node;
  }
  function syncToastRegion(reveal=false){
    const scope=toastScope(),retained=retainedToastScopes();
    for(const [key,entries] of toastMessages){
      if(retained.has(key))continue;
      for(const entry of entries)disposeToast(entry);
      toastMessages.delete(key);
    }
    const entries=toastMessages.get(scope),host=toastHost(scope);
    if(!entries?.length||!host){
      toastRegion?.remove();
      return;
    }
    if(!toastRegion){
      toastRegion=document.createElement("section");
      toastRegion.className="toast-wrap";
      toastRegion.setAttribute("aria-label","操作消息");
      toastRegion.tabIndex=0;
    }
    const nodes=entries.map(entry=>toastNode(scope,entry));
    const focused=document.activeElement;
    for(const node of [...toastRegion.children])if(!nodes.includes(node))node.remove();
    nodes.forEach((node,index)=>{
      if(toastRegion.children[index]!==node)toastRegion.insertBefore(node,toastRegion.children[index]||null);
    });
    const moved=toastRegion.parentElement!==host.parent||toastRegion.nextElementSibling!==host.before;
    if(moved)host.parent.insertBefore(toastRegion,host.before);
    if(reveal&&!toastRegion.contains(focused))toastRegion.scrollTop=0;
    if(scope==="login"&&(moved||reveal)){
      // Login uses document scrolling. Reveal the message immediately after
      // the submit button, keeping both in view whenever the viewport fits.
      toastRegion.scrollIntoView?.({block:"nearest",inline:"nearest",behavior:"instant"});
    }
    if(focused?.isConnected&&toastRegion.contains(focused)&&document.activeElement!==focused)focused.focus?.({preventScroll:true});
  }
  function toast(message,error=false){
    const kind=typeof error==="string"&&Object.hasOwn(toastDurations,error)?error:error?"error":"success";
    const value=String(message??"").trim();
    if(!value||value==="登录状态已变更")return;
    const scope=toastScope(),entries=toastMessages.get(scope)||[];
    let entry=entries.find(item=>item.kind===kind&&item.message===value);
    if(entry){entry.count++;entry.order=++toastSequence;}
    else{
      entry={kind,message:value,count:1,order:++toastSequence,timer:null,node:null,messageNode:null,returnFocus:document.activeElement};
      entries.push(entry);
    }
    entries.sort((a,b)=>toastPriority[b.kind]-toastPriority[a.kind]||b.order-a.order);
    let removedFocused=false;
    while(entries.length>2){
      const removed=entries.pop();
      removedFocused=removedFocused||!!removed.node?.contains(document.activeElement);
      disposeToast(removed);
    }
    toastMessages.set(scope,entries);
    if(entries.includes(entry))armToast(scope,entry);
    syncToastRegion(entries.includes(entry));
    if(removedFocused&&toastRegion?.isConnected)toastRegion.querySelector("button")?.focus({preventScroll:true});
  }
  function hasPrivilege(permission){
    if(state.isAdmin)return true;
    return !!permission&&Array.isArray(state.user?.route_names)&&state.user.route_names.includes(permission);
  }
  function canPageAction(k,action){
    if(state.isAdmin)return true;
    return hasPrivilege(pagePrivileges[k]?.[action]);
  }
  function available(k){
    const page=pages[k];
    return !!page&&(!page.admin||state.isAdmin||canPageAction(k,"view"));
  }
  const dateFilteredLogs=new Set(["connections","transfers","alarms","operations","loginlogs","myconnections","mytransfers","myalarms","myloginlogs","disconnectHistory","myDisconnectHistory","notifications","push","settings","settingsOutbox","clientBuilder"]);
  // These table-backed log routes already order by id DESC in their services
  // or controllers. Reflect that effective default without adding query params.
  const defaultDescendingLogTables=new Set(["connections","transfers","alarms","operations","loginlogs","myconnections","mytransfers","myalarms","myloginlogs","disconnectHistory","myDisconnectHistory","notifications"]);
  function tableSortOrder(key){
    return state.sort[key]||(defaultDescendingLogTables.has(key)?{key:"id",dir:-1}:{});
  }
  const settingsHistoryPreviewLimit=15;
  // FailedOutbox currently fixes the result size at 30 on the server.
  const settingsOutboxPreviewLimit=30;
  function settingsPreviewNote(count,limit){
    return '<p class="settings-section-intro settings-preview-limit" role="status">按记录编号降序，最多显示 '+limit+' 条。'+
      (count>=limit?"已达到显示上限，可能还有其他匹配记录未显示。可缩小日期范围；同日超限仍会截断。":"")+'</p>';
  }
  function resetSettingsLogCursor(key,resetRange=false){
    const range=resetRange?null:state.settingsLogCursors[key].range;
    state.settingsLogCursors[key]={stack:[""],total:null,next:"",range};
  }
  function resetSettingsLogTraversal(){
    resetSettingsLogCursor("settings",true);resetSettingsLogCursor("settingsOutbox",true);
  }
  function settingsLogCursorParams(key,range){
    const query=new URLSearchParams(key==="settings"?{limit:settingsHistoryPreviewLimit,page_size:settingsHistoryPreviewLimit}:{category:state.settingsFailedCategory,page_size:settingsOutboxPreviewLimit});
    const before=state.settingsLogCursors[key].stack.at(-1);if(before)query.set("before_id",before);
    return addLogDates(query,key,range).toString();
  }
  function settingsLogCursorResult(key,data,range){
    const current=state.settingsLogCursors[key];
    const total=Number.isSafeInteger(data?.total)&&data.total>=0?data.total:null;
    const cursor=data?.next_before_id;
    const valid=typeof cursor==="string"&&/^[1-9][0-9]{0,18}$/.test(cursor)&&(cursor.length<19||cursor<="9223372036854775807");
    return {...current,range,total,next:total!==null&&data.has_more===true&&valid&&!current.stack.includes(cursor)?cursor:""};
  }
  function settingsLogPageNote(key,count,limit){
    const page=state.settingsLogCursors[key];
    if(page.total===null)return settingsPreviewNote(count,limit);
    const label=key==="settings"?"设置修改记录分页":"失败事件分页";
    const button=(text,direction,disabled)=>'<button type="button" class="btn btn-sm" data-action="settings-log-page" data-key="'+key+'" data-direction="'+direction+'"'+(disabled?' disabled':'')+'>'+text+'</button>';
    return '<p class="settings-section-intro" role="status">日期范围共 '+page.total+' 条 · 第 '+page.stack.length+' 批，本批显示 '+count+' 条</p>'+
      '<div class="settings-outbox-actions" role="group" aria-label="'+label+'">'+button("上一批","previous",page.stack.length<=1)+button("下一批","next",!page.next)+'</div>';
  }
  function settingsLogEmptyText(key,fallback){
    const p=state.settingsLogCursors[key];return p.total>0&&p.stack.length>1?"本批暂无记录，可返回上一批或调整日期范围。":fallback;
  }
  function settingsPreviewLoading(){
    return '<p class="settings-section-intro settings-preview-loading" role="status">正在读取记录…</p>';
  }
  function dateBoundsForLog(key,now=Date.now()){
    if(!dateFilteredLogs.has(key))return {};
    if(Object.hasOwn(state.logRanges,key))return state.logRanges[key];
    if(key==="clientBuilder")return {};
    const pinned=state.settingsLogCursors[key]?.range;if(pinned)return pinned;
    const day=timestamp=>new Date(timestamp).toISOString().slice(0,10);
    return {from_date:day(now-29*86400000),to_date:day(now)};
  }
  function logDateKeyInPage(key){return key===state.page||(state.page==="settings"&&key==="settingsOutbox");}
  function logDatePageReset(key){if(key==="clientBuilder")state.clientTaskPageNo=1;else state.pageNo=1;if(key==="settings"||key==="settingsOutbox")resetSettingsLogCursor(key,true);}
  function addLogDates(query,key,range=dateBoundsForLog(key)){
    for(const [field,value] of Object.entries(range))if(value)query.set(field,value);
    return query;
  }
  function logDateForm(key){
    if(!dateFilteredLogs.has(key))return "";
    const range=dateBoundsForLog(key);
    // Stable per-history IDs let the ordinary render path restore keyboard focus.
    const focusPrefix="log-date-"+esc(key)+"-";
    return '<form data-log-date-form="true" class="table-toolbar log-date-toolbar" data-log-key="'+esc(key)+'" aria-label="日志日期范围">'+
      '<label class="field"><span>开始日期</span><input name="from_date" type="date" value="'+esc(range.from_date||"")+'" id="'+focusPrefix+'from"></label>'+
      '<label class="field"><span>结束日期（含当日）</span><input name="to_date" type="date" value="'+esc(range.to_date||"")+'" id="'+focusPrefix+'to"></label>'+
      '<button class="btn btn-primary" type="submit" id="'+focusPrefix+'apply">应用日期</button><button class="btn" type="button" data-action="log-date-clear" data-key="'+esc(key)+'" id="'+focusPrefix+'clear">全部日期</button>'+
      '</form>';
  }
  function activeKey(){return state.page==="addressbooks"&&state.bookTab==="collections"?"collections":state.page;}
  function endpoint(k) {
    const p=pages[k];
    const delegatedDeviceView=k==="devices"&&hasPrivilege("devices.view");
    return !state.isAdmin&&!delegatedDeviceView&&["peer","address_book","address_book_collection","tag","login_log"].includes(p.endpoint)?"/my/"+p.endpoint:"/"+p.endpoint;
  }
  function pageHeading(title,subtitle,actions=""){
    return '<div class="page-head"><div><p class="eyebrow">RUSTDESK / CONTROL CENTER</p><h1>'+esc(title)+'</h1><p class="subtitle">'+esc(subtitle)+'</p></div><div class="head-actions">'+actions+'</div></div>';
  }
  function button(label,action,primary=false){return '<button type="button" class="btn '+(primary?"btn-primary":"")+'" data-action="'+esc(action)+'">'+esc(label)+'</button>';}
  function brand(){return '<span class="brand-symbol" aria-hidden="true"><span></span><span></span></span><span class="brand-copy"><span class="side-name">RustDesk</span><span class="side-sub">CONTROL CENTER</span></span>';}
  function login(){
    if(state.token&&state.connectionUnavailable){
      root.innerHTML='<div class="login-shell"><section class="login-right">'+
        '<div class="login-card"><p class="eyebrow">CONNECTION</p><h2>正在等待 API 服务恢复</h2>'+
        '<p class="login-intro">已保留登录信息。服务恢复后可继续使用现有会话。</p>'+
        '<button type="button" class="btn btn-primary" data-action="retry-session">重新连接</button></div></section></div>';
      return;
    }
    const options=state.options||{};
    const cap=options.need_captcha?'<div class="login-field"><label for="captcha">验证码</label><div style="display:flex;gap:10px"><input name="captcha" id="captcha" required placeholder="输入验证码"><button class="btn" type="button" data-action="captcha">刷新</button></div><input type="hidden" name="captcha_id" value="'+esc(state.captcha&&state.captcha.id||"")+'">'+(state.captcha&&state.captcha.b64?'<img alt="验证码" style="max-height:72px;max-width:220px;margin-top:10px" src="'+esc(state.captcha.b64.startsWith("data:")?state.captcha.b64:"data:image/png;base64,"+state.captcha.b64)+'">':"")+"</div>":"";
    const passwordForm=options.disable_pwd?'<p class="warning">当前服务已关闭密码登录，请选择下方的单点登录服务。</p>':'<form id="login-form"><div class="login-field"><label for="username">用户名或邮箱</label><input id="username" autocomplete="username" name="username" placeholder="输入用户名或邮箱" required></div><div class="login-field"><label for="password">密码</label><input type="password" id="password" name="password" autocomplete="current-password" placeholder="输入密码" required></div>'+cap+'<button type="submit" class="btn btn-primary login-submit">登录控制台 '+icon("arrow",17)+'</button></form><button type="button" class="btn" data-action="forgot-password">忘记密码</button>';
    const ops=(options.ops||[]).map(op=>{const n=typeof op==="string"?op:op.op||op.name;const label=options.provider_names?.[n]||n;return n?'<button type="button" class="btn" data-action="oidc" data-id="'+esc(n)+'">使用 '+esc(label)+' 登录 '+icon("arrow",14)+'</button>':"";}).join("");
    const registerEntry=options.register?'<button type="button" class="btn" data-action="register-account">注册账户</button>':"";
    const passkeyEntry='<button type="button" class="btn passkey-login-button" data-action="passkey-login">'+icon("lock",17)+' 使用通行密钥登录</button>';
    const ssoWarning=state.ssoError?'<div class="warning" role="alert">'+esc(state.ssoError)+
      (sessionStorage.getItem("rustdesk.console.oidc")?
        '<button type="button" class="btn btn-sm" data-action="oidc-retry">重试完成登录</button>':"")+'</div>':"";
    const authorizationHint=state.authorization?'<div class="authorization-login-note">'+icon("monitor",20)+
      '<div><strong>继续 RustDesk 客户端登录</strong><p>登录后请确认设备信息，完成客户端授权。</p></div></div>':"";
    root.innerHTML='<div class="login-shell"><section class="login-art"><div class="brand-row">'+brand()+'</div><div><p class="eyebrow" style="color:#83e7d4">PRIVATE INFRASTRUCTURE</p><h1>远程设备管理，<br><em>一切尽在掌握。</em></h1><p>统一管理远程设备、联系人、共享群组与用户账户。界面可适应电脑、平板和手机。</p></div><div class="login-foot">RustDesk Self-hosted Control Center</div></section><section class="login-right"><div class="login-card"><p class="eyebrow">WELCOME BACK</p><h2>登录控制台</h2><p class="login-intro">'+esc(state.config.title||"请使用 RustDesk API 账户登录")+'</p>'+authorizationHint+ssoWarning+passwordForm+'<div class="login-options">'+passkeyEntry+ops+registerEntry+'</div><p class="login-help">首次安装的管理员密码可在服务端启动日志中查看。请通过 HTTPS 连接管理页面。</p></div></section></div>';
    root.innerHTML+=loginRecoveryModal();
  }
  function loginRecoveryModal(){
    const current=state.modal;
    if(!current)return "";
    if(current.kind==="mfa-login"){
      const emailMethod=current.method==="email_check";
      const label=emailMethod?"邮箱验证码":"动态验证码或一次性恢复码";
      const tip=emailMethod?"请输入发送到该账户邮箱的 6 位验证码。":
        "使用身份验证器中的 6 位验证码，或之前保存的恢复码。";
      const body='<form id="mfa-login-form"><div class="field"><label for="mfa-login-code">'+label+'</label>'+
        '<input id="mfa-login-code" name="code" autocomplete="one-time-code" minlength="6" maxlength="20" required autofocus>'+
        '<small>'+tip+'</small></div></form>';
      return modal("双重认证","账户："+current.username,body,
        '<button type="button" class="btn" data-action="close-modal">取消</button>'+
        '<button type="submit" class="btn btn-primary" form="mfa-login-form">完成登录</button>',current);
    }
    if(current.kind==="forgot-password"){
      const body='<form id="forgot-password-form"><div class="field"><label for="recovery-email">账户邮箱</label>'+
        '<input type="email" name="email" id="recovery-email" autocomplete="email" required></div></form>';
      return modal("找回密码","将向已登记的账户邮箱发送密码恢复链接。",body,
        '<button class="btn" data-action="close-modal">取消</button>'+
        '<button class="btn btn-primary" type="submit" form="forgot-password-form">发送恢复邮件</button>');
    }
    if(current.kind==="register-account"){
      const body='<form id="register-account-form"><div class="form-grid">'+
        '<div class="field"><label for="registration-username">用户名</label><input id="registration-username" name="username" autocomplete="username" minlength="2" maxlength="32" required></div>'+
        '<div class="field"><label for="registration-nickname">真实姓名（选填）</label><input id="registration-nickname" name="nickname" autocomplete="name" maxlength="100"></div>'+
        '<div class="field"><label for="registration-email">邮箱（选填）</label><input id="registration-email" name="email" type="email" autocomplete="email" maxlength="253"></div>'+
        '<div class="field"><label for="registration-password">密码</label><input id="registration-password" name="password" type="password" autocomplete="new-password" minlength="4" maxlength="32" required></div>'+
        '<div class="field"><label for="registration-confirm">确认密码</label><input id="registration-confirm" name="confirm_password" type="password" autocomplete="new-password" minlength="4" maxlength="32" required></div></div></form>';
      return modal("注册账户","请设置用户名及登录密码，真实姓名可留空。",body,'<button type="button" class="btn" data-action="close-modal">取消</button><button type="submit" class="btn btn-primary" form="register-account-form">注册</button>');
    }
    if(current.kind==="accept-invitation"){
      const body='<form id="accept-invitation-form"><div class="form-grid">'+
        '<div class="field"><label for="invited-username">用户名</label>'+
        '<input id="invited-username" name="username" autocomplete="username" minlength="3" maxlength="64" required></div>'+
        '<div class="field"><label for="invited-nickname">真实姓名（选填）</label>'+
        '<input id="invited-nickname" name="nickname" autocomplete="name" maxlength="100"></div>'+
        '<div class="field"><label for="invited-password">登录密码</label>'+
        '<input id="invited-password" name="password" type="password" autocomplete="new-password" minlength="8" maxlength="72" required></div>'+
        '<div class="field"><label for="invited-password-confirm">确认密码</label>'+
        '<input id="invited-password-confirm" name="confirm_password" type="password" autocomplete="new-password" minlength="8" maxlength="72" required></div>'+
        '</div></form>';
      return modal("接受团队邀请","创建账号后，即可使用 RustDesk 自托管服务。",body,
        '<button type="button" class="btn" data-action="close-modal">取消</button>'+
        '<button type="submit" class="btn btn-primary" form="accept-invitation-form">创建账户</button>');
    }
    if(current.kind==="public-reset-password"){
      const body='<form id="public-password-reset-form"><div class="form-grid">'+
        '<div class="field"><label for="recovery-new-password">新密码</label>'+
        '<input type="password" name="password" id="recovery-new-password" minlength="8" maxlength="72" autocomplete="new-password" required></div>'+
        '<div class="field"><label for="recovery-confirm-password">确认新密码</label>'+
        '<input type="password" name="confirm_password" id="recovery-confirm-password" minlength="8" maxlength="72" autocomplete="new-password" required></div>'+
        '</div></form>';
      return modal("设置新密码","使用邮件中的一次性恢复链接。",body,
        '<button class="btn" data-action="close-modal">取消</button>'+
        '<button class="btn btn-primary" type="submit" form="public-password-reset-form">保存新密码</button>');
    }
    return "";
  }
  function shell(){
    const username=state.user&&state.user.nickname||state.user&&state.user.username||"用户";
    const sections=["工作空间","个人管理","我的审计记录","成员管理","设备管理","审计管理","服务器管理","系统管理","账户","客户端"];
    const items=Object.entries(pages).filter(([key])=>key!=="collections"&&available(key));
    let nav="";
    for(const section of sections){
      const links=items.filter(([,p])=>p.section===section).sort(([a],[b])=>section==="系统管理"?(a==="settings"?-1:b==="settings"?1:0):0);
      if(section==="客户端")links.push(["webclient",{name:"WebClient v2",icon:"monitor"}]);
      if(!links.length)continue;
      const collapsed=!!state.navCollapsed[section];
      nav+='<button type="button" class="side-section-toggle" data-action="toggle-section" data-section="'+esc(section)+'" aria-expanded="'+(!collapsed)+'">'+
        '<span>'+esc(section)+'</span>'+icon("chevron",16)+'</button><div class="side-section-links" '+(collapsed?"hidden":"")+'>';
      for(const [key,p] of links){
        nav+='<button class="nav-link '+(key===state.page?"active":"")+'" type="button" '+
          (key==="webclient"?'data-action="webclient"':'data-view="'+esc(key)+'"')+
          ' '+(key===state.page?'aria-current="page"':'')+'>'+icon(p.icon,18)+esc(p.name)+'</button>';
      }
      nav+="</div>";
    }
    return '<div class="workspace"><div class="sidebar-backdrop '+(state.mobile?"show":"")+'" data-action="mobile-close" aria-hidden="true"></div><aside id="console-sidebar" class="sidebar '+(state.mobile?"open":"")+'"><div class="side-head">'+brand()+'<button id="mobile-nav-close" type="button" class="icon-btn mobile-only mobile-nav-close" data-action="mobile-close" aria-label="关闭导航">'+icon("close")+'</button></div><nav class="side-scroll" aria-label="导航">'+nav+'</nav><div class="side-bottom"><button type="button" class="side-avatar" data-view="profile" aria-label="打开个人设置">'+userAvatar(state.user.id||state.user.username,username,"avatar",{url:state.user.avatar,byName:!state.user.id})+'<div class="side-account"><strong>'+esc(username)+'</strong><small>'+(state.isAdmin?"系统管理员":"普通用户")+'</small></div></button></div></aside><div class="main"'+(state.mobile?' inert':'')+'><header class="topbar"><div class="breadcrumbs"><button id="mobile-nav-toggle" type="button" class="icon-btn mobile-only" data-action="mobile-open" aria-controls="console-sidebar" aria-expanded="'+state.mobile+'" aria-label="打开导航">'+icon("menu")+'</button><span>'+esc(pages[state.page].section)+'</span><span>/</span><span class="crumb-current">'+esc(pages[state.page].name)+'</span></div><div class="top-actions"><button class="icon-btn" data-action="refresh" title="刷新">'+icon("refresh")+'</button><button class="icon-btn" data-action="theme" title="切换主题">'+icon(state.theme==="dark"?"sun":"moon")+'</button><button class="top-user" data-view="profile">'+userAvatar(state.user.id||state.user.username,username,"mini-avatar",{url:state.user.avatar,byName:!state.user.id})+'<span class="top-user-name">'+esc(username)+'</span></button><button class="icon-btn" data-action="logout" title="退出登录">'+icon("logout")+'</button></div></header><main class="content">'+avatarPolicyNotice()+renderPage()+'<footer class="data-attribution">IP 地理位置数据：<a href="https://db-ip.com" target="_blank" rel="noopener noreferrer">DB-IP</a><span class="console-revision"> · 控制台资源版本：'+esc(document.querySelector('meta[name="rustdesk-console-revision"]')?.content?.slice(0,12)||"当前版本")+'</span></footer></main></div></div>'+renderModal();
  }
  let clientInstallerFile = null;
  function syncInstallerSource(){
    const source=document.getElementById('client-source-description');
    if(!source)return;
    source.textContent=clientInstallerFile?'本地文件：'+clientInstallerFile.name+'。可使用上方表单或下方已保存的配置。':'使用本地文件可直接在浏览器中生成；未选择文件时，可从下方已保存的配置获取官方安装包。';
    document.querySelector('[data-action="client-clear-file"]').hidden=!clientInstallerFile;
    document.querySelector('[data-action="client-build-local"]').disabled=!clientInstallerFile;
    for(const btn of document.querySelectorAll('[data-action="client-build"]'))btn.textContent=clientInstallerFile?'用此配置在本机生成':'获取官方安装包';
    for(const btn of document.querySelectorAll('[data-action="client-retry"]'))btn.disabled=!!clientInstallerFile;
  }
  let dialogOpener=null;
  function syncDialogFocus(){
    syncToastRegion();
    const top=root.querySelector(".picker-overlay")||root.querySelector("#modal-overlay");
    for(const child of root.children||[])child.inert=!!top&&child!==top;
    if(top&&!top.contains(document.activeElement))top.querySelector("[autofocus],input:not([type=hidden]):not([disabled]),button:not([disabled])")?.focus();
    if(!top&&dialogOpener){
      const {id,action,record}=dialogOpener;dialogOpener=null;
      const opener=id?document.getElementById(id):[...(root.querySelectorAll?.("[data-action]")||[])].find(node=>node.dataset.action===action&&node.dataset.id===record);
      opener?.focus?.();
    }
  }
  function saveCurrentView(){
    return {nodes:[...root.children||[]],picker:state.pickerDialog,focus:document.activeElement,epoch:accountEpoch};
  }
  function restorePreviousModal(){
    const previous=state.modal?.previous, saved=state.modal?.savedView;
    state.modal=previous||null;
    if(saved&&saved.epoch===accountEpoch){
      root.replaceChildren(...saved.nodes);
      state.pickerDialog=saved.picker;
      syncDialogFocus();saved.focus?.focus();hydrateAvatars();
    }else render();
  }
  let renderedContentKey="";
  function needsProfileCompletion(){return state.user?.profile_completion_required===true;}
  function requireProfileModal(){
    if(needsProfileCompletion()&&state.modal?.kind!=="account-profile")state.modal={kind:"account-profile",required:true};
  }
  const avatarPolicyChoices={none:"不做要求",recommend:"建议设置头像",required:"必须设置头像"};
  function avatarPromptRequired(){return state.modal?.kind==="avatar-policy"&&state.modal.required===true;}
  function dismissAvatarPrompt(){
    if(state.modal?.kind!=="avatar-policy"||avatarPromptRequired())return false;
    sessionStorage.setItem("rustdesk.console.avatar-recommend-dismissed",String(state.user?.id||""));
    state.modal=null;render();return true;
  }
  async function refreshAvatarPolicy(){
    if(state.avatarPolicyLoading||!state.token||!state.user||state.authorization||
      safeWebClientReturnPath(sessionStorage.getItem("rustdesk.console.return")))return;
    state.avatarPolicyLoading=true;
    const epoch=accountEpoch;
    try{
      const config=await request("/config/admin?avatar_policy=1");
      if(epoch!==accountEpoch)return;
      state.avatarPolicyUnavailable=!Object.prototype.hasOwnProperty.call(avatarPolicyChoices,config?.avatar_policy);
      state.config={...state.config,...config,avatar_policy:state.avatarPolicyUnavailable?"":config.avatar_policy};
    }catch{
      if(epoch===accountEpoch){state.avatarPolicyUnavailable=true;state.config={...state.config,avatar_policy:""};}
    }finally{
      if(epoch===accountEpoch){state.avatarPolicyLoading=false;state.avatarPolicyChecked=true;render();}
    }
  }
  function avatarPolicyNotice(){
    if(!state.avatarPolicyUnavailable)return "";
    return '<div class="warning avatar-policy-notice" role="status"><span>暂时无法读取头像策略。不影响当前登录，请手动重试确认。</span><button type="button" class="btn btn-sm avatar-policy-action" data-action="avatar-policy-retry" '+(state.avatarPolicyLoading?'disabled':'')+'>'+(state.avatarPolicyLoading?'正在重试…':'重试读取头像策略')+'</button></div>';
  }
  function requireAvatarPolicyModal(){
    if(!state.token||!state.user||state.connectionUnavailable||state.authorization||needsProfileCompletion()||
      safeWebClientReturnPath(sessionStorage.getItem("rustdesk.console.return"))||/^#\/(oauth\/|oidc\/complete)/.test(location.hash||""))return;
    if(state.modal&&state.modal.kind!=="avatar-policy")return;
    if(!Object.prototype.hasOwnProperty.call(state.config||{},"avatar_policy")||typeof state.user.avatar!=="string")return;
    if(state.avatarPolicyLoading)return;
    if(!state.avatarPolicyChecked){refreshAvatarPolicy();return;}
    const policy=state.config.avatar_policy,hasAvatar=!!safeAvatarURL(state.user.avatar);
    if(hasAvatar||!["recommend","required"].includes(policy)){
      if(state.modal?.kind==="avatar-policy")state.modal=null;
      return;
    }
    if(policy==="recommend"&&sessionStorage.getItem("rustdesk.console.avatar-recommend-dismissed")===String(state.user.id||""))return;
    if(state.modal?.kind!=="avatar-policy"||state.modal.required!==(policy==="required"))state.modal={kind:"avatar-policy",required:policy==="required"};
  }
  function render(preserveDialog=false){
    if(state.user&&!state.modal&&pendingEmailAddressLink){
      state.modal={kind:"email-address-link",token:pendingEmailAddressLink};
      pendingEmailAddressLink="";
    }
    requireProfileModal();
    requireAvatarPolicyModal();
    const contentKey=activeKey();
    const oldContent=root.querySelector(".main > .content");
    const contentScroll=renderedContentKey===contentKey?(oldContent?.scrollTop||0):0;
    const serverForm=state.page==="server"?document.getElementById("command-form"):null;
    const keptOverlay=preserveDialog&&state.modal?root.querySelector("#modal-overlay"):null;
    const keptPicker=preserveDialog?root.querySelector(".picker-overlay"):null;
    const pickerForm=keptPicker&&!keptOverlay?.contains(state.pickerDialog?.picker)?state.pickerDialog?.picker?.closest("form"):null;
    const active=document.activeElement,focusID=active?.id;
    const messageFocus=toastRegion?.contains(active)?active:null;
    const loginSubmitFocused=active?.matches?.("#login-form .login-submit");
    if(state.modal&&!root.querySelector("#modal-overlay")&&active?.dataset?.action)dialogOpener={id:focusID,action:active.dataset.action,record:active.dataset.id};
    const selection=active?.selectionStart,selectionEnd=active?.selectionEnd;
    const loginValues=!state.token&&root.querySelector("#login-form")?[root.querySelector("#username")?.value,root.querySelector("#password")?.value]:null;
    const restoreFocus=()=>{
      if(focusID){const node=document.getElementById(focusID);node?.focus?.();if(selection!=null)node?.setSelectionRange?.(selection,selectionEnd);}
      syncDialogFocus();
      if(messageFocus?.isConnected&&toastRegion?.contains(messageFocus))messageFocus.focus?.({preventScroll:true});
      else if(loginSubmitFocused)root.querySelector("#login-form .login-submit")?.focus({preventScroll:true});
    };
    if(state.page!=="clientBuilder"||!state.token||!state.user)clientInstallerFile=null;
    const fileInput=clientInstallerFile&&document.getElementById('client-local-file');
    if(!state.token||!state.user){avatarEditor?.close();avatarDirectory?.clear();login();
      if(loginValues){const user=document.getElementById("username"),password=document.getElementById("password");if(user)user.value=loginValues[0]||"";if(password)password.value=loginValues[1]||"";}
      renderedContentKey="";restoreFocus();return;
    }
    if(state.authorization){root.innerHTML=authorizationPage()+(needsProfileCompletion()?renderModal():"");restoreFocus();renderedContentKey="";return;}
    const oldScroll=root.querySelector(".side-scroll");
    if(oldScroll)state.navScroll=oldScroll.scrollTop;
    const tableOffsets=preserveDialog?Array.from(root.querySelectorAll?.(".table-scroll")||[],node=>node.scrollLeft):[];
    root.innerHTML=shell();
    if(keptOverlay)root.querySelector("#modal-overlay")?.replaceWith(keptOverlay);
    if(pickerForm?.id)document.getElementById(pickerForm.id)?.replaceWith(pickerForm);
    const nextServerForm=serverForm&&document.getElementById("command-form");
    if(nextServerForm&&nextServerForm!==serverForm&&serverForm.dataset?.commandId===nextServerForm.dataset?.commandId){
      nextServerForm.replaceWith(serverForm);
      updateServerActionButtons();
    }
    if(keptPicker&&state.pickerDialog?.picker?.isConnected)root.append(keptPicker);
    else if(keptPicker)state.pickerDialog=null;
    if(state.page==='clientBuilder'){
      if(fileInput?.files?.[0]===clientInstallerFile && fileInput)document.getElementById('client-local-file')?.replaceWith(fileInput);
      syncInstallerSource();
    }
    const newScroll=root.querySelector(".side-scroll");
    if(newScroll)newScroll.scrollTop=state.navScroll;
    hydrateAvatars();restoreFocus();
    const nextContent=root.querySelector(".main > .content");
    if(nextContent)nextContent.scrollTop=contentScroll;
    renderedContentKey=contentKey;
    if(tableOffsets.length)root.querySelectorAll?.(".table-scroll").forEach((node,index)=>{
      if(index<tableOffsets.length)node.scrollLeft=tableOffsets[index];
    });
  }
  function pushViewHash(hash){
    if(location.hash!==hash)window.history.pushState(null,"",hash);
  }
  const mobileNavViewport=window.matchMedia?.("(max-width:800px)");
  mobileNavViewport?.addEventListener?.("change",event=>{
    if(!event.matches&&state.mobile){state.mobile=false;render();}
  });
  function setMobileNavigation(open){
    if(open&&mobileNavViewport?.matches===false)return;
    state.mobile=open;
    render();
    if(!state.modal&&!state.pickerDialog)
      root.querySelector(open?"#mobile-nav-close":"#mobile-nav-toggle")?.focus({preventScroll:true});
  }
  function view(k,query=""){
    if(k==="devices"&&!available("devices"))k="mydevices";
    if(!available(k))return;
    clearTimeout(debounce);
    if(state.page==="server"&&k!=="server")resetServerQuery();
    if(k==="settings")resetSettingsLogTraversal();
    const wasMobileNavigation=state.mobile;
    state.page=k;if(k==="addressbooks")state.bookTab="entries";state.pageNo=1;state.query=query;state.sourceType="all";state.sourceId="0";state.mobile=false;state.modal=null;state.error="";
    pushViewHash("#/"+k+(query?"?search="+encodeURIComponent(query):""));
    if(!wasMobileNavigation)render();
    load();
    // load draws its loading shell synchronously; hand focus to that opener, not a transient shell.
    if(wasMobileNavigation&&!state.modal&&!state.pickerDialog)root.querySelector("#mobile-nav-toggle")?.focus({preventScroll:true});
  }
  const authorizationStorageKey="rustdesk.console.authorization";
  function authorizationRoute(value){
    const match=/^#?\/oauth\/(bind\/)?([A-Za-z0-9]{10,128})$/.exec(String(value||""));
    return match?{code:match[2],bind:!!match[1],path:"/oauth/"+(match[1]||"")+match[2]}:null;
  }
  function captureAuthorization(value=location.hash){
    const route=authorizationRoute(value);
    if(!route){
      if(String(value).startsWith("#/oauth/")){
        sessionStorage.removeItem(authorizationStorageKey);
        state.authorization={status:"invalid",error:"授权地址无效，请从 RustDesk 客户端重新发起登录。"};
      }
      return;
    }
    if(state.authorization?.path===route.path)return;
    state.authorization={...route,status:"loading",info:null,error:"",busy:false};
    sessionStorage.setItem(authorizationStorageKey,route.path);
    sessionStorage.removeItem("rustdesk.console.return");
  }
  function authorizationPage(){
    const auth=state.authorization,info=auth.info||{},done=auth.status==="success",cancelled=auth.status==="cancelled";
    const failed=["invalid","error"].includes(auth.status),loading=auth.status==="loading";
    const title=done?"客户端已获授权":cancelled?"已取消授权":failed?"暂时无法完成授权":auth.bind?"关联账户并登录":"允许此客户端登录？";
    const subtitle=done?"请返回 RustDesk，客户端将自动完成登录。":cancelled?"此请求已取消。需要登录时，请在客户端重新发起。":
      failed?auth.error:loading?"正在读取客户端的授权请求…":auth.bind?"将以下身份关联到当前账户，并继续原来的登录请求。":"确认下方设备由你操作，再授权它使用当前账户登录。";
    const account=state.user?.nickname||state.user?.username||"当前账户";
    const detailValue=(value,classes="")=>{const label=String(value||"未提供");return '<dd class="'+classes+'"'+(label.length>48?' tabindex="0" title="'+esc(label)+'"':"")+'>'+esc(label)+'</dd>';};
    const details=!done&&!cancelled&&!failed&&!loading?'<div class="authorization-account"><div class="user-identity">'+userIdentityContent(state.user?.id||state.user?.username,account,state.user?.username||"",{url:state.user?.avatar,byName:!state.user?.id})+'</div><button type="button" class="btn btn-sm" data-action="authorization-switch" '+(auth.busy?'disabled':'')+'>切换账户</button></div>'+
      '<dl class="authorization-details">'+(auth.bind?'<div><dt>身份认证服务</dt>'+detailValue(info.op)+'</div><div><dt>关联身份</dt>'+detailValue(info.name||info.username||info.email||"已验证的身份")+'</div>':"")+
      '<div><dt>设备名称</dt>'+detailValue(info.device_name)+'</div><div><dt>设备 ID</dt>'+detailValue(info.id,"authorization-device-id")+'</div><div><dt>操作系统</dt>'+detailValue(info.device_os)+'</div></dl>':"";
    const finish=done||cancelled;
    const controls=finish?'<button type="button" class="btn btn-primary" data-action="authorization-close">关闭此页面</button><button type="button" class="btn" data-action="authorization-exit">进入控制台</button>':
      failed?'<button type="button" class="btn" data-action="authorization-exit">返回控制台</button>'+(auth.code&&auth.status!=="invalid"?'<button type="button" class="btn btn-primary" data-action="authorization-retry">重新检查</button>':""):
      loading?'<span class="authorization-loading" role="status"><span class="spinner"></span> 正在读取请求</span>':
      '<button type="button" class="btn" data-action="authorization-cancel" '+(auth.busy?'disabled':'')+'>取消</button><button type="button" class="btn btn-primary" data-action="authorization-confirm" '+(auth.busy?'disabled':'')+'>'+(auth.busy?'正在处理…':auth.bind?'关联并继续登录':'确认授权')+'</button>';
    return '<main class="authorization-shell"><header class="authorization-header"><a href="#/overview" class="authorization-brand">'+brand()+'</a><span>账户授权</span></header>'+
      '<section class="authorization-card" aria-labelledby="authorization-title"><div class="authorization-icon '+(finish?'is-success':failed?'is-error':'')+'" aria-hidden="true">'+icon(done?'check':cancelled?'lock':failed?'alert':'monitor',32)+'</div>'+
      '<p class="eyebrow">RUSTDESK / '+(auth.bind?'ACCOUNT LINK':'CLIENT SIGN IN')+'</p><h1 id="authorization-title" tabindex="-1">'+title+'</h1><p class="authorization-intro" role="status" aria-live="polite">'+esc(subtitle)+'</p>'+details+
      (auth.error&&!failed?'<p class="warning" role="alert">'+esc(auth.error)+'</p>':"")+
      '<div class="authorization-actions">'+controls+'</div>'+
      (auth.closeBlocked?'<p class="authorization-note" role="status">浏览器未关闭此页面，请手动关闭标签页并返回 RustDesk。</p>':"")+
      (!finish&&!failed&&!loading?'<p class="authorization-note">仅授权你正在操作的设备。授权请求会在数分钟后失效。</p>':"")+'</section><footer class="authorization-footer">RustDesk Self-hosted Control Center</footer></main>';
  }
  async function loadAuthorization(){
    const auth=state.authorization;
    if(!auth?.code||auth.busy||["success","cancelled"].includes(auth.status))return;
    auth.status="loading";auth.error="";render();
    try{
      const info=await request("/oauth/info?code="+encodeURIComponent(auth.code));
      if(state.authorization!==auth)return;
      if(info.action!=="login"||(auth.bind?info.op==="webauth"||!info.can_bind:info.op!=="webauth")){
        auth.status="invalid";auth.error="此授权请求与当前页面不匹配，请重新发起登录。";
      }else{
        auth.info=info;auth.status=info.authorized?"success":"ready";
        if(info.authorized)sessionStorage.removeItem(authorizationStorageKey);
      }
    }catch(error){
      if(state.authorization!==auth)return;
      auth.status="error";auth.error=error.message;
    }
    if(state.authorization===auth)render();
  }
  async function resumeAuthorization(){
    if(needsProfileCompletion()){render();return true;}
    if(!state.authorization){
      const pending=authorizationRoute(sessionStorage.getItem(authorizationStorageKey));
      if(pending)captureAuthorization("#"+pending.path);
    }
    if(!state.authorization)return false;
    if(state.authorization.path&&location.hash!=="#"+state.authorization.path){
      window.history.replaceState(null,"",(location.pathname||"/_admin/")+"#"+state.authorization.path);
    }
    render();await loadAuthorization();return true;
  }
  async function confirmAuthorization(cancel=false){
    const auth=state.authorization;
    if(!auth||auth.status!=="ready"||auth.busy)return;
    auth.busy=true;auth.error="";render();
    try{
      const payload={code:auth.code};
      const result=cancel?await request("/oauth/cancel","POST",payload):auth.bind?await request("/oauth/bindConfirm","POST",payload):await request("/oauth/confirm","POST",payload);
      if(state.authorization!==auth)return;
      sessionStorage.removeItem(authorizationStorageKey);
      if(!cancel&&auth.bind&&result?.device_type==="webadmin"){
        const callbackEpoch=await completePendingOAuth({code:auth.code,returnTo:safeWebClientReturnPath(result.return_to)});
        if(callbackEpoch!==accountEpoch){if(state.authorization===auth&&state.ssoError)throw Error(state.ssoError);return;}
        const next=authorizationRoute(String(result.return_to||"").replace(/^\/_admin\/#/,""));
        state.authorization=null;
        if(next)captureAuthorization("#"+next.path);
        window.history.replaceState(null,"",(location.pathname||"/_admin/")+"#"+(next?next.path:"/overview"));
        await bootstrap();return;
      }
      auth.status=cancel?"cancelled":"success";
    }catch(error){if(state.authorization===auth)auth.error=error.message;}
    finally{if(state.authorization===auth){auth.busy=false;render();}}
  }
  async function exitAuthorization(){
    state.authorization=null;sessionStorage.removeItem(authorizationStorageKey);
    state.page="overview";location.hash="#/overview";render();
    if(state.user)await load();
  }
  function safeWebClientReturnPath(value){
    if(value==="/webclient2/")return value;
    if(!String(value||"").startsWith("/webclient2/?"))return "";
    const url=String(value),parts=url.split("?");
    if(parts.length!==2||parts[0]!=="/webclient2/")return "";
    const params=new URLSearchParams(parts[1]),keys=[...params.keys()];
    if(keys.some(key=>!["id","name"].includes(key)))return "";
    if(["id","name"].some(key=>params.getAll(key).length>1))return "";
    const id=(params.get("id")||"").trim();
    if(!id||id.length>128||/[\x00-\x1f]/.test(id))return "";
    const target=new URLSearchParams({id});
    const name=(params.get("name")||"").trim();
    if(name){
      if(name.length>160||/[\x00-\x1f]/.test(name))return "";
      target.set("name",name);
    }
    return "/webclient2/?"+target.toString();
  }
  function webClientReturnFromParams(params){
    if(params.get("return")!=="webclient2")return "";
    const id=params.get("id")||"";
    if(!id)return "/webclient2/";
    const target=new URLSearchParams({id});
    const name=params.get("name")||"";
    if(name)target.set("name",name);
    return safeWebClientReturnPath("/webclient2/?"+target.toString());
  }
  function returnToWebClient(){
    if(needsProfileCompletion()){render();return true;}
    const target=safeWebClientReturnPath(sessionStorage.getItem("rustdesk.console.return"));
    if(!target)return false;
    sessionStorage.removeItem("rustdesk.console.return");
    window.location.assign(target);
    return true;
  }
  function oauthCallbackDetails(){
    const hash=location.hash||"";
    if(!hash.startsWith("#/oidc/complete?"))return null;
    const params=new URLSearchParams(hash.slice("#/oidc/complete?".length));
    const code=params.get("code")||"";
    return {code:/^[A-Za-z0-9]{10,128}$/.test(code)?code:"",
      returnTo:webClientReturnFromParams(params),
      authorization:params.get("return")==="authorization"?authorizationRoute(params.get("authorization")):null};
  }
  function clearOAuthCallbackLocation(){
    if(!(location.hash||"").startsWith("#/oidc/complete?"))return;
    const clean=(window.location.pathname||"/_admin/")+(window.location.search||"")+"#/overview";
    try{
      if(typeof window.history?.replaceState!=="function")throw Error("History API unavailable");
      window.history.replaceState(null,"",clean);
    }catch{location.hash="#/overview";}
  }
  async function completePendingOAuth(callback){
    if(callback?.authorization)captureAuthorization("#"+callback.authorization.path);
    if(callback)clearOAuthCallbackLocation();
    const epoch=accountEpoch;
    const code=callback?callback.code:(!state.token?sessionStorage.getItem("rustdesk.console.oidc"):"");
    if(!code){
      if(callback){
        sessionStorage.removeItem("rustdesk.console.oidc");
        state.ssoError="单点登录回调缺少有效的授权状态，请重新选择登录方式。";
      }
      return;
    }
    if(callback)sessionStorage.setItem("rustdesk.console.oidc",code);
    try{
      const data=await request("/oidc/auth-query?code="+encodeURIComponent(code));
      if(typeof data?.token!=="string"||!data.token)throw Error("授权尚未完成，请确认已在身份认证页面完成登录。");
      setAccountToken(data.token);
      saveConsoleToken(data.token);
      sessionStorage.removeItem("rustdesk.console.oidc");
      if(callback?.returnTo)sessionStorage.setItem("rustdesk.console.return",callback.returnTo);
      state.ssoError="";return accountEpoch;
    }catch(error){
      if(epoch!==accountEpoch)return;
      state.ssoError="单点登录未能完成："+(error.message||"请求失败");
      if(error.apiCode||[400,401,403,404,410].includes(error.httpStatus)){
        sessionStorage.removeItem("rustdesk.console.oidc");
      }
    }
  }
  let pendingEmailAddressLink="";
  function captureEmailAddressLink(hash){
    if(!hash.startsWith("#/email-address?"))return false;
    const token=new URLSearchParams(hash.slice(hash.indexOf("?")+1)).get("token")||"";
    window.history.replaceState(window.history.state,"","#/overview");
    if(token.length>4096||!/^[-_A-Za-z0-9]+[.][-_A-Za-z0-9]+[.][-_A-Za-z0-9]+$/.test(token))return true;
    pendingEmailAddressLink=token;
    return true;
  }
  function addressLinkPreview(token){
    try{
      const s=token.split(".")[1].replace(/-/g,"+").replace(/_/g,"/");
      const decoded=new TextDecoder().decode(Uint8Array.from(atob(s),x=>x.charCodeAt(0)));
      const p=JSON.parse(decoded);
      if(typeof p.destination==="string"&&p.destination.length<=253&&["enroll-address","change-address"].includes(p.purpose))return p;
    }catch{}
    return {};
  }
  async function bootstrap(){
    captureAuthorization();
    const recoveryHash=location.hash||"";
    captureEmailAddressLink(recoveryHash);
    if(recoveryHash.startsWith("#/login?")){
      const params=new URLSearchParams(recoveryHash.slice(recoveryHash.indexOf("?")+1));
      const target=webClientReturnFromParams(params);
      if(target)sessionStorage.setItem("rustdesk.console.return",target);
    }
    if(recoveryHash.startsWith("#/invite?")){
      const token=new URLSearchParams(recoveryHash.slice(recoveryHash.indexOf("?")+1)).get("token");
      if(token){
        setAccountToken("");
        clearConsoleToken();
        state.modal={kind:"accept-invitation",token};
      }
    }
    if(recoveryHash.startsWith("#/password-reset?")){
      const token=new URLSearchParams(recoveryHash.slice(recoveryHash.indexOf("?")+1)).get("token");
      if(token){
        setAccountToken("");
        clearConsoleToken();
        state.modal={kind:"public-reset-password",token};
      }
    }
    const epoch=accountEpoch;
    try{const config=await request("/config/admin");if(epoch!==accountEpoch)return;state.config=config;}catch{if(epoch!==accountEpoch)return;state.config={};}
    const oauthEpoch=await completePendingOAuth(oauthCallbackDetails());
    if(epoch!==accountEpoch&&oauthEpoch!==accountEpoch)return;
    if(state.token){
      const currentEpoch=accountEpoch;
      try{
        const user=await request("/user/current");if(currentEpoch!==accountEpoch)return;state.user=user;
        const routes=Array.isArray(state.user.route_names)?state.user.route_names:[];
        state.isAdmin=routes.includes("*");
        state.connectionUnavailable=false;
        state.avatarPolicyChecked=false;
        saveConsoleToken(state.token);
      }catch(error){
        if(currentEpoch!==accountEpoch)return;
        if(error.apiCode===403||error.httpStatus===401||error.httpStatus===403){
          setAccountToken("");clearConsoleToken();
        }else{
          state.connectionUnavailable=true;
          render();
          return;
        }
      }
    }
    if(!state.token){const currentEpoch=accountEpoch;await getOptions();if(currentEpoch===accountEpoch)render();return;}
    if(await resumeAuthorization())return;
    if(returnToWebClient())return;
    const hash=location.hash.replace(/^#\/?/,"").split("?")[0];
    state.page=hash==="devices"&&!available(hash)?"mydevices":available(hash)?hash:"overview";
    const routeParams=new URLSearchParams((location.hash.split("?")[1]||""));
    state.query=routeParams.get("search")||"";
    const loadedEpoch=accountEpoch;render();await load();
    if(loadedEpoch!==accountEpoch)return;
    const entityType=routeParams.get("entity"),entityID=routeParams.get("value");
    if(state.user&&location.hash.replace(/^#\/?/,"").split("?")[0]===hash&&["device","user"].includes(entityType)&&entityID)await openEntityDetail(entityType,entityID,entityID);
  }
  async function getOptions(){
    const epoch=accountEpoch;
    try{const options=await request("/login-options");if(epoch!==accountEpoch)return;state.options=options;}catch{if(epoch!==accountEpoch)return;state.options={ops:[]};}
    if(state.options.need_captcha)await captcha();
  }
  async function captcha(){const epoch=accountEpoch;try{const result=await request("/captcha");if(epoch===accountEpoch)state.captcha=result.captcha;}catch{if(epoch===accountEpoch)state.captcha=null;}}
  async function handleLogin(form){
    const data=Object.fromEntries(new FormData(form).entries());data.platform="web";
    const epoch=accountEpoch;
    try{
      const result=await request("/login","POST",data);
      if(result?.type==="tfa_check"||result?.type==="email_check"){
        if(!result.secret||!result.user?.name)throw Error("双重认证请求不完整");
        state.modal={kind:"mfa-login",username:result.user.name,avatar:result.user.avatar,secret:result.secret,
          method:result.tfa_type||result.type};
        render();
        return;
      }
      if(!result||!result.token)throw Error("登录未返回访问令牌");
      setAccountToken(result.token);saveConsoleToken(result.token);
      state.user=result;state.isAdmin=Array.isArray(result.route_names)&&result.route_names.includes("*");
      if(await resumeAuthorization())return;
      if(returnToWebClient())return;
      state.page="overview";location.hash="#/overview";render();await load();toast("登录成功");
    }catch(e){if(epoch===accountEpoch){toast(e.message,true);await getOptions();if(epoch===accountEpoch)render();}}
  }
  function passkeyDisplayName(item){
    return item?.name==="新的 Passkey"?"通行密钥":item?.name||"通行密钥";
  }
  function passkeyMessage(err){
    return String(err?.message||"通行密钥操作失败，请重试").replace(/\bpasskeys?\b/gi,"通行密钥");
  }
  function passkeyAddedTime(item){
    const value=item?.created_at;
    if(typeof value==="number")return Number.isFinite(value)&&value>0?(value<1e12?value*1000:value):Infinity;
    if(typeof value!=="string"||!/^\d{4}-\d{2}-\d{2}[T ]\d{2}:\d{2}:\d{2}/.test(value))return Infinity;
    const time=Date.parse(value.replace(" ","T"));
    return Number.isFinite(time)?time:Infinity;
  }
  function orderedPasskeys(list){
    return [...list].sort((a,b)=>{
      const x=Number(a.last_used_at)||0,y=Number(b.last_used_at)||0;
      const unused=state.passkeySort==="unused";
      if(Boolean(x)!==Boolean(y))return unused?(x?1:-1):(x?-1:1);
      if(unused&&!x&&!y){
        const addedA=passkeyAddedTime(a),addedB=passkeyAddedTime(b);
        if(addedA!==addedB)return addedA<addedB?-1:1;
      }
      return ((state.passkeySort==="oldest"||unused)?x-y:y-x)||Number(b.id)-Number(a.id);
    });
  }
  function closePasskeyRename(){
    const id=state.passkeyRename;
    state.passkeyRename=null;state.passkeyRenameDraft=null;render();
    document.querySelector('[data-action="passkey-rename"][data-id="'+Number(id)+'"]')?.focus?.();
  }
  async function passkeyLogin(){
    if(!window.RustDeskPasskeys?.supported()){toast("请使用支持通行密钥的 HTTPS 浏览器",true);return;}
    const epoch=accountEpoch;
    try{
      const session=await request("/passkey/login/begin","POST",{});
      const credential=await window.RustDeskPasskeys.get(session.options);
      if(epoch!==accountEpoch)return;
      const result=await request("/passkey/login/finish","POST",{
        session_id:session.session_id,credential
      });
      if(!result?.token)throw Error("服务器没有返回登录令牌");
      setAccountToken(result.token);saveConsoleToken(result.token);
      state.user=result;state.isAdmin=Array.isArray(result.route_names)&&result.route_names.includes("*");
      if(await resumeAuthorization())return;
      if(returnToWebClient())return;
      state.page="overview";state.modal=null;location.hash="#/overview";
      render();await load();toast("通行密钥登录成功");
    }catch(err){if(epoch===accountEpoch)toast(err.name==="NotAllowedError"?"已取消通行密钥验证":passkeyMessage(err),true);}
  }
  async function passkeyRegister(){
    if(state.passkeyBusy)return;
    if(state.passkeys.length>=25){toast("已达到 25 把通行密钥上限，请先手动移除一把",true);return;}
    if(!window.RustDeskPasskeys?.supported()){toast("请通过 HTTPS 或 localhost 访问并使用支持通行密钥的浏览器",true);return;}
    const epoch=accountEpoch,name=String(document.getElementById("passkey-name")?.value||"").trim();
    if([...name].length>80){toast("通行密钥名称不能超过 80 个字符",true);return;}
    state.passkeyBusy=true;
    try{
      const session=await request("/passkey/register/begin","POST",{});
      if(epoch!==accountEpoch)return;
      const credential=await window.RustDeskPasskeys.create(session.options);
      if(epoch!==accountEpoch)return;
      await request("/passkey/register/finish","POST",{
        session_id:session.session_id,name,credential
      });
      if(epoch!==accountEpoch)return;
      const result=await request("/passkey/list");
      if(epoch!==accountEpoch)return;
      state.passkeys=result.list||[];state.passkeyDefaultName=result.default_name||"通行密钥";
      state.passkeyDraft=null;state.passkeysError="";
      render();toast("通行密钥已添加");
    }catch(err){if(epoch===accountEpoch)toast(err.name==="NotAllowedError"?"已取消添加通行密钥":passkeyMessage(err),true);}
    finally{if(epoch===accountEpoch)state.passkeyBusy=false;}
  }
  async function oidc(op){
    try{
      state.ssoError="";
      const returnTo=state.authorization?.path?"/_admin/#"+state.authorization.path:
        safeWebClientReturnPath(sessionStorage.getItem("rustdesk.console.return"));
      const result=await request("/oidc/auth","POST",{
        op,deviceInfo:{os:"web"},id:"webadmin",uuid:"",
        ...(returnTo?{return_to:returnTo}:{})
      });
      if(!result.url||!result.code)throw Error("无法启动单点登录");
      sessionStorage.setItem("rustdesk.console.oidc",result.code);
      window.location.assign(result.url);
    }catch(e){toast(e.message,true);}
  }
  async function logout(){
    const epoch=accountEpoch;
    try{await request("/logout","POST",{});}catch{}
    if(epoch!==accountEpoch)return;
    setAccountToken("");clearConsoleToken();localStorage.removeItem("access_token");
    const signedOutEpoch=accountEpoch;render();await getOptions();if(signedOutEpoch===accountEpoch)render();
  }
  async function load(){
    clearTimeout(debounce);
    const n=++seq,k=state.page,p=pages[activeKey()];
    state.loading=true;state.error="";
    state.sharedSourcesLoading=k==="shared";
    if(k==="shared")state.sharedSourcesError="";
    render(true);
    const next={},token=state.token,revision=avatarRevision;
    const current=()=>n===seq&&token===state.token;
    let sharedSourcesPending=null;
    try{
      if(k==="overview"){
        const reqs=[request(endpoint(state.isAdmin?"devices":"mydevices")+"/list?page=1&page_size=5&sort_by=last_online_time&sort_dir=desc")];
        reqs.push(state.isAdmin?request("/user/list?page=1&page_size=1"):request("/my/address_book/list?page=1&page_size=1"));
        reqs.push(state.isAdmin?request("/group/list?page=1&page_size=1&summary=0"):request("/contact/list"));
        const out=await Promise.allSettled(reqs);
        const val=i=>out[i].status==="fulfilled"?out[i].value:{};
        const contacts=val(2);
        const people=out[2].status==="fulfilled"&&!state.isAdmin?
          new Set([...(contacts.incoming||[]),...(contacts.outgoing||[])].map(user=>user.user_id)).size:undefined;
        next.metrics={devices:val(0).total,users:val(1).total,groups:state.isAdmin?val(2).total:people,recent:val(0).list||[],failed:{devices:out[0].status==="rejected",users:out[1].status==="rejected",groups:out[2].status==="rejected"}};
      }else if(k==="contacts"){
        next.contacts=await request("/contact/list");
      }else if(k==="shared"){
        const q=new URLSearchParams({page:state.pageNo,page_size:state.pageSize,search:state.query,source_type:state.sourceType,source_id:state.sourceId});
        const order=state.sort[k];if(order?.key){q.set("sort_by",order.key);q.set("sort_dir",order.dir===-1?"desc":"asc");}
        const devicesPending=request("/shared_devices/list?"+q.toString());
        sharedSourcesPending=request("/shared_devices/sources").then(sources=>{
          if(!current())return;
          state.groups=sources?.sources||[];state.sharedSourcesError="";
        },error=>{
          if(!current())return;
          state.sharedSourcesError=error?.message||"无法读取共享来源";
        }).then(()=>{
          if(!current())return;
          state.sharedSourcesLoading=false;
          if(!state.loading)render(true);
        });
        const devices=await devicesPending;
        next.rows=devices.list||[];next.total=devices.total||0;
      }else if(k==="push"){
        const [destinations,catalog,history,keys]=await Promise.all([
          request("/push/channels"), request("/push/events"),
          request("/push/history?"+addLogDates(new URLSearchParams({page:state.pageNo,page_size:state.pageSize}),k).toString()),
          request("/push/stream-keys")
        ]);
        next.pushStreamKeys=keys.list||[];
        next.pushChannels=destinations.list||[];
        next.pushEvents=catalog||[];
        next.pushHistory=history.list||[];
        next.pushTotal=history.total||0;next.total=next.pushTotal;
      }else if(k==="profile"){
        const results=await Promise.all([request("/mfa/status"),request("/mfa/email/status"),request("/user/current").catch(()=>state.user)]);
        next.user=results[2];
        next.mfa=results[0];
        next.emailVerification=results[1];
        try{
          const passkeys=await request("/passkey/list");
          next.passkeys=passkeys.list||[];next.passkeyDefaultName=passkeys.default_name||"通行密钥";next.passkeysError="";
        }catch(err){next.passkeys=[];next.passkeysError=passkeyMessage(err);}
      }else if(k==="mail"){
        next.mail=await request("/mail/settings");
      }else if(k==="clientBuilder"){
        let versionsFailed=false,serverConfigFailed=false;
        const [profiles,tasks,versions,serverConfig]=await Promise.all([
          request("/client_builder/profiles?"+new URLSearchParams({page:state.clientProfilePageNo,page_size:state.pageSize})),
          request("/client_builder/tasks?"+addLogDates(new URLSearchParams({page:state.clientTaskPageNo,page_size:state.pageSize}),k)),
          request("/client_builder/versions").catch(()=>{versionsFailed=true;return {list:[]};}),
          request("/config/server").catch(()=>{serverConfigFailed=true;return {};})
        ]);
        next.clientServerDefaults={
          host:String(serverConfig.id_server||"").trim(),
          public_key:String(serverConfig.key||"").trim(),
          api_server:String(serverConfig.api_server||window.location?.origin||"").trim(),
          relay_server:String(serverConfig.relay_server||"").trim()
        };
        next.clientProfiles=profiles.list||[];next.clientProfilesTotal=profiles.total||0;
        next.clientTasks=tasks.list||[];next.clientTasksTotal=tasks.total||0;
        next.clientVersions=Array.isArray(versions.list)?versions.list:[];
        next.clientVersionsFailed=versionsFailed;next.clientServerDefaultsFailed=serverConfigFailed;
      }else if(k==="notifications"){
        const [config,history]=await Promise.all([
          request("/notification/settings"),
          request("/notification/list?"+addLogDates(new URLSearchParams({page:state.pageNo,page_size:state.pageSize,
            ...(state.sort[k]?.key?{sort_by:state.sort[k].key,sort_dir:state.sort[k].dir===-1?"desc":"asc"}:{})}),k).toString())
        ]);
        next.notifications=config;
        next.rows=history.list||[];next.total=history.total||0;
      }else if(k==="retention"){
        next.retention=await request("/audit/retention");
      }else if(k==="settings"){
        const now=Date.now(),historyRange=dateBoundsForLog("settings",now),outboxRange=dateBoundsForLog("settingsOutbox",now);
        const [settings,overview,history,failed]=await Promise.all([
          request("/settings/effective"),request("/settings/overview"),
          request("/settings/history?"+settingsLogCursorParams("settings",historyRange)),request("/settings/outbox?"+settingsLogCursorParams("settingsOutbox",outboxRange))
        ]);
        next.settings=settings;next.settingsOverview=overview;
        next.settingsHistory=history.list||[];next.settingsFailed=failed.list||[];next.settingsLogCursors={settings:settingsLogCursorResult("settings",history,historyRange),settingsOutbox:settingsLogCursorResult("settingsOutbox",failed,outboxRange)};
      }else if(k==="server"){
        next.server=await request("/config/server");
      }else if(p.endpoint){
        const q=new URLSearchParams({page:state.pageNo,page_size:state.pageSize});
        if(p.search&&state.query)q.set(p.search,state.query);
        const order=state.sort[activeKey()];if(order?.key){q.set("sort_by",order.key);q.set("sort_dir",order.dir===-1?"desc":"asc");}
        const result=await request(endpoint(activeKey())+"/list?"+addLogDates(q,k).toString());
        next.rows=result.list||[];next.total=result.total||0;
      }
    }catch(e){next.error=e.message;next.rows=[];next.total=0;}
    if(n!==seq||token!==state.token)return;
    if(!next.error){
      const clampPage=(page,total)=>Math.min(page,Math.max(1,Math.ceil(total/state.pageSize)));
      let reload=false;
      for(const [key,total] of [["pageNo",next.total],["clientProfilePageNo",next.clientProfilesTotal],["clientTaskPageNo",next.clientTasksTotal]]){
        if(total===undefined)continue;
        const valid=clampPage(state[key],total);
        if(valid!==state[key]){state[key]=valid;reload=true;}
      }
      if(reload)return load();
    }
    if(next.user&&avatarRevision!==revision)next.user={...next.user,avatar:state.user.avatar};
    Object.assign(state,next);
    const refresh=promise=>promise.then(changed=>{
      if(changed&&current())render(true);
    });
    const pending=[];
    if(p?.columns||p?.fields)pending.push(refresh(loadPageReferences(p)));
    pending.push(refresh(loadGeoIPLocations()));
    if(sharedSourcesPending)pending.push(sharedSourcesPending);
    state.loading=false;render(true);
    await Promise.all(pending);
  }
  function metric(name,value,ic,identity=""){
    const text='<div class="metric-value">'+esc(value===undefined?"—":value)+'</div><div class="metric-label">'+esc(name)+'</div>';
    return '<div class="metric"><span class="metric-icon">'+icon(ic)+'</span>'+
      (identity?'<div class="metric-identity">'+identity+'<div class="metric-identity-text">'+text+'</div></div>':text)+'</div>';
  }
  function overview(){
    const m=state.metrics||{};
    const shortcuts=["mydevices","shared","contacts",state.isAdmin?"devices":"mygroups"];
    const quick=shortcuts.map(k=>'<button type="button" data-view="'+k+'" class="quick-card"><span class="quick-icon">'+icon(pages[k].icon,21)+'</span><strong class="quick-label">'+esc(pages[k].name)+'</strong><span class="quick-arrow">'+icon("arrow",17)+'</span></button>').join("");
    const failed=m.failed||{};
    const hasFailure=Object.values(failed).some(Boolean);
    const reading=state.loading||state.metrics===null;
    const value=key=>reading?"…":failed[key]?"读取失败":m[key];
    const recent=(m.recent||[]).map(x=>'<div class="status-row recent-device-row"><div class="recent-device-identity">'+entityLink("device",x.id,[x.alias,x.hostname].map(v=>String(v||"").trim()).find(v=>v&&v!==x.id)||"未设置设备名称",true,x.id)+'</div><span class="pill muted recent-device-time">'+date(x.last_online_time)+'</span></div>').join("")||'<div class="empty">暂无设备</div>';
    const recentStatus=reading?'<div class="empty" role="status">正在读取设备…</div>':failed.devices?'<div class="empty" role="status">设备读取失败，请手动重试。</div>':recent;
    return pageHeading("控制台概览","一个统一的空间，用于管理远程设备与共享关系。",hasFailure&&!reading?button("重试","refresh",true):"")+
      '<div class="metric-grid">'+metric("设备数量",value("devices"),"monitor")+metric(state.isAdmin?"用户数量":"地址簿条目",value("users"),"users")+metric(state.isAdmin?"用户分组":"联系人数量",value("groups"),"layers")+metric("当前账户",state.user.username,"shield",userAvatar(state.user.id||state.user.username,state.user.username,"",{url:state.user.avatar,byName:!state.user.id}))+'</div>'+
      '<div class="two-cols"><section class="panel"><div class="panel-header"><div><h2 class="panel-title">快速访问</h2><p class="panel-sub">常用管理功能</p></div></div><div class="quick-grid">'+quick+'</div></section><section class="panel"><div class="panel-header"><div><h2 class="panel-title">最近出现的设备</h2><p class="panel-sub">按最后活动时间显示</p></div><button data-view="'+(state.isAdmin?"devices":"mydevices")+'" class="btn btn-sm">查看全部</button></div><div class="tips">'+recentStatus+'</div></section></div>';
  }
  function rowIdentifier(row){return String(row.row_id===undefined?row.id:row.row_id);}
  function rowActions(row){
    const p=pages[activeKey()];
    if(state.page==="trash")return '<button type="button" class="btn btn-sm" data-action="trash-restore" data-id="'+esc(row.row_id)+'">恢复</button>'+
      '<button type="button" class="btn btn-sm btn-danger" data-action="trash-purge" data-id="'+esc(row.row_id)+'">彻底删除</button>';
    if(state.page==="invitations"){
      if(row.accepted_at)return '<span class="pill good">已接受</span>';
      if(row.revoked_at)return '<span class="pill muted">已撤销</span>';
      return '<button class="btn btn-sm btn-danger" data-action="invitation-revoke" data-id="'+esc(row.id)+'">撤销邀请</button>';
    }
    if(state.page==="connections"&&!canPageAction("connections","edit"))return "";
    if(state.page==="connections")return '<button type="button" class="btn btn-sm" data-action="audit-note" data-id="'+esc(row.id)+'">编辑备注</button>';
    if(state.page==="notifications"){
      return row.status==="failed"&&canPageAction("notifications","edit")?
        '<button type="button" class="btn btn-sm" data-action="notification-retry" data-id="'+esc(row.id)+'">重新发送</button>':"";
    }
    if(state.page==="apiTokens"){
      if(!row.revoked_at&&(!canPageAction("apiTokens","delete")||(row.owner_is_admin&&!state.isAdmin)))return "";
      return row.revoked_at?'<span class="pill muted">已撤销</span>':
        '<button type="button" class="btn btn-sm btn-danger" data-action="revoke-api-token" data-id="'+esc(row.id)+'">撤销令牌</button>';
    }
    if(state.page==="activeSessions"&&!canPageAction("activeSessions","edit"))return "";
    if(["activeSessions","myactiveSessions"].includes(state.page))return '<button type="button" class="btn btn-sm btn-danger" data-action="session-disconnect" data-id="'+esc(row.conn_id)+'" data-device="'+esc(row.device_id)+'">结束连接</button>';
    if(state.page==="sessions"&&row.owner_is_admin&&!state.isAdmin)return "";
    if(["sessions","mysessions"].includes(state.page))return '<button type="button" class="btn btn-sm btn-danger" data-action="session-revoke" data-id="'+esc(row.id)+'">结束登录</button>';
    if(state.page==="deployed"&&!canPageAction("deployed","edit"))return "";
    if(state.page==="deployed")return '<button type="button" class="btn btn-sm" data-action="deployment-toggle" data-id="'+esc(row.id)+'">'+(row.status==="approved"?"撤销部署":"恢复部署")+"</button>";
    if(p.readonly)return "";
    const id=esc(rowIdentifier(row));
    let out=["mydevices","shared"].includes(state.page)?'<button type="button" class="btn btn-sm btn-primary" data-action="device-connect" data-device-id="'+esc(row.id)+'" data-device-name="'+esc(row.alias||row.hostname||"")+'">连接设备</button>':"";
    if(state.page==="users"&&row.is_admin&&!state.isAdmin)return "";
    const personalManager=state.page!=="mygroups"||canManagePersonalGroup(row);
    const editable=personalManager&&(pages[state.page]?.admin?canPageAction(state.page,"edit"):true);
    if(state.page==="shared")return out;
    if(editable)out+='<button class="btn btn-sm" data-action="edit" data-id="'+id+'">编辑</button>';
    if(state.page==="devices"&&(state.isAdmin||hasPrivilege("devices.transfer"))){
      out+='<button class="btn btn-sm" data-action="transfer-device" data-id="'+id+'">转移设备</button>';
    }

    if(state.page==="devicegroups"&&canPageAction("devices","view"))out+='<button class="btn btn-sm btn-primary" data-action="device-group-devices" data-id="'+id+'">管理设备</button>';
    if(state.page==="groups"||state.page==="mygroups"){out+='<button class="btn btn-sm" data-action="members" data-id="'+id+'">'+(personalManager?"成员":"查看成员")+'</button>';if(row.type===3)out+='<button class="btn btn-sm" data-action="anchors" data-id="'+id+'">公共成员</button>';if(canManageGroupRoles(row,state.page==="mygroups"))out+='<button class="btn btn-sm" data-action="group-administrators" data-id="'+id+'">管理员</button>';}
    const deletable=personalManager&&(pages[state.page]?.admin?canPageAction(state.page,"delete"):true);
    if(deletable)out+='<button class="btn btn-sm btn-danger" data-action="delete" data-id="'+id+'">删除</button>';
    return out;
  }
  function tableColumnWidth(key,label,page){
    const deviceIDPages=new Set(["devices","mydevices","shared","addressbooks","trash"]);
    const widths={
      id:deviceIDPages.has(page)?164:78,
      member_count:94,device_count:94,anchor_count:108,personal_role:108,policy_name:190,control_role_name:180,
      auto_register:106,pkce_enable:94,is_admin:110,
      device_id:200,peer_id:176,from_peer:176,
      device_uuid:176,conn_id:145,conn_audit_ref:190,
      direction:80,type:128,rule:136,status:130,enabled:126,
      name:180,alias:162,hostname:168,nickname:164,
      username:170,owner_username:178,from_account:178,to_account:178,
      account:160,email:236,sender_email:226,
      from_name:174,from_device_name:174,to_device_name:174,
      from_user_id:160,to_user_id:160,owner_user_id:160,
      user_id:136,group_id:140,collection_id:142,policy_id:158,
      client_ip:224,last_online_ip:224,source_ip:224,ip:224,login_ip:224,
      created_at:138,deleted_at:138,updated_at:138,last_online_time:138,
      last_used_at:138,expires_at:138,completed_at:138,delivered_at:138,
      os:140,platform:160,method:116,primary_auth:152,two_factor:148,
      path:270,info:272,note:250,remark:240,description:260,
      sources:230,issuer:262,permissions:250,
      id_whitelist:250,ip_whitelist:250,source_type:164,target_type:164,
      target_id:160,source_id:160,scope_type:166,scope_id:145,
      event_type:178,recipients:220,last_error:250,
      auto_group_ids:190,trust_duration_days:195,
      oauth_type:138,op:172,typ:150
    };
    const labelWidth=Array.from(label).reduce((sum,char)=>
      sum+(char.charCodeAt(0)>255?13:7),0)+36;
    return Math.max(widths[key]||144,Math.min(300,labelWidth));
  }
  function deviceTableStack(row,key,nameKey){
    return deviceReference(row,key,row[key],nameKey);
  }
  function table(p,rows,emptyHint=null){
    if(state.loading)return '<div class="loading-table"><span class="spinner"></span>正在读取数据…</div>';
    if(state.error){
      const isDateLog=p.readonly&&dateFilteredLogs.has(state.page);
      return '<div class="empty"'+(isDateLog?' role="alert"':'')+'>'+icon("info",32)+'<h3>读取数据失败</h3><p>'+
        esc(state.error)+'</p>'+(isDateLog?'<p>请重新应用日期范围，或选择全部日期后重试。</p>':'')+'</div>';
    }
    if(!rows.length)return '<div class="empty">'+icon("info",32)+'<h3>'+esc(emptyHint?.[0]||"暂无记录")+'</h3><p>'+esc(emptyHint?.[1]||"请调整筛选条件或创建新的记录。")+'</p></div>';
    const allCols=p.columns||[];
    const pairCandidates={...deviceNamePairs};
    if(deviceRowPages.has(state.page))pairCandidates.id="alias";
    const stackColumn=new Map(Object.entries(pairCandidates).filter(([idKey,nameKey])=>
      allCols.some(([key])=>key===idKey)&&
      (allCols.some(([key])=>key===nameKey)||deviceReferenceFields.has(idKey)||idKey==="id")));
    const pairedNames=new Set(stackColumn.values());
    if(deviceRowPages.has(state.page))pairedNames.add("hostname");
    const desktopCols=allCols.filter(([key])=>!pairedNames.has(key));
    const actions=rows.map(row=>rowActions(row));
    const viewport=Number(window.innerWidth)||1440;
    const contentElement=document.querySelector(".content");
    const contentStyle=contentElement&&window.getComputedStyle?window.getComputedStyle(contentElement):null;
    const contentPadding=contentStyle?(parseFloat(contentStyle.paddingLeft)||0)+(parseFloat(contentStyle.paddingRight)||0):0;
    const availableWidth=Math.max(630,contentElement?contentElement.clientWidth-contentPadding-2:
      viewport-(viewport>1190?252:222)-(viewport>1190?68:44));
    const hasDeviceLabels=deviceRowPages.has(state.page)&&rows.some(row=>{
      const alias=String(row.alias||"").trim(),hostname=String(row.hostname||"").trim();
      return alias&&hostname&&alias!==hostname&&hostname!==String(row.id||"");
    });
    const widths=desktopCols.map(([key,label])=>{
      const saved=Number(state.tableWidths[state.page]?.[key]);
      if(key==="id"&&!deviceRowPages.has(state.page))return Number.isFinite(saved)&&saved>=70&&saved<=116?saved:78;
      if(Number.isFinite(saved)&&saved>=84&&saved<=720)return saved;
      const width=tableColumnWidth(key,label,state.page);
      if(dateTimeFields.has(key))return Math.max(130,Math.min(166,width));
      if(key==="id"&&deviceRowPages.has(state.page))return hasDeviceLabels?258:192;
      if(key==="os")return Math.max(196,Math.round(width*.76));
      if(key==="platform")return Math.max(170,Math.round(width*.76));
      return key==="direction"?62:stackColumn.has(key)?156:Math.max(100,Math.round(width*.76));
    });
    const priorities=desktopCols.map(([key],index)=>{
      const important=new Set(["id","device_id","peer_id","alias","hostname","username","nickname","name","member_count","device_count","policy_name","control_role_name","display_name","auto_register","to_account","from_account","from_peer","to_device_name","from_device_name",
        "last_online_time","last_online_ip","ip","os","status","group_id","email","created_at","last_seen_at",
        "conn_id","owner_username","account","requested_by","target_id","address","client","platform",
        "active","current","expired_at","login_ip"]);
      const participantPages=new Set(["myconnections","connections","mytransfers","transfers"]);
      const participantColumns=["from_peer","peer_id","from_account","to_account","direction","created_at"];
      const participantRank=participantPages.has(state.page)?participantColumns.indexOf(key):-1;
      return (index===0?1000:participantRank>=0?300-participantRank*12:important.has(key)?120:40)-(index*.1);
    });
    const ordered=desktopCols.map((_,i)=>i).sort((a,b)=>priorities[b]-priorities[a]);
    const actionSizes=actions.map(markup=>{
      const names=[...markup.matchAll(/<button\b[^>]*>([\s\S]*?)<\/button>/g)]
        .map(m=>m[1].replace(/<[^>]*>/g,"").trim());
      const buttons=names.reduce((sum,name)=>sum+Math.max(38,
        Math.ceil(Array.from(name).reduce((width,char)=>width+(char.codePointAt(0)>255?13:7),0)+18)),0);
      return buttons+Math.max(0,names.length-1)*5+24;
    });
    const baseActionWidth=Math.max(90,...actionSizes);
    const needsDetails=!state.showAllColumns[state.page]&&
      widths.reduce((sum,width)=>sum+width,baseActionWidth)>availableWidth;
    const actionWidth=Math.min(460,baseActionWidth+(needsDetails?80:0));
    const selected=new Set();
    let needed=actionWidth;
    if(state.showAllColumns[state.page]){
      desktopCols.forEach((_,i)=>selected.add(i));
    }else{
      for(const i of ordered){
        if(selected.size>0&&needed+widths[i]>availableWidth){
          const deficit=Math.ceil(needed+widths[i]-availableWidth);
          const shrinkable=[...selected].map(index=>{
            const key=desktopCols[index][0];
            const minimum=key==="id"?(deviceRowPages.has(state.page)?156:74):
              dateTimeFields.has(key)?130:key==="os"?190:key==="status"?108:widths[index];
            return {index,capacity:Math.max(0,widths[index]-minimum)};
          }).filter(item=>item.capacity>0).sort((a,b)=>b.capacity-a.capacity);
          if(deficit>130||shrinkable.reduce((sum,item)=>sum+item.capacity,0)<deficit)continue;
          let rest=deficit;
          for(const {index,capacity} of shrinkable){
            const reduction=Math.min(rest,capacity);
            widths[index]-=reduction;needed-=reduction;rest-=reduction;
            if(rest===0)break;
          }
        }
        selected.add(i);needed+=widths[i];
      }
      if(!selected.size)selected.add(0);
    }
    const visible=desktopCols.filter((_,i)=>selected.has(i));
    const hidden=desktopCols.filter((_,i)=>!selected.has(i));
    const hasActions=actions.some(Boolean)||hidden.length>0;
    const actionSize=hasActions?actionWidth:0;
    const fittedWidths=widths.slice();
    if(viewport>900&&!state.showAllColumns[state.page]){
      let remaining=Math.max(0,availableWidth-actionSize-visible.reduce(
        (sum,col)=>sum+fittedWidths[desktopCols.indexOf(col)],0));
      const expandable=desktopCols.map(([key],index)=>({key,index})).filter(({key,index})=>
        selected.has(index)&&["device_id","name","display_name","username","nickname","policy_name","control_role_name","issuer","alias","hostname","os","platform","last_online_ip","ip","owner_username","sources","note","remark","description","email","path","info"].includes(key));
      const preferredMaximum=key=>key==="device_id"?320:
        ["os","platform"].includes(key)?240:
        ["last_online_ip","ip"].includes(key)?245:360;
      for(let round=0;round<5&&remaining>0;round++){
        const eligible=expandable.filter(({key,index})=>
          fittedWidths[index]<preferredMaximum(key));
        if(!eligible.length)break;
        const share=Math.max(1,Math.ceil(remaining/eligible.length));
        for(const {key,index} of eligible){
          const extra=Math.min(remaining,share,preferredMaximum(key)-fittedWidths[index]);
          fittedWidths[index]+=extra;remaining-=extra;
        }
      }
      if(remaining>0){
        const preferred=["name","display_name","email","username","nickname","policy_name","control_role_name","issuer","description","note","remark","path","info","hostname","device_id"];
        const recipient=preferred.map(key=>desktopCols.findIndex((col,i)=>col[0]===key&&selected.has(i)))
          .find(index=>index>=0);
        const fallback=visible.map(col=>desktopCols.indexOf(col)).find(index=>
          desktopCols[index][0]!=="id"&&!dateTimeFields.has(desktopCols[index][0]));
        const index=recipient===undefined?fallback:recipient;
        if(index!==undefined)fittedWidths[index]+=remaining;
      }
    }
    const tableMinWidth=visible.reduce((sum,col)=>sum+fittedWidths[desktopCols.indexOf(col)],actionSize);
    const order=tableSortOrder(activeKey());
    const computedColumns=new Set(["member_count","device_count","anchor_count","personal_role","policy_name","control_role_name"]);
    const sortableColumns=allCols.filter(([key])=>!computedColumns.has(key));
    const colgroup='<colgroup>'+visible.map(col=>'<col data-column="'+esc(col[0])+'" style="width:'+fittedWidths[desktopCols.indexOf(col)]+'px">').join("")+
      (hasActions?'<col style="width:'+actionSize+'px">':"")+'</colgroup>';
    const th=visible.map(([key,label])=>'<th scope="col" data-column="'+esc(key)+'" aria-sort="'+
      (order.key===key?(order.dir===1?"ascending":"descending"):"none")+
      '" title="'+esc(label)+'"><button type="button" class="sort-heading" data-action="sort-table" data-column="'+esc(key)+'" '+
      (computedColumns.has(key)?'disabled aria-label="统计信息"':'')+'>'+
      esc(stackColumn.has(key)?(key==="from_peer"?"连接方设备":key==="peer_id"?"被连接设备":key==="device_id"&&loginSessionPages.has(state.page)?"客户端标识":key==="device_id"&&["activeSessions","myactiveSessions"].includes(state.page)?"被连接设备":label):label)+'<span aria-hidden="true">'+(computedColumns.has(key)?"":order.key===key?(order.dir===1?"▲":"▼"):"↕")+'</span></button>'+
      '<span class="column-resize-handle" data-column="'+esc(key)+'" role="separator" tabindex="0" aria-orientation="vertical" aria-label="调整'+esc(label)+'列宽" title="拖动调整列宽，双击自动适应内容；方向键可微调"></span></th>').join("");
    const multiline=new Set(["os","platform","note","remark","info","description","sources","permissions",
      "id_whitelist","ip_whitelist","last_error","last_online_ip","ip","source_ip","client_ip","login_ip",
      "email","hostname","issuer","path","device_uuid","from_account","to_account"]);
    const trs=rows.map((row,index)=>{
      const cells=visible.map(([key])=>{
        const first=key===desktopCols[0][0];
        return '<td data-column="'+esc(key)+'" class="'+(multiline.has(key)?"cell-multiline ":"")+
          (first?"cell-primary ":"")+(dateTimeFields.has(key)?"cell-date-time ":"")+(stackColumn.has(key)?"cell-device-stack":"")+'" title="'+
          esc(stackColumn.has(key)?[row[stackColumn.get(key)],key==="id"?row.hostname:"",row[key]].filter(Boolean).join(" · "):columnTitle(key,row[key]))+
          '"><span class="'+(first?"cell-title":"")+
          '">'+(stackColumn.has(key)?deviceTableStack(row,key,stackColumn.get(key)):colValue(row[key],key,row))+'</span></td>';
      }).join("");
      const detail=hidden.length?'<button type="button" class="btn btn-sm" data-action="table-details" data-row="'+index+'" aria-expanded="false">查看详情</button>':"";
      const main='<tr>'+cells+(hasActions?'<td class="cell-actions"><div class="cell-action-list">'+actions[index]+detail+'</div></td>':"")+'</tr>';
      const expanded=hidden.length?'<tr class="table-detail-row" data-details-row="'+index+'" hidden><td colspan="'+
        (visible.length+(hasActions?1:0))+'"><dl class="table-detail-grid">'+hidden.map(([key,label])=>
          '<div><dt>'+esc(label)+'</dt><dd>'+colValue(row[key],key,row)+'</dd></div>').join("")+'</dl></td></tr>':"";
      return main+expanded;
    }).join("");
    const mobileCols=allCols.filter(([key])=>!pairedNames.has(key));
    const primaryKey=["groups","mygroups","devicegroups","collections","tags","oauth","users"].includes(state.page)?
      mobileCols.find(([key])=>["name","display_name","username"].includes(key))?.[0]:mobileCols[0][0];
    const primaryColumn=mobileCols.find(([key])=>key===primaryKey)||mobileCols[0];
    const mobileDetails=mobileCols.filter(([key])=>key!==primaryColumn[0]);
    const mobile=rows.map((row,index)=>'<article class="mobile-item"><div class="mobile-title">'+
      colValue(row[primaryColumn[0]],primaryColumn[0],row)+'</div><dl>'+mobileDetails.map(([key,label])=>
      '<dt>'+esc(label)+'</dt><dd>'+colValue(row[key],key,row)+'</dd>').join("")+
      '</dl>'+(actions[index]?'<div class="mobile-actions">'+actions[index]+'</div>':"")+
      '</article>').join("");
    const hiddenDefault=defaultDescendingLogTables.has(activeKey())&&!state.sort[activeKey()]&&!sortableColumns.some(([key])=>key===order.key);
    const hiddenDefaultOption=hiddenDefault?'<option value="" selected disabled>默认排序（编号降序）</option>':"";
    const mobileSort='<div class="mobile-sort"><label for="mobile-sort-column">按列排序</label><select id="mobile-sort-column" aria-label="排序字段">'+hiddenDefaultOption+
      sortableColumns.map(([key,label])=>'<option value="'+esc(key)+'" '+((order.key||sortableColumns[0][0])===key?"selected":"")+'>'+esc(label)+'</option>').join("")+
      '</select><button type="button" class="btn btn-sm" data-action="mobile-sort-dir"'+(hiddenDefault?' disabled':"")+'>'+(order.dir===-1?"降序 ▼":"升序 ▲")+'</button></div>';
    const expandedActions=hidden.length?'<button type="button" class="btn btn-sm" data-action="table-columns">'+
      (state.showAllColumns[state.page]?"按窗口宽度显示":"显示全部列")+'</button>':state.showAllColumns[state.page]?
      '<button type="button" class="btn btn-sm" data-action="table-columns">按窗口宽度显示</button>':"";
    const sortSelect=hidden.length?'<label class="table-sort-label">排序字段 <select id="table-sort-column" aria-label="排序字段">'+hiddenDefaultOption+
      sortableColumns.map(([key,label])=>'<option value="'+esc(key)+'" '+(order.key===key?"selected":"")+'>'+esc(label)+'</option>').join("")+'</select></label>':"";
    const hint='<div class="table-scroll-hint"><span>点击列标题排序，拖动标题右侧边缘调整列宽。双击边缘可自动适应内容。</span>'+
      '<button type="button" class="btn btn-sm" data-action="table-autofit">根据内容调整列宽</button>'+sortSelect+expandedActions+'</div>';
    return '<div class="table-scroll" role="region" aria-label="'+esc(p.name||"数据")+
      '数据表" tabindex="0"><table class="data-table" style="--table-min-width:'+tableMinWidth+'px">'+
      colgroup+'<thead><tr>'+th+(hasActions?'<th scope="col">操作</th>':"")+
      '</tr></thead><tbody>'+trs+'</tbody></table></div>'+hint+
      mobileSort+'<div class="mobile-list">'+mobile+'</div>';
  }
  function updateTableColumnWidth(column,requested,persist=true){
    const table=document.querySelector(".table-scroll .data-table");
    if(!table)return;
    const cols=[...table.querySelectorAll("colgroup col")];
    const col=cols.find(item=>item.dataset.column===column);
    if(!col)return;
    const width=Math.max(84,Math.min(720,Math.round(Number(requested)||0)));
    col.style.width=width+"px";
    const total=cols.reduce((sum,item)=>sum+(parseFloat(item.style.width)||0),0);
    table.style.setProperty("--table-min-width",Math.ceil(total)+"px");
    if(persist){
      (state.tableWidths[state.page] ||= {})[column]=width;
      localStorage.setItem("rustdesk.console.table-widths",JSON.stringify(state.tableWidths));
    }
  }
  function autoFitTableColumns(targetColumn=""){
    const table=document.querySelector(".table-scroll .data-table");
    if(!table)return;
    const columns=[...table.querySelectorAll("thead th[data-column]")];
    const colgroup=[...table.querySelectorAll("colgroup col")];
    const scroller=table.closest(".table-scroll");
    if(!columns.length||!scroller)return;
    const columnElements=columns.map(th=>colgroup.find(col=>col.dataset.column===th.dataset.column));
    if(columnElements.some(col=>!col))return;
    const actionColumn=colgroup.find(col=>!col.dataset.column);
    const actionWidth=actionColumn?(parseFloat(actionColumn.style.width)||actionColumn.getBoundingClientRect().width):0;
    const available=Math.floor(scroller.clientWidth-actionWidth);
    if(available<=0)return;
    const context=document.createElement("canvas").getContext("2d");
    const minimums=columns.map(th=>{
      const key=th.dataset.column;
      return dateTimeFields.has(key)?130:key==="id"?(deviceRowPages.has(state.page)?150:74):key==="os"?140:84;
    });
    const caps=columns.map(th=>{
      const key=th.dataset.column;
      return dateTimeFields.has(key)?166:key==="id"?(deviceRowPages.has(state.page)?360:116):key==="os"?390:480;
    });
    if(minimums.reduce((sum,value)=>sum+value,0)>available){
      if(state.showAllColumns[state.page]){
        state.showAllColumns[state.page]=false;
        delete state.tableWidths[state.page];
        localStorage.setItem("rustdesk.console.table-widths",JSON.stringify(state.tableWidths));
        render();
        autoFitTableColumns();
      }
      return;
    }
    const measured=columns.map((th,index)=>{
      const key=th.dataset.column;
      const current=parseFloat(columnElements[index].style.width)||minimums[index];
      if(targetColumn&&key!==targetColumn)return current;
      const cells=[th.querySelector(".sort-heading"),...table.querySelectorAll('tbody td[data-column="'+key+'"]')];
      let desired=minimums[index];
      for(const cell of cells){
        if(!cell)continue;
        const style=window.getComputedStyle(cell);
        if(context)context.font=style.font||"13px sans-serif";
        const texts=cell.querySelectorAll(".entity-link-name,.entity-link-id,.device-reference-name,.device-reference-id");
        const lines=texts.length?[...texts].map(item=>item.textContent):String(cell.innerText||cell.textContent||"").split(/\r?\n/);
        for(const value of lines){
          const valueText=String(value||"").trim();
          if(!valueText)continue;
          const width=context?context.measureText(valueText).width:valueText.length*8;
          const horizontalPadding=cell===cells[0]?54:34;
          desired=Math.max(desired,Math.ceil(width)+horizontalPadding);
        }
      }
      return Math.max(minimums[index],Math.min(caps[index],desired));
    });
    const fitted=measured.slice();
    const total=()=>fitted.reduce((sum,width)=>sum+width,0);
    if(total()>available){
      let remaining=total()-available;
      while(remaining>0){
        const flexible=fitted.map((width,index)=>({index,slack:width-minimums[index]}))
          .filter(item=>item.slack>0);
        if(!flexible.length)break;
        const slackTotal=flexible.reduce((sum,item)=>sum+item.slack,0);
        let removed=0;
        for(const item of flexible){
          const subtract=Math.min(item.slack,Math.max(1,Math.floor(remaining*item.slack/slackTotal)));
          fitted[item.index]-=subtract;
          removed+=subtract;
          if(removed>=remaining)break;
        }
        remaining-=removed;
      }
    }
    if(total()<available){
      const maximums=columns.map((th,index)=>{
        const key=th.dataset.column;
        if(key==="id"||dateTimeFields.has(key))return fitted[index];
        if(key==="os"||key==="platform")return 360;
        if(["ip","last_online_ip","source_ip","login_ip","client_ip"].includes(key))return 245;
        if(["note","remark","description","info","path"].includes(key))return 680;
        return 420;
      });
      let extra=available-total();
      const receivers=columns.map((th,index)=>({index,key:th.dataset.column}))
        .filter(({key})=>key!=="id"&&!dateTimeFields.has(key));
      for(let round=0;round<receivers.length+2&&extra>0;round++){
        const eligible=receivers.filter(({index})=>fitted[index]<maximums[index]);
        if(!eligible.length)break;
        const share=Math.max(1,Math.ceil(extra/eligible.length));
        for(const {index} of eligible){
          const gain=Math.min(extra,share,maximums[index]-fitted[index]);
          fitted[index]+=gain;extra-=gain;
          if(extra===0)break;
        }
      }
      if(extra>0&&receivers.length)fitted[receivers[0].index]+=extra;
    }
    for(let i=0;i<columnElements.length;i++){
      const width=Math.round(fitted[i]);
      columnElements[i].style.width=width+"px";
      (state.tableWidths[state.page] ||= {})[columns[i].dataset.column]=width;
    }
    const combined=colgroup.reduce((sum,col)=>sum+(parseFloat(col.style.width)||0),0);
    table.style.setProperty("--table-min-width",Math.ceil(combined)+"px");
    localStorage.setItem("rustdesk.console.table-widths",JSON.stringify(state.tableWidths));
  }
  let resizeColumnState=null;
  document.addEventListener("pointerdown",event=>{
    const handle=event.target.closest?.(".column-resize-handle");
    if(!handle||event.button!==0)return;
    const table=handle.closest(".data-table"),column=handle.dataset.column;
    const col=[...table.querySelectorAll("colgroup col")].find(item=>item.dataset.column===column);
    if(!col)return;
    resizeColumnState={column,pointerId:event.pointerId,startX:event.clientX,startWidth:parseFloat(col.style.width)||156};
    handle.setPointerCapture?.(event.pointerId);
    event.preventDefault();
  });
  document.addEventListener("pointermove",event=>{
    if(!resizeColumnState||event.pointerId!==resizeColumnState.pointerId)return;
    updateTableColumnWidth(resizeColumnState.column,resizeColumnState.startWidth+event.clientX-resizeColumnState.startX,false);
  });
  document.addEventListener("pointerup",event=>{
    if(!resizeColumnState||event.pointerId!==resizeColumnState.pointerId)return;
    updateTableColumnWidth(resizeColumnState.column,resizeColumnState.startWidth+event.clientX-resizeColumnState.startX);
    resizeColumnState=null;
  });
  document.addEventListener("pointercancel",()=>{resizeColumnState=null;});
  document.addEventListener("dblclick",event=>{
    const handle=event.target.closest?.(".column-resize-handle");
    if(!handle)return;
    event.preventDefault();
    autoFitTableColumns(handle.dataset.column);
  });
  document.addEventListener("keydown",event=>{
    if(event.key==="Escape"&&state.passkeyRename&&event.target?.closest?.("#passkey-rename-form")){
      event.preventDefault();closePasskeyRename();return;
    }
    if(event.key==="Enter"&&!event.isComposing&&event.keyCode!==229&&event.target.classList?.contains("picker-query")){
      const picker=event.target.closest(".picker-dialog");
      if(picker){event.preventDefault();lookupPicker(picker);return;}
    }
    if(event.key==="Enter"&&!event.isComposing&&event.keyCode!==229&&event.target.id==="device-group-query"&&state.modal?.kind==="device-group-devices"){
      event.preventDefault();deviceGroupManager?.handleAction("device-group-search",event.target);return;
    }
    const top=root.querySelector(".picker-overlay")||root.querySelector("#modal-overlay")||
      (state.mobile?root.querySelector("#console-sidebar"):null);
    if(top&&event.key==="Escape"){
      event.preventDefault();event.stopPropagation();
      if(state.pickerDialog)closePickerDialog();
      else if(top.id==="console-sidebar")setMobileNavigation(false);
      else top.querySelector('[data-action="close-modal"]')?.click();
      return;
    }
    if(top&&event.key==="Tab"){
      const nodes=[...top.querySelectorAll('button:not([disabled]),input:not([type=hidden]):not([disabled]),select:not([disabled]),textarea:not([disabled]),a[href],[tabindex="0"]')].filter(node=>node.getClientRects().length);
      if(nodes.length&&((event.shiftKey&&document.activeElement===nodes[0])||(!event.shiftKey&&document.activeElement===nodes.at(-1)))){event.preventDefault();nodes[event.shiftKey?nodes.length-1:0].focus();return;}
    }
    const handle=event.target.closest?.(".column-resize-handle");
    if(!handle||!["ArrowLeft","ArrowRight"].includes(event.key))return;
    const table=handle.closest(".data-table");
    const col=[...table.querySelectorAll("colgroup col")].find(item=>item.dataset.column===handle.dataset.column);
    if(!col)return;
    event.preventDefault();
    updateTableColumnWidth(handle.dataset.column,(parseFloat(col.style.width)||156)+(event.key==="ArrowRight"?16:-16));
  });
  function pagination(options={}) {
    const scope=options.scope||"";
    const current=options.current||state.pageNo;
    const total=options.total===undefined?state.total:options.total;
    const pagesCount=Math.max(1,Math.ceil(total/state.pageSize));
    const selected=Math.min(current,pagesCount);
    const numbers=new Set([1,pagesCount]);
    for(let n=Math.max(1,selected-2);n<=Math.min(pagesCount,selected+2);n++)numbers.add(n);
    let previous=0;
    const navigation=[...numbers].sort((a,b)=>a-b).map(n=>{
      const ellipsis=n-previous>1?'<span class="pager-ellipsis" aria-hidden="true">…</span>':"";
      previous=n;
      return ellipsis+'<button type="button" data-action="page-index" data-page="'+n+
        '" data-scope="'+esc(scope)+'" aria-label="第 '+n+' 页"'+
        (n===selected?' class="current" aria-current="page"':'')+'>'+n+'</button>';
    }).join("");
    const choices=[20,50,100].map(n=>'<option value="'+n+'"'+(state.pageSize===n?" selected":"")+'>'+n+' 项</option>').join("");
    return '<div class="pager"><span>共 '+total+' 项 · 第 '+selected+' / '+pagesCount+' 页</span>'+
      '<div class="pager-controls"><label class="pager-size-label">每页 <select class="pager-size" data-scope="'+esc(scope)+
      '" aria-label="每页显示条数">'+choices+'</select></label>'+
      '<nav class="pager-buttons" aria-label="分页导航">'+
      '<button type="button" data-action="page-index" data-page="'+Math.max(1,selected-1)+'" data-scope="'+esc(scope)+'" aria-label="上一页" '+(selected===1?"disabled":"")+'>&lsaquo;</button>'+
      navigation+'<button type="button" data-action="page-index" data-page="'+Math.min(pagesCount,selected+1)+
      '" data-scope="'+esc(scope)+'" aria-label="下一页" '+(selected>=pagesCount?"disabled":"")+'>&rsaquo;</button>'+
      '</nav></div></div>';
  }
  function genericList(){
    const p=pages[activeKey()];
    const addLabel=state.page==="devices"?"设备":state.page==="addressbooks"&&state.bookTab==="entries"?"设备条目":p.name;
    const add=p.readonly||p.noCreate||state.page==="devices"&&!canPageAction("devices","create")||
      (p.admin&&!canPageAction(state.page,"create"))?"":'<button class="btn btn-primary" data-action="create">'+icon("plus",16)+'新增'+esc(addLabel)+'</button>';
    const logReadFailed=state.error&&dateFilteredLogs.has(state.page);
    const rows=p.search?state.rows:state.rows.filter(row=>!state.query||JSON.stringify(row).toLowerCase().includes(state.query.toLowerCase()));
    const logTable=p.readonly&&dateFilteredLogs.has(state.page);
    const pageFilter=logTable&&!p.search&&!!state.query;
    const range=logTable?dateBoundsForLog(state.page):{};
    const rangeTotal=(range.from_date||range.to_date?"日期范围共 ":"全部日期共 ")+state.total+" 项";
    const summary=logReadFailed?"记录总数暂不可用":pageFilter&&!state.loading?
      "本页匹配 "+rows.length+" / "+state.rows.length+" 项 · "+rangeTotal:"共 "+state.total+" 项";
    const emptyHint=logTable?(pageFilter&&state.total>0?
      ["本页无匹配记录","关键词仅筛选当前页，可切换页面或调整筛选条件。"]:
      ["暂无记录","可调整日期范围或清除筛选条件后重新查询。"]):null;
    const search='<div class="table-toolbar"><div class="search">'+icon("search",16)+'<input id="table-search" aria-label="'+(logTable&&!p.search?"筛选本页内容":"搜索")+'" placeholder="'+(p.search?"按关键词搜索…":"筛选本页内容…")+'" value="'+esc(state.query)+'"></div><span class="toolbar-meta">'+summary+'</span></div>';
    const isBook = state.page==="addressbooks";
    const tabs = isBook?'<div style="display:flex;gap:8px;margin-bottom:18px;flex-wrap:wrap"><button class="btn '+(state.bookTab==="entries"?"btn-primary":"")+'" data-action="book-entries">设备条目</button><button class="btn '+(state.bookTab==="collections"?"btn-primary":"")+'" data-action="book-collections">地址簿分类</button></div>':"";
    const description=state.page==="accessRules"?
      "可选的服务器连接访问规则。启用 hbbs 严格模式后，将按这些规则判断远程连接。未配置时保持原来的连接方式。":
      state.page==="controlRoles"?
      "为远程会话设置键盘、剪贴板、文件传输、终端等权限。未指定的操作沿用设备自身设置。":
      state.page==="controlAssignments"?
      "给设备、设备所有者或设备组分配控制角色。单台设备的设置优先级最高。":
      state.page==="relayNodes"?"配置多个 hbbr 节点及各自优先服务的 IP 网络。hbbs 会在启用自动同步后更新中继列表，并保留节点不可用时的替代选择。":isBook?"在一个页面中管理地址簿分类及其中的设备，原有数据将继续保留。":state.page==="mygroups"?"查看您创建或加入的群组及其成员，管理您有权限编辑的群组。":state.page==="trash"?"找回误删的设备条目，也可以永久删除指定条目。删除整个地址簿分类时将永久清除该分类下的记录。":state.page==="apiTokens"?"创建可随时撤销的管理令牌，用于设备部署、只读查询和自动化管理。权限名称及接口请参阅 API 文档。":state.page==="policies"?"为自行管理的 RustDesk 客户端制定设备 ID 白名单、IP 白名单、WebRTC 和可信设备有效期设置。":state.page==="policyAssignments"?"选择设备并分配安全策略。支持策略读取接口的客户端可自动应用设置。":state.page.startsWith("my")&&p.readonly?"这里只显示与您本人或您名下设备有关的记录。":"查看、编辑和管理相关数据。";
    const exportKinds={loginlogs:"login_log",connections:"audit_conn",transfers:"audit_file",alarms:"audit_alarm",operations:"audit_operation"};
    const exportBtn=exportKinds[state.page]?'<button type="button" class="btn" data-action="audit-export" data-id="'+exportKinds[state.page]+'">筛选并导出 CSV</button>':
      state.page==="devices"&&canPageAction("devices","view")?
        '<button type="button" class="btn" data-action="devices-export">导出设备清单 CSV</button>':"";
    const csvActions=isBook?
      '<button type="button" class="btn" data-view="trash">查看回收站</button>'+
      '<button type="button" class="btn" data-action="csv-import">导入 CSV</button>'+
      '<button type="button" class="btn" data-action="csv-export">导出 CSV</button>':"";
    const trashBatchActions=state.page==="trash"?
      '<button type="button" class="btn" data-action="trash-batch-restore">批量恢复</button>'+
      '<button type="button" class="btn" data-action="trash-batch-purge">批量永久删除</button>':"";
    const deploymentBatchActions=state.page==="deployed"&&canPageAction("deployed","edit")?
      '<button type="button" class="btn" data-action="deployment-batch-approve">批量批准部署</button>'+
      '<button type="button" class="btn" data-action="deployment-batch-revoke">批量撤销部署</button>':"";
    const sharingBatchActions=state.page==="myRules"?
      '<button type="button" class="btn" data-action="rules-batch-share">批量共享地址簿</button>'+
      '<button type="button" class="btn" data-action="rules-batch-revoke">批量撤销共享</button>':"";
    return pageHeading(isBook?"地址簿":p.name,description,add+exportBtn+csvActions+trashBatchActions+deploymentBatchActions+sharingBatchActions)+tabs+'<section class="panel">'+search+logDateForm(state.page)+table(p,rows,emptyHint)+(logReadFailed?"":pagination())+'</section>';
  }
  function contacts(){
    const v=state.contacts||{outgoing:[],incoming:[]};
    function accountRows(rows,canDelete){
      if(state.loading)return '<div class="loading-table"><span class="spinner"></span>加载中…</div>';
      if(!rows.length)return '<div class="empty"><h3>暂无联系人</h3><p>'+(canDelete?"您还没有主动向其他用户公开设备。":"目前没有用户向您公开设备。")+'</p></div>';
      return rows.map(x=>'<div class="status-row">'+entityLink("user",x.user_id||x.id||x.username,x.nickname||x.username,false,"@"+x.username+" · 用户 ID "+x.user_id,{url:x.avatar,byName:!(x.user_id||x.id)})+(canDelete?'<button class="btn btn-sm btn-danger" data-action="contact-delete" data-id="'+esc(x.user_id)+'">撤销共享</button>':'<button class="btn btn-sm" data-action="contact-devices" data-id="'+esc(x.user_id)+'">查看设备</button>')+'</div>').join("");
    }
    return pageHeading("联系人","添加联系人即表示向对方开放您名下的所有设备，对方无须确认。",
      '<button class="btn" data-action="contact-batch-add">批量添加联系人</button>'+
      '<button class="btn" data-action="contact-batch-remove">批量撤销共享</button>')+
      '<div class="two-cols"><section class="panel"><div class="panel-header"><div><h2 class="panel-title">我向谁共享设备</h2><p class="panel-sub">只有您主动添加的人才能通过联系人关系查看您的设备</p></div></div><div class="tips">'+accountRows(v.outgoing||[],true)+'</div><form id="contact-form" class="table-toolbar" style="gap:10px"><div class="field" style="flex:1 1 230px;min-width:0"><label>搜索并选择用户</label>'+pickerField("user_id","",true,{})+'</div><button type="submit" class="btn btn-primary">'+icon("plus",16)+'添加联系人</button></form></section><section class="panel"><div class="panel-header"><div><h2 class="panel-title">向我共享设备的人</h2><p class="panel-sub">这些用户已主动向您开放他们的设备</p></div></div><div class="tips">'+accountRows(v.incoming||[],false)+'</div></section></div>';
  }
  function shared(){
    const groups=(state.groups||[]);
    const options='<option value="all">全部共享设备</option><option value="contact">联系人共享</option><option value="group">群组共享</option>';
    const selectedSource=state.sourceId!=="0"&&state.sourceType!=="all"?state.sourceType+":"+state.sourceId:"";
    const missingSource=selectedSource&&!groups.some(x=>x.type+":"+x.id===selectedSource);
    const ids=(missingSource?'<option value="'+esc(selectedSource)+'" selected>'+esc((state.sharedSourcesLoading?"正在读取来源":state.sharedSourcesError?"来源暂不可用":"来源已不可用")+" · 编号 "+state.sourceId)+'</option>':"")+
      groups.filter(x=>state.sourceType==="all"||x.type===state.sourceType).map(x=>'<option value="'+esc(x.type+":"+x.id)+'" '+(x.type+":"+x.id===selectedSource?"selected":"")+'>'+esc(x.type==="contact"?"联系人 · "+x.name:"群组 · "+x.name)+'</option>').join("");
    const sourceWarning=state.sharedSourcesLoading?'<div class="toolbar-meta" role="status">正在读取共享来源…</div>':state.sharedSourcesError?'<div class="warning" role="alert">读取共享来源失败：'+esc(state.sharedSourcesError)+'。请使用页面右上角的刷新按钮重试。</div>':"";
    const search='<div class="table-toolbar"><div class="search">'+icon("search",16)+'<input id="table-search" placeholder="搜索设备 ID、备注或主机名" value="'+esc(state.query)+'"></div><select id="shared-source-type" class="btn" aria-label="共享类型">'+options.replace('value="'+state.sourceType+'"','value="'+state.sourceType+'" selected')+'</select><select id="shared-source-id" class="btn" aria-label="共享来源"><option value="0">所有来源</option>'+ids+'</select></div>';
    return pageHeading("共享设备","汇总联系人、共享组和公共锚点组公开给您的设备。同一设备只显示一次，并标明所有共享来源。",'<button class="btn btn-primary" data-action="webclient">'+icon("monitor",16)+'打开 WebClient v2</button>')+
      '<section class="panel">'+search+sourceWarning+table({...pages.shared},state.rows)+pagination()+'</section>';
  }
  const serverCommandCatalog=[
    ["id-help","ID 服务器","查看服务器帮助","查看当前服务器支持的管理功能。","21115","h","none"],
    ["id-relay-read","ID 服务器","查看中继服务器列表","读取 ID 服务器当前配置的中继地址。","21115","relay-servers","none"],
    ["id-relay-write","ID 服务器","设置中继服务器列表","填写中继服务器主机名或地址，多个地址用英文逗号分隔。","21115","relay-servers","servers"],
    ["id-block-read","ID 服务器","查看已封禁的 IP","查询 ID 服务器当前的 IP 封禁记录。","21115","ip-blocker","none"],
    ["id-block-add","ID 服务器","查询指定 IP 的封禁记录","查看指定 IP 的封禁次数及封禁时长。","21115","ip-blocker","ip"],
    ["id-block-remove","ID 服务器","清除指定 IP 的封禁记录","填写需要清除封禁记录的 IP 地址。","21115","ip-blocker","ip-remove"],
    ["id-changes-read","ID 服务器","查看 IP 变化记录","查看客户端 IP 地址变化情况。","21115","ip-changes","none"],
    ["id-changes-item","ID 服务器","查询设备 IP 变化","搜索设备并查看其 IP 地址变化记录。","21115","ip-changes","identifier"],
    ["id-changes-remove","ID 服务器","清除设备 IP 变化记录","搜索设备并清除该设备已记录的 IP 变化信息。","21115","ip-changes","identifier-remove"],
    ["id-must-login-read","ID 服务器","查询客户端登录要求","查看客户端是否需要登录账户才能连接。","21115","must-login","none"],
    ["id-must-login-on","ID 服务器","启用客户端登录要求","要求客户端登录账户。","21115","must-login","fixed-y"],
    ["id-must-login-off","ID 服务器","关闭客户端登录要求","允许按照当前服务端策略连接。","21115","must-login","fixed-n"],
    ["id-reload-geo","ID 服务器","更新地区数据库","重新读取服务端已配置的地区数据库。","21115","reload-geo","none"],
    ["id-punch","ID 服务器","查看最近穿透请求","查看服务器记录的最近连接尝试。","21115","punch-requests","none"],
    ["id-relay-state","ID 服务器","查询强制中继状态","读取是否已要求所有连接使用中继。","21115","always-use-relay","none"],
    ["id-relay-on","ID 服务器","启用强制中继","要求所有远程连接使用中继服务器。","21115","always-use-relay","fixed-y"],
    ["id-relay-off","ID 服务器","关闭强制中继","允许服务器按正常条件选择直接连接或中继。","21115","always-use-relay","fixed-n"],
    ["id-geo","ID 服务器","测试地址所属地区","分别填写两个 IP 地址，查看服务器地区识别结果。","21115","test-geo","ip-pair"],
    ["relay-help","中继服务器","查看服务器帮助","查看中继服务器支持的管理功能。","21117","h","none"],
    ["relay-blacklist-read","中继服务器","查看全部限速名单 IP","查看中继服务器当前限速名单中的全部 IP 地址。","21117","blacklist","none"],
    ["relay-blacklist-check","中继服务器","查询限速名单","填写 IP 地址，检查该地址是否在限速名单中。","21117","blacklist","ip"],
    ["relay-blacklist-add","中继服务器","添加限速名单","把指定 IP 加入限速名单，超过阈值时会对其传输速度进行限制。","21117","blacklist-add","ip"],
    ["relay-blacklist-remove","中继服务器","移除限速名单","将指定 IP 地址移出中继服务器限速名单。","21117","blacklist-remove","ip"],
    ["relay-blocklist-read","中继服务器","查看全部阻止列表 IP","查看中继服务器当前阻止列表中的全部 IP 地址。","21117","blocklist","none"],
    ["relay-blocklist-check","中继服务器","查询阻止列表","填写 IP 地址，检查该地址是否在阻止列表中。","21117","blocklist","ip"],
    ["relay-blocklist-add","中继服务器","添加阻止列表","把指定 IP 地址加入阻止列表。","21117","blocklist-add","ip"],
    ["relay-blocklist-remove","中继服务器","移除阻止列表","从阻止列表移除指定 IP 地址。","21117","blocklist-remove","ip"],
    ["relay-threshold-read","中继服务器","查询降级阈值","查看当前中继降级阈值。","21117","downgrade-threshold","none"],
    ["relay-threshold-set","中继服务器","设置降级阈值","填写 0 到 1 之间的比例，例如 0.66。超过此比例后，服务器会按条件检查是否需要限制连接速度。","21117","downgrade-threshold","number"],
    ["relay-check-read","中继服务器","查询降级检查间隔","查看启动降级检查的时间间隔。","21117","downgrade-start-check","none"],
    ["relay-check-set","中继服务器","设置降级检查间隔","填写大于 0 的整数秒数。","21117","downgrade-start-check","number"],
    ["relay-speed-read","中继服务器","查询速度限制","查看当前中继传输速度限制。","21117","limit-speed","none"],
    ["relay-speed-set","中继服务器","设置速度限制","填写传输速度上限，单位 Mb/s。","21117","limit-speed","number"],
    ["relay-total-read","中继服务器","查询总带宽","查看当前中继服务器的总带宽设置。","21117","total-bandwidth","none"],
    ["relay-total-set","中继服务器","设置总带宽","填写总带宽上限，单位 Mb/s。","21117","total-bandwidth","number"],
    ["relay-single-read","中继服务器","查询单连接带宽","查看单条远程连接的带宽上限。","21117","single-bandwidth","none"],
    ["relay-single-set","中继服务器","设置单连接带宽","填写单条连接的带宽上限，单位 Mb/s。","21117","single-bandwidth","number"],
    ["relay-usage","中继服务器","查看中继使用情况","查看中继服务器统计的当前使用情况。","21117","usage","none"]
  ].map(([id,section,title,description,target,cmd,mode])=>({id,section,title,description,target,cmd,mode}));

  const serverCombinedFeatures={
    "id-relay-read":{title:"中继服务器列表设置",write:"id-relay-write"},
    "id-must-login-read":{title:"客户端登录要求设置",enable:"id-must-login-on",disable:"id-must-login-off"},
    "id-relay-state":{title:"强制中继设置",enable:"id-relay-on",disable:"id-relay-off"},
    "relay-threshold-read":{title:"降级阈值设置",write:"relay-threshold-set"},
    "relay-check-read":{title:"降级检查间隔设置",write:"relay-check-set"},
    "relay-speed-read":{title:"中继速度限制设置",write:"relay-speed-set"},
    "relay-total-read":{title:"中继总带宽设置",write:"relay-total-set"},
    "relay-single-read":{title:"单连接带宽设置",write:"relay-single-set"},
    "id-block-read":{title:"IP 封禁记录",actions:["id-block-add","id-block-remove"]},
    "id-changes-read":{title:"设备 IP 变化记录",actions:["id-changes-item","id-changes-remove"]},
    "relay-blacklist-read":{title:"中继限速名单管理",actions:["relay-blacklist-check","relay-blacklist-add","relay-blacklist-remove"]},
    "relay-blocklist-read":{title:"中继阻止名单管理",actions:["relay-blocklist-check","relay-blocklist-add","relay-blocklist-remove"]}
  };
  const serverHiddenCommands=new Set(Object.values(serverCombinedFeatures).flatMap(feature=>
    [feature.write,feature.enable,feature.disable,...(feature.actions||[])].filter(Boolean)));
  function serverCommandByID(id){return serverCommandCatalog.find(cmd=>cmd.id===id);}
  function serverSelectedCommand(){
    const section=state.serverTab==="relay"?"中继服务器":"ID 服务器";
    const commands=serverCommandCatalog.filter(cmd=>cmd.section===section&&!serverHiddenCommands.has(cmd.id));
    return commands.find(cmd=>cmd.id===state.commandSelected)||commands[0];
  }
  function resetServerQuery(){
    state.serverQuerySequence=(state.serverQuerySequence||0)+1;
    state.serverBusy=false;state.serverError="";state.serverResultPage=1;
  }
  function isServerCommandSelected(resultKey){
    return state.page==="server"&&state.serverTab!=="overview"&&resultKey===state.commandSelected;
  }
  function isCurrentServerQuery(sequence,epoch,resultKey){
    return epoch===accountEpoch&&sequence===state.serverQuerySequence&&isServerCommandSelected(resultKey);
  }
  function serverActionsDisabled(){return state.serverBusy||Boolean(state.serverPendingCommand);}
  function updateServerActionButtons(){
    const form=document.getElementById("command-form");
    form?.querySelectorAll('button[type="submit"],button[data-action="server-modify"],button[data-action="server-policy-save"]').forEach(button=>{button.disabled=serverActionsDisabled();});
  }
  function updateServerResult(cmd,updatePolicy=false){
    const resultNode=document.getElementById("server-result");
    if(!resultNode){render();return;}
    const current=state.serverResults[cmd.id];
    resultNode.innerHTML=state.serverError?
      '<div class="warning">'+esc(state.serverError)+'</div>':renderServerResult(current,cmd);
    const policy=document.getElementById("server-policy-value");
    if(policy&&!state.serverError&&current?.kind==="boolean"){
      const value=current.active?"yes":"no";
      if(updatePolicy||policy.value===""||policy.value===policy.dataset.serverValue)policy.value=value;
      policy.dataset.serverValue=value;
    }
    updateServerActionButtons();
  }
  async function querySelectedServerCommand(cmd){
    resetServerQuery();
    if(cmd&&state.serverPendingCommand===cmd.id){state.serverBusy=true;render();return;}
    if(!cmd||cmd.mode!=="none"||cmd.cmd==="reload-geo"){render();return;}
    const sequence=state.serverQuerySequence,epoch=accountEpoch;
    state.serverBusy=true;render();
    try{
      const response=await request("/rustdesk/execute","POST",{target:cmd.target,cmd:cmd.cmd,option:""});
      if(!response||typeof response!=="object"||!response.kind)throw Error("服务器返回的数据格式无效");
      if(isCurrentServerQuery(sequence,epoch,cmd.id)){
        state.serverResults[cmd.id]=response;
      }
    }catch(error){
      if(isCurrentServerQuery(sequence,epoch,cmd.id)){
        state.serverError=error.message;
      }
    }finally{
      if(!isCurrentServerQuery(sequence,epoch,cmd.id))return;
      state.serverBusy=false;
      updateServerResult(cmd);
    }
  }
  function commandInputs(command){
    const mode=command.mode;
    if(mode==="none"||mode.startsWith("fixed-"))return '<p class="server-command-help">此操作无需填写参数。</p>';
    const ip='例如：192.0.2.10 或 2001:db8::1';
    if(mode==="ip-pair")return '<div class="form-grid"><div class="field"><label for="command-ip1">第一个 IP 地址</label><input id="command-ip1" name="ip1" type="text" placeholder="'+ip+'" spellcheck="false" required></div><div class="field"><label for="command-ip2">第二个 IP 地址</label><input id="command-ip2" name="ip2" type="text" placeholder="'+ip+'" spellcheck="false" required></div></div>';
    const title=mode==="servers"?"中继服务器地址（逗号分隔）":mode==="number"?"数值":mode==="identifier"?"设备 ID":"IP 地址";
    const placeholder=mode==="servers"?"例如：relay.example.com:21117,relay2.example.com:21117":mode==="number"?(command.cmd==="downgrade-threshold"?"例如：0.66":"填写大于 0 的数值"):mode==="identifier"?"例如：123456789":ip;
    if(mode==="identifier"||mode==="identifier-remove")return '<div class="field"><label>选择设备</label>'+pickerField("device_id","",true,{},"command-option")+'</div>';
    const attr=mode==="number"?(command.cmd==="downgrade-threshold"?'type="number" min="0.0001" max="1" step="any"':command.cmd==="downgrade-start-check"?'type="number" min="1" max="1000000000" step="1"':'type="number" min="0.0001" max="1000000000" step="any"'):'type="text" spellcheck="false"';
    return '<div class="field"><label for="command-option">'+title+'</label><input id="command-option" name="option" '+attr+' placeholder="'+placeholder+'" required maxlength="1800"></div>';
  }
  function serverCommandCategory(command){
    const id=command.id;
    if(id.includes("help")||id.includes("usage")||id.includes("punch")||id.includes("geo"))return "查看信息";
    if(id.includes("block")||id.includes("blacklist")||id.includes("changes"))return "访问与网络记录";
    if(command.cmd==="relay-servers"||command.cmd==="always-use-relay"||command.cmd==="must-login")return "连接策略";
    return "性能与带宽";
  }
  function renderServerResult(result,command){
    if(!result)return '<div class="server-result-empty">'+icon("info",24)+
      '<strong>尚未查询</strong><p>选择左侧功能并执行，查询结果将在这里展示。</p></div>';
    const summary='<p class="server-result-summary">'+esc(result.summary||"服务器已处理该请求")+'</p>';
    if(result.kind==="boolean")return summary+'<div class="server-bool-state"><span class="pill '+(result.active?"good":"muted")+'">'+
      (result.active?"已启用或已匹配":"已停用或未匹配")+'</span></div>';
    if(result.kind==="metric")return summary+'<div class="server-metric">'+esc(String(result.value??"—"))+
      '<small>'+esc(result.unit||"")+'</small></div>';
    if(result.kind==="value")return summary+'<div class="server-value">'+esc(result.value||"—")+'</div>';
    if(["list","table","usage"].includes(result.kind)){
      const rows=Array.isArray(result.rows)?result.rows:[];
      state.serverResultPage=Math.min(Math.max(1,state.serverResultPage),Math.max(1,Math.ceil(rows.length/state.pageSize)));
      const visibleRows=rows.slice((state.serverResultPage-1)*state.pageSize,state.serverResultPage*state.pageSize);
      if(!rows.length)return summary+'<p class="server-result-empty">没有符合条件的记录。</p>';
      const candidates=result.kind==="usage"?[["address","连接 IP"],["seconds","连接时长（秒）"],["megabytes","流量（MB）"],
        ["peak_kbps","最高速率（kb/s）"],["average_kbps","平均速率（kb/s）"],["current_kbps","当前速率（kb/s）"],["detail","其他信息"]]:
        result.kind==="table"?[["name","设备或 IP"],["detail","记录详情"]]:
        [["name","功能名称"],["time","记录时间"],["address","服务器或 IP 地址"],["command","对应命令"],["detail","内容"]];
      const columns=candidates.filter(([key])=>rows.some(item=>item[key]!==undefined&&item[key]!==""));
      return summary+'<div class="server-result-table-scroll"><table class="server-result-table"><thead><tr>'+
        columns.map(([,label])=>'<th>'+esc(label)+'</th>').join("")+'</tr></thead><tbody>'+
        visibleRows.map(row=>'<tr>'+columns.map(([key])=>'<td>'+esc(row[key]||"—")+'</td>').join("")+'</tr>').join("")+
        '</tbody></table></div>'+(rows.length>state.pageSize?pagination({scope:"server",current:state.serverResultPage,total:rows.length}):"");
    }
    return summary;
  }
  function server(){
    const d=state.server||{},tab=state.serverTab;
    const labels=[["ID 服务器",d.id_server,"客户端登记、连接协商"],["中继服务器",d.relay_server,"无法直连时转发数据"],["API 服务",d.api_server,"用户登录与设备管理"]];
    const cards=labels.map(([title,address,desc])=>
      '<div class="server-overview-card"><span>'+esc(title)+'</span><strong>'+showServerAddress(address)+'</strong><small>'+esc(desc)+'</small></div>').join("");
    const tabs=[["overview","服务器概况"],["id","ID 服务器"],["relay","中继服务器"]].map(([key,label])=>
      '<button type="button" class="server-tab '+(tab===key?"active":"")+'" role="tab" aria-selected="'+(tab===key)+
      '" data-action="server-tab" data-tab="'+key+'">'+esc(label)+'</button>').join("");
    const heading=pageHeading("服务器管理","查看服务器配置、连接策略及运行统计，并通过表单执行管理操作。");
    const nav='<div class="server-tabs" role="tablist" aria-label="服务器管理分类">'+tabs+'</div>';
    if(tab==="overview"){
      return heading+nav+'<section class="panel"><div class="panel-header"><div><h2 class="panel-title">服务器概况</h2>'+
        '<p class="panel-sub">服务器地址来自当前配置。</p></div></div><div class="server-overview-grid">'+cards+'</div></section>'+
        '<div class="server-overview-quick"><button class="server-quick-action" type="button" data-action="server-tab" data-tab="id">'+
        icon("network",24)+'<strong>ID 服务器管理</strong><span>中继列表、连接策略、地址记录与网络诊断</span>'+icon("arrow",17)+'</button>'+
        '<button class="server-quick-action" type="button" data-action="server-tab" data-tab="relay">'+
        icon("shield",24)+'<strong>中继服务器管理</strong><span>IP 列表、带宽限制和连接使用统计</span>'+icon("arrow",17)+'</button></div>';
    }
    const section=tab==="id"?"ID 服务器":"中继服务器";
    const commands=serverCommandCatalog.filter(cmd=>cmd.section===section&&!serverHiddenCommands.has(cmd.id));
    const selected=commands.find(cmd=>cmd.id===state.commandSelected)||commands[0];
    const categories=[...new Set(commands.map(serverCommandCategory))];
    const activeCategory=categories.includes(state.serverCategory)?state.serverCategory:serverCommandCategory(selected);
    const categoryNav='<div class="server-categories" role="tablist" aria-label="'+esc(section)+'管理功能分类">'+
      categories.map(category=>'<button type="button" class="server-category '+(category===activeCategory?"active":"")+
      '" data-action="server-category" data-category="'+esc(category)+'" role="tab" aria-selected="'+(category===activeCategory)+'">'+
      esc(category)+'</button>').join("")+'</div>';
    const groups='<div class="server-command-list">'+commands.filter(cmd=>serverCommandCategory(cmd)===activeCategory).map(cmd=>
      '<button type="button" class="server-command-item '+(cmd.id===selected.id?"selected":"")+
      '" data-action="server-select" data-id="'+esc(cmd.id)+'" aria-pressed="'+(cmd.id===selected.id)+'">'+
      '<strong>'+esc(serverCombinedFeatures[cmd.id]?.title||cmd.title)+'</strong><small>'+esc(cmd.description)+'</small></button>').join("")+'</div>';
    const result=state.serverResults[selected.id]||null;
    const combined=serverCombinedFeatures[selected.id];
    let editor="";
    const disabled=serverActionsDisabled()?" disabled":"";
    if(combined?.enable&&combined?.disable){
      const selectedValue=result?.kind==="boolean"?(result.active?"yes":"no"):"";
      editor='<div class="field"><label for="server-policy-value">'+esc(combined.title)+'</label>'+
        '<select id="server-policy-value" name="policy" data-server-value="'+selectedValue+'" aria-label="'+esc(combined.title)+'">'+
        '<option value=""'+(selectedValue===""?" selected":"")+' disabled>请选择设置</option>'+
        '<option value="yes"'+(selectedValue==="yes"?" selected":"")+'>启用</option>'+
        '<option value="no"'+(selectedValue==="no"?" selected":"")+'>关闭</option></select>'+
        '</div><div class="server-submit-row"><button type="button" class="btn btn-primary" data-action="server-policy-save"'+
        disabled+'>保存设置</button></div>';
    }else if(combined?.write){
      const action=serverCommandByID(combined.write);
      editor=commandInputs(action)+'<div class="server-submit-row"><button type="button" class="btn btn-primary" data-action="server-modify" data-id="'+esc(action.id)+'"'+disabled+'>保存设置</button></div>';
    }else if(combined?.actions){
      const all=combined.actions.map(serverCommandByID);
      const first=all[0];
      editor=commandInputs(first)+'<div class="server-submit-row">'+
        all.map(cmd=>'<button type="button" class="btn '+(cmd.mode.endsWith("-remove")?"btn-danger":"")+
        '" data-action="server-modify" data-id="'+esc(cmd.id)+'"'+disabled+'>'+esc(cmd.title)+'</button>').join("")+'</div>';
    }else if(selected.mode==="none"){
      editor=selected.cmd==="reload-geo"?
        '<div class="server-submit-row"><button type="submit" class="btn btn-primary"'+disabled+'>更新数据库</button></div>':
        '<p class="server-command-help">选择此项后自动查询。如需重新查询，请使用页面右上角的刷新按钮。</p>';
    }else{
      editor=commandInputs(selected)+'<div class="server-submit-row"><button type="submit" class="btn btn-primary"'+disabled+'>查询</button></div>';
    }
    return heading+nav+categoryNav+'<div class="server-management-layout">'+
      '<aside class="panel server-command-menu"><div class="panel-header"><div><h2 class="panel-title">管理功能</h2>'+
      '<p class="panel-sub">'+esc(section)+' · 选择需要查看或修改的项目</p></div></div>'+
      '<div class="server-command-menu-body">'+groups+'</div></aside>'+
      '<div class="server-management-workspace"><section class="panel server-editor" id="server-command-panel">'+
      '<div class="panel-header"><div><h2 class="panel-title">'+esc(combined?.title||selected.title)+'</h2>'+
      '<p class="panel-sub">'+esc(selected.description)+'</p></div></div>'+
      '<form id="command-form" data-command-id="'+esc(selected.id)+'" class="server-editor-body">'+editor+'</form></section>'+
      '<section class="panel server-result-panel"><div class="panel-header"><div><h2 class="panel-title">当前状态与查询结果</h2>'+
      '<p class="panel-sub">'+esc(combined?.title||selected.title)+'</p></div></div>'+
      '<div class="server-result" id="server-result" role="status">'+
      (state.serverBusy?'<div class="loading-table"><span class="spinner"></span>正在读取服务器状态…</div>':
        state.serverError?'<div class="warning">'+esc(state.serverError)+'</div>':renderServerResult(result,selected))+
      '</div></section></div></div>';
  }
  const cleanupKinds=[
    ["all","全部记录类别"],["connection","远程连接记录"],["file","文件传输记录"],
    ["alarm","安全告警"],["login","用户登录记录"],["operation","管理操作记录"],
    ["disconnect","结束连接记录"],["settings_history","设置修改历史"],
    ["push_sent","个人推送成功记录"],["push_failed","个人推送失败记录"],
    ["notification_sent","管理员邮件成功记录"],["notification_failed","管理员邮件失败记录"],
    ["push_outbox_failed","个人推送事件处理失败记录"],
    ["notification_outbox_failed","管理员邮件事件处理失败记录"],
    ["server_log","服务器运行日志文件"]
  ];
  function retentionPage(){
    const data=state.retention||{};
    const fields=[["connection_days","远程连接记录",0],["file_days","文件传输记录",0],
      ["alarm_days","安全告警",0],["login_days","用户登录记录",0],["operation_days","管理操作记录",0],
      ["disconnect_days","结束连接记录",0],["settings_history_days","设置修改历史",0],
      ["push_sent_days","个人推送：发送成功",30],["push_failed_days","个人推送：发送失败",90],
      ["notification_sent_days","管理员邮件：发送成功",30],["notification_failed_days","管理员邮件：发送失败",90],
      ["push_outbox_failed_days","个人推送：事件处理失败",0],
      ["notification_outbox_failed_days","管理员邮件：事件处理失败",0],
      ["server_log_days","服务器运行日志归档文件",30]];
    const inputs=fields.map(([key,label,defaultDays])=>
      '<div class="field"><label for="'+key+'">'+label+'</label><input id="'+key+'" name="'+key+'" type="number" min="0" max="3650" step="1" required value="'+esc(data[key]??defaultDays)+'"><small>单位：天。填写 0 表示永久保留。</small></div>'
    ).join("");
    const request=state.cleanupRequest;
    const kindOptions=cleanupKinds.map(([key,label])=>
      '<option value="'+key+'" '+(request.kind===key?'selected':'')+'>'+esc(label)+'</option>').join("");
    const modes=[["retention","按照已保存的保留期限"],["older","删除早于指定天数的记录"],["all","删除所选类别的全部历史记录"]];
    const modeOptions=modes.map(([value,label])=>
      '<option value="'+value+'" '+(request.mode===value?'selected':'')+'>'+esc(label)+'</option>').join("");
    const preview=state.cleanupPreview;
    const rows=preview?.items?.filter(item=>item.eligible>0)||[];
    const previewHTML=!preview?'':('<div class="cleanup-results" role="status"><strong>预计清理 '+esc(preview.total??0)+' 项历史数据</strong>'+
      (rows.length?'<div class="cleanup-result-list">'+rows.map(item=>
        '<div class="status-row"><span>'+esc(item.name)+'</span><strong>'+esc(item.eligible)+(item.kind==="server_log"?" 个文件":" 条")+'</strong></div>'
      ).join("")+'</div>':'<p>当前没有符合所选条件的历史数据。</p>')+'</div>');
    return pageHeading("日志保留设置","为各类历史记录设置自动清理期限，也可以按类别手动清理。")+
      '<div class="retention-layout"><section class="panel"><div class="panel-header"><div><h2 class="panel-title">自动清理期限</h2>'+
      '<p class="panel-sub">服务启动后及此后每 24 小时检查一次。设置保存后立即生效，无须重新启动。</p></div></div>'+
      '<form id="retention-form" class="tips"><div class="retention-fields">'+inputs+'</div>'+
      '<button type="submit" class="btn btn-primary" style="margin-top:18px">保存设置</button></form></section>'+
      '<section class="panel"><div class="panel-header"><div><h2 class="panel-title">手动清理历史记录</h2>'+
      '<p class="panel-sub">可先查看符合条件的记录数量，再确认永久删除。</p></div></div>'+
      '<div class="tips"><div class="cleanup-fields">'+
      '<div class="field"><label for="cleanup-kind">记录类别</label><select id="cleanup-kind">'+kindOptions+'</select></div>'+
      '<div class="field"><label for="cleanup-mode">清理方式</label><select id="cleanup-mode">'+modeOptions+'</select></div>'+
      '<div class="field"><label for="cleanup-days">指定保留天数</label>'+
      '<input id="cleanup-days" type="number" min="1" max="3650" step="1" value="'+esc(request.days)+'">'+
      '<small>选择“删除早于指定天数的记录”时使用。</small></div></div>'+
      '<div class="cleanup-actions">'+
      '<button class="btn" type="button" data-action="log-cleanup-preview">查看符合条件的记录</button>'+
      '<button class="btn btn-danger" type="button" data-action="log-cleanup-run" '+(preview?.total>0?'':'disabled')+'>确认清理</button>'+
      '</div><p>结束连接记录仅清理已完成或已失效的请求。正在发送的消息及等待重试的任务不会删除。</p>'+
      '<p>服务器运行日志按日期或文件大小归档，清理时仅删除归档文件，当前日志文件继续正常写入。</p>'+
      previewHTML+'</div></section></div>';
  }
  function readLogCleanupInput(){
    const kind=document.getElementById("cleanup-kind")?.value||"";
    const mode=document.getElementById("cleanup-mode")?.value||"";
    const days=Number(document.getElementById("cleanup-days")?.value);
    if(!cleanupKinds.some(([value])=>value===kind)||!["retention","older","all"].includes(mode)){
      throw Error("请选择有效的日志类别和清理方式");
    }
    if(mode==="older"&&(!Number.isInteger(days)||days<1||days>3650)){
      throw Error("指定的保留天数必须在 1 至 3650 之间");
    }
    return {kind,mode,days:mode==="older"?days:0};
  }
  async function readCSVResponse(reply, failureMessage){
    const contentType=String(reply.headers.get("Content-Type")||"").split(";")[0].trim().toLowerCase();
    if(!reply.ok||contentType!=="text/csv"){
      const error=contentType==="application/json"?await reply.json().catch(()=>({})):{};
      throw Error(error?.error||error?.message||failureMessage+"，HTTP "+reply.status);
    }
    return reply.blob();
  }
  function downloadCSV(blob, filename){
    const url=URL.createObjectURL(blob),link=document.createElement("a");
    try{
      link.href=url;link.download=filename;
      document.body.append(link);link.click();
    }finally{link.remove();setTimeout(()=>URL.revokeObjectURL(url),30000);}
  }
  function clearAuditExportError(){
    const error=document.getElementById("audit-export-error");
    if(!error)return;
    const field=error.closest(".drawer")?.querySelector('[aria-describedby="audit-export-error"]');
    field?.removeAttribute("aria-invalid");
    field?.removeAttribute("aria-describedby");
    error.hidden=true;
    error.textContent="";
  }
  function showAuditExportError(name,message){
    const error=document.getElementById("audit-export-error"),field=document.getElementById("audit-filter-"+name);
    field.closest(".field").append(error);
    error.hidden=false;
    error.textContent=message;
    field.setAttribute("aria-invalid","true");
    field.setAttribute("aria-describedby",error.id);
    field.focus();
  }
  async function exportAudit(kind, filters, current){
    const controller=new AbortController(),timer=setTimeout(()=>controller.abort(),120000);
    try{
      const params=new URLSearchParams({kind,...filters});
      const result=await fetch(API+"/audit/export?"+params.toString(),{
        method:"GET",headers:{"api-token":state.token,"Accept":"text/csv"},
        cache:"no-store",credentials:"same-origin",signal:controller.signal
      });
      if(!current())return false;
      const blob=await readCSVResponse(result,"审计记录导出失败");
      if(!current())return false;
      downloadCSV(blob,kind+".csv");
      toast("已生成 CSV 文件");
      return true;
    }catch(err){
      if(current())toast(err.name==="AbortError"?"审计记录导出超时，请重试":err.message,true);
      return false;
    }finally{clearTimeout(timer);}
  }
  async function saveLocalInstaller(file,platform,settings){
    if(!window.RustDeskLocalBuilder?.build)throw Error('本地安装包组件未加载');
    const result=await window.RustDeskLocalBuilder.build(file,platform,settings);
    const link=document.createElement('a'),url=URL.createObjectURL(result.blob);
    try{
      link.href=url;link.download=result.name;document.body.append(link);link.click();
    }finally{link.remove();setTimeout(()=>URL.revokeObjectURL(url),30000);}
    toast('已生成 '+result.name);
  }
  function clientBuilderPage(){
    const current=state.clientEditing||{},profiles=state.clientProfiles||[],tasks=state.clientTasks||[];
    const knownVersions=Array.isArray(state.clientVersions)?state.clientVersions:[];
    const platform=current.platform||"windows-x64";
    const suggested=knownVersions.find(item=>Array.isArray(item.platforms)&&item.platforms.includes(platform));
    const selectedVersion=current.version||(suggested?.version||"");
    const versionHint=state.loading?"正在读取官方版本列表…":state.clientVersionsFailed?"官方版本列表读取失败。可以手动填写有效版本，或使用页面刷新重试。":!knownVersions.length?"暂无可选官方版本。可以手动填写有效版本。":"可以选择最近发布的官方版本，也可以手动填写较早版本。";
    const versionField='<div class="field"><label for="client-version">RustDesk 官方版本</label>'+
      '<input type="text" id="client-version" name="version" required maxlength="30" '+
      'pattern="[0-9]{1,3}[.][0-9]{1,3}[.][0-9]{1,4}" '+
      'list="client-version-options" placeholder="例如 1.5.3" value="'+esc(selectedVersion)+'">'+
      '<datalist id="client-version-options">'+knownVersions.map(item=>
        '<option value="'+esc(item.version)+'">'+esc(item.version)+'</option>').join("")+
      '</datalist><small role="status">'+esc(versionHint)+'系统会检查所选版本是否提供对应平台的安装文件。</small></div>';
    const defaults=state.clientServerDefaults||{};
    const defaultsHint=state.loading?"正在读取服务器默认配置…":state.clientServerDefaultsFailed?"服务器配置读取失败。请手动确认地址和公钥，或使用页面刷新重试。":!defaults.host||!defaults.public_key?"服务器当前未提供完整的默认地址和公钥，请手动填写缺少的字段。":"新建配置时自动填写本 API 服务器的地址和公钥。可根据客户端使用的网络环境修改这些字段。";
    const fieldValue=name=>Object.prototype.hasOwnProperty.call(current,name)?
      String(current[name]??""):String(defaults[name]??"");
    const textField=(name,title,required=false)=>
      '<div class="field"><label for="client-'+name+'">'+title+'</label>'+
      '<input id="client-'+name+'" name="'+name+'" value="'+esc(fieldValue(name))+'" '+
      (required?"required":"")+' autocomplete="off"></div>';
    const fields='<form id="client-profile-form" class="tips">'+
      '<input type="hidden" name="id" value="'+esc(current.id||"")+'">'+
      '<div class="form-grid">'+textField("name","配置名称",true)+
      '<div class="field"><label for="client-platform">客户端平台</label><select name="platform" id="client-platform">'+
      [["windows-x64","Windows x64"],["windows-arm64","Windows ARM64"],
       ["linux-x64","Linux x64（Debian/Ubuntu）"],["linux-arm64","Linux ARM64（Debian/Ubuntu）"],
       ["macos-x64","macOS x64"],["macos-arm64","macOS ARM64"]].map(([id,label])=>
        '<option value="'+id+'" '+((current.platform||"windows-x64")===id?"selected":"")+'>'+label+'</option>').join("")+
      '</select></div>'+versionField+
      textField("host","RustDesk ID 服务器地址（可带端口）",true)+
      textField("public_key","服务器公钥（Base64，32 字节）",true)+
      textField("api_server","API 地址（可留空）")+
      textField("relay_server","中继服务器地址（可留空）")+
      '</div><p class="client-builder-defaults-note" role="status">'+esc(defaultsHint)+'</p>'+
      '<div class="head-actions"><button class="btn btn-primary" type="button" data-action="client-save">保存配置</button>'+
      '<button class="btn" type="button" data-action="client-new">新建配置</button></div></form>';
    const profileList=profiles.map(profile=>'<div class="status-row client-profile-row"><span><strong>'+esc(profile.name)+'</strong>'+
      '<span class="cell-sub">'+esc(profile.platform)+' · RustDesk '+esc(profile.version)+' · '+esc(profile.host)+'</span></span>'+
      '<span class="head-actions">'+
      '<button class="btn btn-sm" data-action="client-edit" data-id="'+esc(profile.id)+'">编辑</button>'+
      '<button class="btn btn-sm btn-primary" data-action="client-build" data-id="'+esc(profile.id)+'">获取官方安装包</button>'+
      '<button class="btn btn-sm btn-danger" data-action="client-delete" data-id="'+esc(profile.id)+'">删除配置</button>'+
      '</span></div>').join("")||'<p class="tips">暂无客户端配置，可以填写上方表单创建。</p>';
    const status={pending:"等待处理",building:"正在获取官方安装包",ready:"安装包已准备好",failed:"处理失败"};
    const hasHistoryRange=Object.values(dateBoundsForLog("clientBuilder")).some(Boolean);
    const history=state.loading?'<p role="status">正在读取构建历史…</p>':tasks.map(task=>'<div class="status-row client-task-row"><span><strong>任务 #'+esc(task.id)+'</strong>'+
      '<span class="cell-sub">'+esc(task.platform)+' · RustDesk '+esc(task.version)+' · '+esc(status[task.status]||task.status)+
      (task.error?' · '+esc(task.error):'')+'</span></span>'+
      (task.status==="ready"?'<button class="btn btn-sm" data-action="client-download" data-id="'+esc(task.id)+'">下载安装程序</button>':
       task.status==="failed"?'<button class="btn btn-sm" data-action="client-retry" data-id="'+esc(task.id)+'">重新处理</button>':
       '<span class="pill muted">'+esc(status[task.status]||"处理中")+'</span>')+
      '</div>').join("")||'<p class="tips">'+(hasHistoryRange?'此日期范围内没有构建任务。':'尚未创建安装包任务。')+'</p>';
    return pageHeading("客户端安装包构建",
      "可选择 RustDesk 已发布的官方版本。Windows 使用包含服务器配置的安装文件名，Linux 和 macOS 提供原始安装程序与配置脚本。",
      '<button type="button" class="btn" data-action="refresh">刷新任务状态</button>')+
      '<section class="panel"><div class="panel-header"><h2 class="panel-title">客户端预设配置</h2></div>'+fields+'</section>'+
      '<section class="panel" style="margin-top:16px"><div class="panel-header"><h2 class="panel-title">使用本地安装文件生成</h2></div>'+
      '<div class="tips"><p>Windows 保留 EXE 内容，将配置写入文件名。Linux 和 macOS 将原安装文件与配置脚本打包为 ZIP。</p>'+
      '<div class="field"><label for="client-local-file">本地安装文件（Windows EXE、Linux DEB 或 macOS DMG）</label>'+
      '<input type="file" id="client-local-file" accept=".exe,.deb,.dmg" aria-label="选择本地安装文件">'+
      '<small id="client-source-description" aria-live="polite"></small></div>'+
      '<div class="head-actions"><button type="button" class="btn btn-primary" data-action="client-build-local" disabled>使用上方配置生成</button><button type="button" class="btn" data-action="client-clear-file" hidden>清除本地文件</button></div></div></section>'+
      '<section class="panel" style="margin-top:16px"><div class="panel-header"><h2 class="panel-title">已保存的配置</h2></div>'+
      '<div class="tips">'+profileList+'</div>'+pagination({scope:"profiles",current:state.clientProfilePageNo,total:state.clientProfilesTotal})+'</section>'+
      '<section class="panel" style="margin-top:16px"><div class="panel-header"><h2 class="panel-title">历史构建任务及安装包</h2></div>'+logDateForm("clientBuilder")+
      '<div class="tips">'+history+'</div>'+(state.loading?"":pagination({scope:"tasks",current:state.clientTaskPageNo,total:state.clientTasksTotal}))+'</section>'+
      '<p class="subtitle" style="margin-top:12px">安装文件来自 RustDesk 官方发行版。对官方公布 SHA-256 的版本核对摘要；未公布摘要的旧版本会在下载时计算并保存 SHA-256。Linux 和 macOS 压缩包内包含原始安装文件与配置脚本，请在目标系统检查安装和连接。</p>';
  }
  function notificationsPage(){
    const p=pages.notifications, settings=state.notifications?.settings||{};
    const configured=new Set(String(settings.events||"").split(","));
    const options=[
      ["login.failure","登录失败"],["deployment.changed","设备登记状态变更"],
      ["session.disconnect_requested","结束远程连接请求"],["session.ended","远程连接已结束"],
      ["audit.file","文件传输"]
    ];
    const checkboxes=options.map(([value,label])=>
      '<label class="check"><input type="checkbox" name="event" value="'+esc(value)+'" '+
      (configured.has(value)?"checked":"")+'>'+esc(label)+'</label>').join("");
    const body='<form id="notification-form" class="tips">'+
      '<label class="check"><input type="checkbox" name="enabled" '+
      (settings.enabled?"checked":"")+'>启用邮件事件通知</label>'+
      '<div class="field"><label for="notification-recipients">通知收件邮箱</label>'+
      '<textarea id="notification-recipients" name="recipients" rows="3" placeholder="一行一个邮箱地址，最多 5 位">'+
      esc(String(settings.recipients||"").replaceAll(",","\n"))+'</textarea>'+
      '<small>先在 SMTP 邮件服务页面启用邮件发送。收件邮箱最多填写五个。</small></div>'+
      '<div class="field"><label>需要通知的事件</label><div class="option-grid">'+checkboxes+'</div></div>'+
      '<button class="btn btn-primary" type="submit">保存通知设置</button></form>';
    const config=canPageAction("notifications","edit")?
      '<section class="panel">'+body+'</section>':
      '<section class="panel"><p class="tips">您拥有查看通知发送记录的权限。</p></section>';
    return pageHeading("邮件事件通知","选择需要接收邮件的事件，检查已发送邮件和失败原因。")+
      config+'<section class="panel" style="margin-top:16px">'+
      '<div class="panel-header"><h2 class="panel-title">发送记录</h2><button class="btn btn-sm" data-action="refresh">刷新</button></div>'+
      logDateForm("notifications")+(state.loading?'<p class="tips" role="status">正在读取邮件发送记录…</p>':
        table(p,state.rows,[Object.values(dateBoundsForLog("notifications")).some(Boolean)?"此日期范围内没有邮件发送记录":"暂无邮件发送记录","请调整日期范围或选择全部日期。"])+pagination())+'</section>';
  }
  function mailPage(){
    const m=state.mail||{};
    const security=m.security||"starttls";
    const options=[["starttls","STARTTLS（通常为 587 端口）"],["tls","TLS 加密连接（通常为 465 端口）"],["none","不加密（适用于可信的内部邮件服务）"]]
      .map(([value,label])=>'<option value="'+value+'" '+(value===security?"selected":"")+'>'+label+'</option>').join("");
    const textField=(name,label,value,type="text")=>
      '<div class="field"><label for="mail-'+name+'">'+esc(label)+'</label><input id="mail-'+name+
      '" type="'+type+'" name="'+name+'" value="'+esc(value||"")+'" autocomplete="off"></div>';
    const inputs=
      '<label class="field"><span>启用邮件发送</span><input name="enabled" type="checkbox" '+(m.enabled?"checked":"")+'></label>'+
      textField("host","SMTP 主机",m.host)+
      '<div class="field"><label for="mail-port">端口</label><input id="mail-port" name="port" type="number" min="1" max="65535" value="'+esc(m.port||587)+'" required></div>'+
      '<div class="field"><label for="mail-security">连接方式</label><select id="mail-security" name="security">'+options+'</select></div>'+
      textField("username","SMTP 用户名",m.username)+
      '<div class="field"><label for="mail-password">SMTP 密码</label><input id="mail-password" name="password" type="password" autocomplete="new-password" placeholder="'+(m.password_configured?"留空可保留已配置的密码":"请输入 SMTP 密码（可留空）")+'">'+
      '<small>保存密码前需在服务器设置 RUSTDESK_API_MAIL_ENCRYPTION_KEY。</small></div>'+
      '<label class="field"><span>清除已保存的 SMTP 密码</span><input name="clear_password" type="checkbox"></label>'+
      textField("sender_email","发件邮箱",m.sender_email,"email")+
      textField("sender_name","发件人名称",m.sender_name)+
      textField("base_url","用户访问控制台的公开地址",m.base_url,"url");
    return pageHeading("SMTP 邮件服务","配置邮件发送后，可以向团队成员发送测试邮件并用于账户恢复。")+
      '<div class="mail-page-grid"><section class="panel mail-settings-card"><div class="panel-header"><div><h2 class="panel-title">发送邮件设置</h2>'+
      '<p class="panel-sub">SMTP 配置保存在数据库中。密码经过加密保存，不会再次显示原文。</p></div></div>'+
      '<form id="mail-settings-form" class="tips"><div class="form-grid">'+inputs+'</div>'+
      '<button class="btn btn-primary" type="submit" style="margin-top:16px">保存邮件设置</button></form></section>'+
      '<section class="panel mail-test-card"><div class="panel-header"><div><h2 class="panel-title">发送测试邮件</h2><p class="panel-sub">先保存 SMTP 配置，再向指定邮箱发送测试邮件。</p></div></div>'+
      '<form id="mail-test-form" class="tips"><div class="form-grid">'+textField("to","收件邮箱","","email")+
      '</div><button type="submit" class="btn btn-primary" style="margin-top:16px">发送测试邮件</button></form></section></div>';
  }


  function pushPage(){
    const existing=state.pushEditing||{};
    const selected=existing.kind||"messagepusher";
    const kinds=[["messagepusher","MessagePusher"],["smtp","SMTP 邮件"],["serverchan","Server酱 Turbo"],["webhook","HTTP JSON"]];
    const typeLabel=Object.fromEntries(kinds);
    const eventLabels=state.pushEvents.length?state.pushEvents:[
      {code:"device.online",name:"设备上线"},{code:"device.offline",name:"设备离线"},
      {code:"device.registered",name:"新设备登记"},{code:"connection.started",name:"远程连接建立"},
      {code:"connection.ended",name:"远程连接结束"},{code:"audit.file",name:"文件传输"},
      {code:"audit.alarm",name:"设备安全告警"}
    ];
    const enabledEvents=new Set(existing.events||[]);
    const textField=(name,label,value="",type="text",placeholder="")=>
      '<div class="field"><label for="push-'+name+'">'+esc(label)+'</label><input id="push-'+name+
      '" name="'+name+'" type="'+type+'" value="'+esc(value||"")+'" placeholder="'+esc(placeholder)+
      '" autocomplete="off"></div>';
    const fieldSet=
      '<div class="form-grid">'+textField("name","渠道名称",existing.name||"", "text","例如：个人 Telegram 推送")+
      '<div class="field"><label for="push-kind">推送方式</label><select id="push-kind" name="kind" '+(existing.id?'disabled':'')+'>'+
      kinds.map(([code,label])=>'<option value="'+code+'" '+(selected===code?'selected':'')+'>'+label+'</option>').join("")+
      '</select></div></div>'+
      '<label class="check"><input type="checkbox" name="enabled" '+(existing.enabled!==false?'checked':'')+'>启用此渠道</label>'+
      '<div data-push-kind="messagepusher" '+(selected!=="messagepusher"?'hidden':'')+' class="form-grid">'+
      textField("mp_base_url","MessagePusher 服务地址",selected==="messagepusher"?existing.base_url:"","url","https://push.example.com")+
      textField("mp_api_key","发送密钥", "", "password",existing.api_key_configured?"已保存，留空保持不变":"mpk_...")+
      '</div>'+
      '<div data-push-kind="serverchan" '+(selected!=="serverchan"?'hidden':'')+' class="form-grid">'+
      textField("sc_base_url","Server酱 API 地址",selected==="serverchan"?existing.base_url||"https://sctapi.ftqq.com":"https://sctapi.ftqq.com","url","https://sctapi.ftqq.com")+
      textField("sc_api_key","SendKey", "", "password",existing.api_key_configured?"已保存，留空保持不变":"SCT...")+
      '</div>'+
      '<div data-push-kind="webhook" '+(selected!=="webhook"?'hidden':'')+' class="form-grid">'+
      textField("wh_base_url","接收 JSON 的 HTTPS 地址",selected==="webhook"?existing.base_url:"","url","https://example.com/events")+
      textField("wh_api_key","Bearer 密钥（选填）","","password",existing.api_key_configured?"已保存，留空保持不变":"接收服务要求时填写")+
      '<p class="panel-sub">事件会以 POST 请求发送到填写的完整地址，正文为 JSON。</p></div>'+
      '<div data-push-kind="smtp" '+(selected!=="smtp"?'hidden':'')+' class="form-grid">'+
      textField("smtp_host","SMTP 主机",existing.smtp_host)+
      '<div class="field"><label for="push-smtp-port">SMTP 端口</label><input id="push-smtp-port" name="smtp_port" type="number" min="1" max="65535" value="'+esc(existing.smtp_port||587)+'"></div>'+
      '<div class="field"><label for="push-smtp-security">连接加密</label><select id="push-smtp-security" name="smtp_security">'+
      [["starttls","STARTTLS"],["tls","TLS"],["none","不加密（仅可信内网）"]].map(([code,label])=>
        '<option value="'+code+'" '+((existing.smtp_security||"starttls")===code?'selected':'')+'>'+label+'</option>').join("")+'</select></div>'+
      textField("smtp_username","SMTP 用户名",existing.smtp_username)+
      textField("smtp_password","SMTP 密码","","password",existing.password_configured?"已保存，留空保持不变":"请填写邮箱授权码")+
      textField("smtp_from","发件邮箱",existing.smtp_from,"email")+
      textField("smtp_to","收件邮箱",existing.smtp_to,"email")+
      '</div>'+
      '<div class="field"><label>订阅事件</label><div class="option-grid">'+
      eventLabels.map(e=>'<label class="check"><input type="checkbox" name="event" value="'+esc(e.code)+
        '" '+(enabledEvents.has(e.code)?'checked':'')+'>'+esc(e.name)+'</label>').join("")+
      '</div></div>'+
      '<div class="head-actions"><button type="submit" class="btn btn-primary">保存推送渠道</button>'+
      '<button class="btn" type="button" data-action="push-new">新建渠道</button></div>';
    const config='<section class="panel"><div class="panel-header"><div><h2 class="panel-title">'+
      (existing.id?'编辑推送渠道':'添加推送渠道')+'</h2><p class="panel-sub">各渠道独立配置，并选择需要接收的设备事件。</p></div></div>'+
      '<form id="push-channel-form" class="tips" style="display:grid;gap:16px">'+
      '<input type="hidden" name="id" value="'+esc(existing.id||"")+'">'+fieldSet+'</form></section>';
    const channels=(state.pushChannels||[]).map(x=>
      '<div class="status-row"><span><strong>'+esc(x.name)+'</strong>'+
      '<span class="cell-sub">'+esc(typeLabel[x.kind]||x.kind)+' · '+(x.enabled?'已启用':'已停用')+
      ' · 已订阅 '+esc((x.events||[]).length)+' 种事件'+
      (x.kind==="smtp"?' · '+esc(x.smtp_to||""):'')+'</span></span>'+
      '<span class="head-actions"><button class="btn btn-sm" data-action="push-edit" data-id="'+esc(x.id)+'">编辑</button>'+
      '<button class="btn btn-sm" data-action="push-test" data-id="'+esc(x.id)+'" '+(x.enabled?'':'disabled')+'>测试</button>'+
      '<button class="btn btn-sm btn-danger" data-action="push-delete" data-id="'+esc(x.id)+'">删除</button></span></div>'
    ).join("")||'<p>尚未添加推送渠道。</p>';
    const historyRange=dateBoundsForLog("push");
    const filteredHistory=!!(historyRange.from_date||historyRange.to_date);
    const historyReady=!state.loading&&!state.error;
    const historySummary=state.loading?"正在读取发送记录…":
      (filteredHistory?"此日期范围内共 ":"共 ")+state.pushTotal+" 条发送记录。失败后可以重试。";
    const statusNames={pending:"等待发送",sending:"正在发送",retry:"等待重试",paused:"暂停发送",sent:"发送成功",failed:"发送失败"};
    const history=(state.pushHistory||[]).map(x=>
      '<div class="status-row"><span><strong>'+esc(x.title)+'</strong>'+
      '<span class="cell-sub">'+esc(statusNames[x.status]||x.status)+' · '+esc(x.event_type)+
      ' · 尝试 '+esc(x.attempts)+' 次 · '+date(x.created_at)+
      (x.last_error?' · '+esc(x.last_error):'')+'</span></span>'+
      (x.status==="failed"?'<button class="btn btn-sm" data-action="push-retry" data-id="'+esc(x.id)+'">重新发送</button>':'')+
      '</div>').join("")||'<p>'+(filteredHistory?"此日期范围内没有发送记录。":"目前没有发送记录。")+'</p>';
    const streamKeys=(state.pushStreamKeys||[]).map(x=>
      '<div class="status-row"><span><strong>'+esc(x.name)+'</strong><span class="cell-sub">'+esc(x.prefix)+
      ' · '+(x.revoked_at?'已撤销':x.expires_at&&Number(x.expires_at)*1000<Date.now()?'已过期':'可用')+
      (x.expires_at?' · 有效期至 '+date(x.expires_at):' · 长期有效')+'</span></span>'+
      (!x.revoked_at?'<button class="btn btn-sm btn-danger" data-action="push-stream-revoke" data-id="'+esc(x.id)+'">撤销</button>':'')+
      '</div>').join("")||'<p>尚未生成 SSE 订阅密钥。</p>';
    const streamSecret=state.pushStreamSecret?
      '<div class="field"><label for="push-stream-secret">新密钥（只显示这一次，请妥善保存）</label>'+
      '<div class="head-actions"><input id="push-stream-secret" class="form-control" readonly autocomplete="off" value="'+esc(state.pushStreamSecret)+'">'+
      '<button class="btn btn-sm" data-action="push-stream-copy" type="button">复制密钥</button></div></div>':'';
    const streamPanel='<section class="panel" style="margin-top:16px"><div class="panel-header"><div>'+
      '<h2 class="panel-title">SSE 实时订阅</h2><p class="panel-sub">生成的个人密钥仅拥有 events.read 权限。客户端使用 Authorization: Bearer 请求 /api/events/v1/stream，断开连接后可自动重连。</p>'+
      '</div></div><div class="tips">'+streamSecret+
      '<form id="push-stream-key-form" class="form-grid"><div class="field"><label>密钥名称</label>'+
      '<input name="name" required minlength="2" maxlength="100" placeholder="例如：家庭自动化" autocomplete="off"></div>'+
      '<div class="field"><label>有效天数（0 表示长期有效）</label><input name="expires_in_days" type="number" min="0" max="3650" value="365"></div>'+
      '<div class="field"><label>操作</label><button class="btn btn-primary" type="submit">生成 SSE 密钥</button></div></form>'+
      '<div style="margin-top:16px">'+streamKeys+'</div></div></section>';
    return pageHeading("消息推送","支持 MessagePusher、SMTP 邮件、Server酱和自定义 HTTP JSON 推送。SSE 可以直接订阅实时事件。")+
      '<section class="panel"><div class="panel-header"><h2 class="panel-title">已配置的渠道</h2>'+
      '<button class="btn btn-sm" data-action="refresh">刷新</button></div><div class="tips">'+channels+'</div></section>'+
      '<div style="margin-top:16px">'+config+'</div>'+streamPanel+
      '<section class="panel" style="margin-top:16px"><div class="panel-header"><div><h2 class="panel-title">发送记录</h2>'+
      '<p class="panel-sub" role="'+(state.error?'alert':'status')+'">'+esc(historySummary)+'</p></div></div>'+
      logDateForm("push")+(historyReady?'<div class="tips">'+history+'</div>'+pagination():"")+'</section>';
  }

  function profile(){
    const m=state.mfa||{};
    const mfaText=m.enabled?
      "已启用身份验证器双重认证，剩余恢复码："+esc(m.remaining_recovery_codes??0)+" 个。":
      "尚未启用双重认证，开启后登录需要输入动态验证码。";
    const mfaActions=m.enabled?
      '<button type="button" class="btn" data-action="mfa-regenerate">重新生成恢复码</button>'+
      '<button type="button" class="btn btn-danger" data-action="mfa-disable">解除双重认证</button>':
      '<button type="button" class="btn btn-primary" data-action="mfa-setup">启用 TOTP 双重认证</button>';
    const email=state.emailVerification||{};
    const emailDescription=email.email?
      "当前邮箱："+esc(email.email)+(email.enabled?"（已启用登录验证）":"（尚未启用邮箱登录验证）"):
      "当前账户尚未设置邮箱，请先验证新的邮箱地址。";
    const emailButton=email.enabled?
      '<button type="button" class="btn btn-danger" data-action="email-verification-disable">关闭邮箱登录验证</button>':
      '<button type="button" class="btn btn-primary" data-action="email-verification-setup" '+
      (!email.mail_configured||!email.email?'disabled':'')+'>发送邮箱验证码并启用</button>';
    const account=state.user||{};
    const passkeys=Array.isArray(state.passkeys)?orderedPasskeys(state.passkeys):[];
    const capped=passkeys.length>=25;
    const passkeyRows=passkeys.length?passkeys.map(item=>{
      const label=passkeyDisplayName(item),id=Number(item.id);
      const editing=state.passkeyRename===id;
      return '<div class="passkey-item"><div class="passkey-item-info"><strong>'+esc(label)+'</strong>'+
        '<span>添加于 '+date(item.created_at)+(item.last_used_at?' · 最后成功使用：'+date(item.last_used_at):" · 从未使用")+'</span></div>'+
        (editing?'<form id="passkey-rename-form" class="passkey-rename-form" aria-label="修改通行密钥名称"><div class="field">'+
          '<label for="passkey-rename-name">新名称</label><input id="passkey-rename-name" name="name" maxlength="80" required value="'+esc(state.passkeyRenameDraft??label)+'"></div>'+
          '<div class="passkey-item-actions"><button class="btn btn-sm btn-primary" type="submit">保存</button>'+
          '<button class="btn btn-sm" type="button" data-action="passkey-rename-cancel">取消</button></div></form>':
          '<div class="passkey-item-actions"><button type="button" class="btn btn-sm" data-action="passkey-rename" data-id="'+id+'" aria-label="修改通行密钥名称：'+esc(label)+'">改名</button>'+
          '<button type="button" class="btn btn-sm btn-danger" data-action="passkey-revoke" data-id="'+id+'" aria-label="移除通行密钥：'+esc(label)+'">移除</button></div>')+
        '</div>';
    }).join(""):'<p class="passkey-empty">您还没有添加通行密钥。</p>';
    const passkeyCard='<section class="panel profile-card"><div class="panel-header"><div><h2 class="panel-title">通行密钥</h2>'+
      '<p class="panel-sub">使用指纹、面容或屏幕锁验证后登录。</p></div></div>'+
      '<div class="profile-card-body"><p>通行密钥与访问域名绑定。添加后可直接登录。</p>'+
      '<div class="passkey-register-row"><div class="field"><label for="passkey-name">通行密钥名称</label>'+
      '<input id="passkey-name" maxlength="80" aria-describedby="passkey-name-hint" value="'+esc(state.passkeyDraft??state.passkeyDefaultName)+'"><small id="passkey-name-hint">例如：工作电脑或手机</small></div>'+
      '<button class="btn btn-primary" type="button" data-action="passkey-register"'+(capped?' disabled aria-describedby="passkey-limit"':'')+'>添加通行密钥</button></div>'+
      (capped?'<p id="passkey-limit" class="warning">已达到 25 把通行密钥上限，请先手动移除一把。</p>':"")+
      '<div class="field"><label for="passkey-sort">按使用情况排序</label><select id="passkey-sort" aria-describedby="passkey-sort-hint">'+
      '<option value="recent"'+(state.passkeySort==="recent"?" selected":"")+'>最近使用优先</option>'+
      '<option value="oldest"'+(state.passkeySort==="oldest"?" selected":"")+'>最早使用优先</option>'+
      '<option value="unused"'+(state.passkeySort==="unused"?" selected":"")+'>从未使用优先</option></select>'+
      '<small id="passkey-sort-hint">最近/最早按成功使用时间，未用项放末尾；从未使用优先按添加时间由早到晚，其余按最早使用。长期不用可手动移除，请先确认有其他可用通行密钥；每个访问域名下最后一把不能移除。不会自动移除。</small></div>'+
      (state.passkeysError?'<p class="warning">'+esc(state.passkeysError)+'</p>':"")+
      '<div class="passkey-list">'+passkeyRows+'</div></div></section>';
    const hasLocalPassword=account.has_local_password!==false;
    const passwordTitle=hasLocalPassword?"修改登录密码":"设置备用登录密码";
    const passwordHint=hasLocalPassword?"更新密码后需要重新登录。":
      "SSO 或 LDAP 暂时不可用时，可使用本地密码登录。设置后需要重新登录。";
    const oldPasswordField=hasLocalPassword?
      '<div class="field"><label for="current-password">当前密码</label><input id="current-password" type="password" name="old_password" autocomplete="current-password" required></div>':"";
    const securityCards=passkeyCard+
      '<section class="panel profile-card"><div class="panel-header"><div><h2 class="panel-title">'+passwordTitle+'</h2><p class="panel-sub">'+passwordHint+'</p></div></div>'+
      '<form id="password-form" class="tips profile-card-body">'+oldPasswordField+
      '<div class="field"><label for="new-local-password">新密码</label><input id="new-local-password" type="password" name="new_password" autocomplete="new-password" minlength="8" maxlength="72" required></div>'+
      '<button class="btn btn-primary" type="submit">'+(hasLocalPassword?"保存新密码":"设置本地密码")+'</button></form></section>'+
      '<section class="panel profile-card"><div class="panel-header"><div><h2 class="panel-title">双重认证（TOTP）</h2><p class="panel-sub">'+mfaText+'</p></div></div><div class="tips profile-card-body">'+mfaActions+'</div></section>'+
      '<section class="panel profile-card"><div class="panel-header"><div><h2 class="panel-title">邮箱登录验证</h2><p class="panel-sub">'+emailDescription+'</p></div></div>'+
      '<div class="tips profile-card-body"><p>启用后通过邮件接收登录验证码。已启用 TOTP 时优先使用身份验证器。</p>'+
      emailButton+(!email.mail_configured?'<p>管理员尚未启用 SMTP 邮件服务。</p>':'')+'</div></section>';
    return pageHeading("个人设置","查看个人资料并管理账户登录与身份认证方式。")+
      '<section class="panel profile-summary"><div class="profile-summary-id">'+userAvatar(account.id||account.username,account.nickname||account.username,"profile-avatar",{url:account.avatar,byName:!account.id})+''+
      '<div><h2>'+esc(account.nickname||account.username||"当前账户")+'</h2><p>@'+esc(account.username||"")+'</p>'+
      '<div class="profile-avatar-actions"><button type="button" class="btn btn-sm" data-action="avatar-edit">修改头像</button>'+
      (account.avatar?'<button type="button" class="btn btn-sm" data-action="avatar-remove">移除头像</button>':"")+
      '<button type="button" class="btn btn-sm" data-action="edit-account-profile">编辑个人资料</button>'+
      '<button type="button" class="btn btn-sm" data-action="email-change" '+(email.mail_configured===false?'disabled':'')+'>'+(account.email?"修改邮箱":"设置邮箱")+'</button></div></div></div>'+
      '<div class="profile-summary-meta"><span>电子邮箱 <strong>'+esc(account.email||"未设置")+'</strong>'+(account.email&&email.verified?'<small>已验证</small>':"")+'</span><span>身份 <strong>'+(state.isAdmin?"系统管理员":"普通用户")+'</strong></span></div></section>'+
      '<div class="profile-grid">'+securityCards+'</div>';
  }
  function riskNotice(key){
      if(key==="jwt.key"||key==="app.internal-key"){
        return "更换通信密钥前，请核对 API 与 RustDesk Server 的对应设置，并安排客户端重新登录。";
      }
      if(key==="runtime.mail-encryption-key"||key==="runtime.push-encryption-key"){
        return "更换加密密钥前，请备份现有密钥与数据库，并确认已有加密凭据可以重新加密。";
      }
      if(key==="gorm.type"||key.startsWith("postgresql.")){
        return "切换数据库前，请在新数据库恢复原有业务数据。保存时将检查目标数据库连接和迁移版本。";
      }
      if(["storage.type","storage.local-dir","storage.s3-endpoint","storage.s3-bucket","storage.s3-prefix"].includes(key)){
        return "切换存储位置前，请先将原有文件复制到新位置，并保持文件标识不变。保存时将检查目标存储的读写权限。";
      }
      if(key==="gin.api-addr"||key==="gin.trust-proxy"){
        return "修改监听地址或可信代理前，请确认管理控制台的网络访问方式。";
      }
      if(key==="runtime.push-allow-private-urls"){
        return "此设置允许推送服务访问内部网络，启用前应确认相关网络访问权限。";
      }
      return "";
  }

  function settingsPage(){
    const current=state.settings||{items:[]},items=current.items||[];
    const groups=[
      {key:"general",label:"常规与账户",categories:["常规与登录","账户与安全","令牌","LDAP"]},
      {key:"server",label:"服务器与网络",categories:["RustDesk 服务","HTTP 服务","网络代理"]},
      {key:"storage",label:"数据库与存储",categories:["数据库","缓存","文件存储","对象存储"]},
      {key:"runtime",label:"附加服务与日志",categories:["附加服务","日志","其他"]},
      {key:"overview",label:"服务概况",categories:[]},
      {key:"all",label:"全部配置",categories:[]}
    ];
    const selected=groups.find(group=>group.key===state.settingsTab)||groups[0];
    const defaultCategory=selected.key==="general"?"账户与安全":selected.categories[0];
    const selectedCategory=selected.categories.includes(state.settingsCategory)?
      state.settingsCategory:(defaultCategory||"all");
    const filtered=items.filter(item=>
      (selected.key==="all"||selected.categories.includes(item.category))&&
      (selected.key==="all"||item.category===selectedCategory)&&
      (!state.settingsSearch||[item.key,item.name,item.description,item.environment]
        .join(" ").toLowerCase().includes(state.settingsSearch.toLowerCase())));
    const categories=[...new Set(filtered.map(item=>item.category))].sort();
    const subTabs=selected.categories.length>1?
      '<div class="settings-subtabs" role="tablist" aria-label="具体设置类别">'+
      selected.categories.map(category=>'<button type="button" class="settings-subtab '+(category===selectedCategory?"active":"")+
      '" data-action="settings-category" data-category="'+esc(category)+'" role="tab" aria-selected="'+(category===selectedCategory)+'">'+
      esc(category)+'</button>').join("")+'</div>':"";
    const tabs='<div class="settings-tabs" role="tablist" aria-label="设置分类">'+
      groups.map(group=>'<button type="button" class="settings-tab '+(group.key===selected.key?"active":"")+
        '" role="tab" aria-selected="'+(group.key===selected.key)+'" data-action="settings-tab" data-tab="'+group.key+'">'+
        esc(group.label)+'</button>').join("")+'</div>';
    const actions=[
      ["mail","SMTP 邮件服务"],["notifications","邮件通知"],["retention","日志保留期限"],
      ["policies","设备策略"],["controlRoles","控制角色"],["relayNodes","中继节点"],
      ["accessRules","连接访问规则"],["clientBuilder","安装包任务"],["push","个人推送"],
      ["oauth","OIDC / SSO"],["adminRoles","管理员权限角色"],["profile","个人双重认证"]
    ];
    const summary=state.settingsOverview||{},outbox=summary.outbox||{};
    const specialized=summary.summary||{};
    const mailInfo=specialized.smtp_settings||{};
    const noticeInfo=specialized.notification_settings||{};
    const retainInfo=specialized.audit_retention||{};
    const specializedDetails='<div class="settings-highlights">'+
      '<div class="settings-highlight"><h3>SMTP 邮件服务</h3>'+
      '<p>SMTP：'+esc(mailInfo.enabled?"已启用":"未启用")+'</p>'+
      '<p>服务地址：'+esc(mailInfo.host||"未配置")+(mailInfo.port?'：'+esc(mailInfo.port):"")+'</p>'+
      '<p>发件邮箱：'+esc(mailInfo.sender_email||"未配置")+'</p></div>'+
      '<div class="settings-highlight"><h3>管理员邮件通知</h3>'+
      '<p>状态：'+esc(noticeInfo.enabled?"已启用":"未启用")+'</p>'+
      '<p>事件：'+esc(noticeInfo.events||"未配置")+'</p></div>'+
      '<div class="settings-highlight"><h3>数据保留</h3>'+
      '<p>连接日志 '+esc(retainInfo.connection_days??0)+' 天；登录记录 '+
      esc(retainInfo.login_days??0)+' 天</p>'+
      '<p>0 天表示不自动清理。</p></div>'+
      '<div class="settings-highlight"><h3>策略与节点</h3>'+
      '<p>设备策略：'+esc(specialized.device_policies??0)+'；连接规则：'+
      esc(specialized.access_rules??0)+'</p>'+
      '<p>中继节点：'+esc(specialized.relay_nodes??0)+'；个人推送渠道：'+
      esc(specialized.push_channels??0)+'</p></div></div>';
    const links=actions.map(([id,label])=>'<button type="button" class="btn btn-sm settings-feature-link" data-view="'+id+'"><span>'+esc(label)+'</span>'+icon("arrow",14)+'</button>').join("");
    const itemView=item=>{
      const id="setting-value-"+item.key;
      const saved=item.override_enabled?item.stored_value:item.current_value;
      let input="";
      if(item.sensitive){
        input='<input id="'+esc(id)+'" type="password" autocomplete="new-password" placeholder="'+
          (item.override_enabled?"留空保持原来的覆盖值":"填写需要覆盖的新值")+'">';
      }else if(item.key==="admin.avatar-policy"){
        input='<select id="'+esc(id)+'">'+(!Object.prototype.hasOwnProperty.call(avatarPolicyChoices,saved)?'<option value="" disabled selected>请选择</option>':"")+Object.entries(avatarPolicyChoices).map(([value,label])=>'<option value="'+esc(value)+'" '+(saved===value?"selected":"")+'>'+esc(label)+'</option>').join("")+'</select>';
      }else if(item.key==="storage.type"){
        input='<select id="'+esc(id)+'"><option value="local" '+(saved==="local"?"selected":"")+'>本地文件系统</option><option value="s3" '+(saved==="s3"?"selected":"")+'>S3 兼容对象存储</option></select>';
      }else if(item.value_type==="bool"){
        const selected=String(saved)==="true"||String(saved)==="1";
        input='<select id="'+esc(id)+'"><option value="true" '+(selected?"selected":"")+
          '>启用</option><option value="false" '+(!selected?"selected":"")+
          '>停用</option></select>';
      }else{
        input='<input id="'+esc(id)+'" type="'+(item.value_type==="int"?"number":"text")+
          '" value="'+esc(saved??"")+'" autocomplete="off">';
      }
      const run=item.sensitive?(item.configured?"已配置（隐藏具体内容）":"未配置"):
        (item.key==="admin.avatar-policy"?esc(avatarPolicyChoices[item.current_value]||"未确认"):item.current_value===""?"（空字符串）":esc(item.current_value));
      const warning=riskNotice(item.key);
      const status=item.pending_restart?
        '<span class="pill warn">待重启生效</span>':
        '<span class="pill muted">运行中</span>';
      const storageField=item.key.startsWith("storage.");
      return '<article class="panel settings-item" data-setting-item="'+esc(item.key)+'">'+
        '<div class="panel-header settings-item-head"><div><h2 class="panel-title">'+esc(item.name)+'</h2>'+
        '<p class="panel-sub"><code>'+esc(item.key)+'</code></p></div>'+status+'</div>'+
        '<div class="settings-item-body">'+
        '<p class="settings-item-description">'+esc(item.description)+'</p>'+
        (warning?'<p class="settings-item-warning" role="note">'+esc(warning)+'</p>':"")+
        '<div class="settings-current"><div><span class="settings-meta-label">当前运行值</span>'+
        '<strong class="settings-current-value">'+run+'</strong></div>'+
        '<span class="pill">'+esc(item.source)+'</span></div>'+
        '<p class="settings-item-meta">环境变量：<code>'+esc(item.environment)+'</code> · '+
        (item.bootstrap?'本机启动设置':'数据库中的应用设置')+(item.key==="admin.avatar-policy"?' · 保存后生效':' · 修改后重新启动 API')+'</p>'+
        (item.active?
          '<div class="field"><label for="'+esc(id)+'">网页覆盖值</label>'+input+'</div>'+
          (storageField&&item.sensitive?'<label class="settings-item-meta"><input type="checkbox" id="'+esc(id+'-clear')+'"> 清空此凭据</label>':"")+
          '<div class="settings-item-actions">'+(storageField?'<button type="button" class="btn btn-primary btn-sm" data-action="storage-settings-save">保存文件存储配置</button>':
          '<button type="button" class="btn btn-primary btn-sm" data-action="setting-save" data-id="'+esc(item.key)+'">保存并启用覆盖</button>')+
          (item.override_enabled?'<button type="button" class="btn btn-sm" data-action="setting-reset" data-id="'+esc(item.key)+'">关闭网页覆盖</button>':"")+
          '</div>':'<p class="settings-item-meta">此项尚未在当前程序中使用。</p>')+
        '</div></article>';
    };
    const show=categories.map(category=>'<section class="settings-category-section"><h2 class="settings-category-title">'+esc(category)+
      ' <span>'+filtered.filter(item=>item.category===category).length+' 项</span></h2>'+
      '<div class="settings-grid">'+filtered.filter(item=>item.category===category).map(itemView).join("")+'</div></section>').join("")||
      '<div class="empty">没有匹配的设置项。</div>';
    const history=(state.settingsHistory||[]).map(row=>
      '<div class="status-row"><span><strong>'+esc(row.setting_key)+'</strong>'+
      '<span class="cell-sub">'+(row.enabled?"启用网页覆盖":"关闭网页覆盖")+
      ' · '+esc(row.storage==="bootstrap"?"启动设置":"应用设置")+'</span></span>'+
      '<span class="cell-sub">'+esc(date(row.changed_at))+'</span></div>').join("");
    const push=outbox.push||{},mail=outbox.notification||{};
    const runtimeCounters=summary.runtime_counters||null;
    const diagnostic=runtimeCounters?.diagnostics;
    const counterText=value=>typeof value==="string"&&/^[0-9]+$/.test(value)?esc(value):"暂无";
    const runtimeStatus=runtimeCounters?'<section class="panel settings-section"><div class="panel-header"><h2 class="panel-title">本进程日志与事件计数</h2></div>'+
      '<div class="settings-section-body"><p class="settings-section-intro">计数自本进程启动后累计，重启清零，手动刷新更新。诊断日志不等同于已持久化的审计记录；事件提交/处理异常不同于任务列表中的发送失败。</p>'+
      '<div class="settings-outbox-grid"><div class="settings-outbox-card"><h3>普通诊断日志</h3>'+
      '<p>丢弃条数：<strong>'+ (diagnostic?.available===true?counterText(diagnostic.dropped_entries):"暂无") +'</strong></p>'+
      '<p>输出失败次数：<strong>'+ (diagnostic?.available===true?counterText(diagnostic.sink_errors):"暂无") +'</strong></p></div>'+
      '<div class="settings-outbox-card"><h3>事件提交与处理</h3>'+
      '<p>个人推送提交/处理异常：<strong>'+counterText(runtimeCounters.push_rejected)+'</strong></p>'+
      '<p>管理员邮件提交异常：<strong>'+counterText(runtimeCounters.notification_rejected)+'</strong></p></div></div></div></section>':"";

    const failure=(state.settingsFailed||[]).map(row=>
      '<div class="status-row"><span><strong>事件 #'+esc(row.Id||row.id)+'</strong>'+
      '<span class="cell-sub">失败次数：'+esc(row.Attempts||row.attempts||0)+' · '+
      esc(row.LastError||row.last_error||"")+'</span></span>'+
      '<button class="btn btn-sm" data-action="settings-outbox-retry" data-id="'+esc(row.Id||row.id)+
      '" data-category="'+esc(state.settingsFailedCategory)+'">重试</button></div>').join("");
    const catalog='<section class="panel settings-section settings-filter"><div class="settings-section-body settings-filter-body">'+
      '<div class="field"><label for="settings-search">搜索当前分类中的设置</label>'+
      '<input id="settings-search" value="'+esc(state.settingsSearch)+
      '" placeholder="输入名称、用途、配置名称或环境变量"></div>'+
      '<p class="settings-section-intro">本分类显示 '+filtered.length+' 项，共 '+items.length+
      ' 项配置。保存网页设置后，请按提示重新启动 API。</p>'+
      '</div></section>'+show;
    const overview='<section class="panel settings-section"><div class="panel-header"><h2 class="panel-title">专项功能</h2></div>'+
      '<div class="settings-section-body">'+
      '<p class="settings-section-intro">邮件、策略和用户推送等设置继续使用各自的管理页面。</p>'+
      '<nav class="settings-feature-links" aria-label="专项功能">'+links+'</nav>'+
      specializedDetails+'</div></section>'+
      '<section class="panel settings-section"><div class="panel-header"><h2 class="panel-title">通知任务状态</h2></div>'+
      '<div class="settings-section-body">'+
      '<div class="settings-outbox-grid">'+
      '<div class="settings-outbox-card"><h3>个人推送</h3><p><strong>'+esc(push.pending||0)+'</strong> 条等待处理，<strong>'+esc(push.failed||0)+'</strong> 条失败</p>'+
      '<p class="settings-outbox-time">最早待处理事件：'+esc(push.oldest_pending_at?date(push.oldest_pending_at):"暂无")+'</p></div>'+
      '<div class="settings-outbox-card"><h3>管理员邮件</h3><p><strong>'+esc(mail.pending||0)+'</strong> 条等待处理，<strong>'+esc(mail.failed||0)+'</strong> 条失败</p>'+
      '<p class="settings-outbox-time">最早待处理事件：'+esc(mail.oldest_pending_at?date(mail.oldest_pending_at):"暂无")+'</p></div></div>'+
      '<div class="settings-outbox-actions" role="group" aria-label="失败事件类别">'+
      '<button type="button" class="btn btn-sm '+(state.settingsFailedCategory==="push"?"btn-primary":"")+
      '" data-action="settings-outbox-category" data-category="push">个人推送的失败事件</button>'+
      '<button type="button" class="btn btn-sm '+(state.settingsFailedCategory==="notification"?"btn-primary":"")+
      '" data-action="settings-outbox-category" data-category="notification">管理员邮件的失败事件</button></div>'+
      logDateForm("settingsOutbox")+(state.loading?settingsPreviewLoading():settingsLogPageNote("settingsOutbox",state.settingsFailed.length,settingsOutboxPreviewLimit)+(failure?'<div class="settings-failed-list">'+failure+'</div>':'<p class="settings-section-intro">'+esc(settingsLogEmptyText("settingsOutbox","此类别暂无处理失败的事件。"))+'</p>'))+
      '</div></section>'+runtimeStatus;
    return pageHeading("设置中心","按类别管理各项配置，查看当前运行值、来源与修改记录。")+tabs+subTabs+
      (selected.key==="overview"?overview+
        '<section class="panel settings-section settings-history"><div class="panel-header"><h2 class="panel-title">设置修改记录</h2></div>'+logDateForm("settings")+'<div class="settings-section-body">'+(state.loading?settingsPreviewLoading():settingsLogPageNote("settings",state.settingsHistory.length,settingsHistoryPreviewLimit)+(history||'<p>'+esc(settingsLogEmptyText("settings","此日期范围内没有设置修改记录。"))+'</p>'))+'</div></section>':
      catalog);
  }
  function renderPage(){
    if(state.error&&state.page==="push")return pageHeading(pages.push.name,"读取数据失败",button("重试","refresh",true))+'<section class="panel">'+logDateForm("push")+'<div class="warning" role="alert">暂时无法读取发送记录。请重新应用日期或重试。 '+esc(state.error)+'</div></section>';
    if(state.error&&state.page==="notifications")return pageHeading(pages.notifications.name,"读取数据失败",button("重试","refresh",true))+'<section class="panel">'+logDateForm("notifications")+'<div class="warning" role="alert">暂时无法读取邮件发送记录或通知设置。请重新应用日期或重试。 '+esc(state.error)+'</div></section>';
    if(state.error&&state.page==="clientBuilder")return pageHeading(pages.clientBuilder.name,"读取数据失败",button("重试","refresh",true))+'<section class="panel">'+logDateForm("clientBuilder")+'<div class="warning" role="alert">暂时无法读取构建历史或客户端预设配置。请重新应用日期或重试。 '+esc(state.error)+'</div></section>';
    if(state.error&&state.page==="settings"&&state.settingsTab==="overview"){
      return pageHeading(pages.settings.name,"读取数据失败",button("重试","refresh",true))+
        '<div class="warning" role="alert">暂时无法读取设置概览。请重新应用对应日期或重试。 '+esc(state.error)+'</div>'+
        '<section class="panel settings-section"><div class="panel-header"><h2 class="panel-title">设置修改记录</h2></div>'+logDateForm("settings")+'</section>'+
        '<section class="panel settings-section"><div class="panel-header"><h2 class="panel-title">失败的通知事件</h2></div>'+logDateForm("settingsOutbox")+'</section>';
    }
    if(state.error&&["contacts","server","settings","retention","mail","profile"].includes(state.page))return pageHeading(pages[state.page].name,"读取数据失败",button("重试","refresh",true))+'<div class="warning" role="alert">'+esc(state.error)+'</div>';
    if(state.page==="overview")return overview();
    if(state.page==="contacts")return contacts();
    if(state.page==="shared")return shared();
    if(state.page==="server")return server();
    if(state.page==="settings")return settingsPage();
    if(state.page==="retention")return retentionPage();
    if(state.page==="mail")return mailPage();
    if(state.page==="notifications")return notificationsPage();
    if(state.page==="clientBuilder")return clientBuilderPage();
    if(state.page==="push")return pushPage();
    if(state.page==="profile")return profile();
    return genericList();
  }
  function lookupKind(name,row){
    if(name==="id"&&state.page==="addressbooks")return "device";
    if(name==="to_id")return ({1:"user",2:"user_group",3:"all"})[String(document.querySelector('#edit-form [name="type"]')?.value||row.type||1)]||"all";
    if(name==="source_id")return ({all:"all",user:"user",group:"user_group"})[document.querySelector('#edit-form [name="source_type"]')?.value||row.source_type||"all"]||"all";
    if(name==="target_id"){
      const kind=document.querySelector('#edit-form [name="target_type"]')?.value||row.target_type||(state.page==="controlAssignments"?"device":"all");
      return ({all:"all",device:"device",user:"user",device_group:"device_group"})[kind]||"all";
    }
    if(name==="scope_id")return ({global:"all",group:"user_group",individual:"user"})[document.querySelector('#edit-form [name="scope_type"]')?.value||row.scope_type||"global"]||"all";
    if(["user_id","owner_user_id","from_user_id","to_user_id","requested_by"].includes(name))return "user";
    if(["device_id","peer_id","from_peer"].includes(name))return "device";
    if(name==="group_id"||name==="auto_group_ids")return ["devices","groupPolicyAssignments"].includes(state.page)?"device_group":"user_group";
    if(name==="collection_id")return "collection";
    if(name==="policy_id")return "policy";
    if(name==="role_id")return state.page==="adminRoleAssignments"?"admin_role":"control_role";
    return "";
  }
  const lookupLabels={user:"用户",device:"设备",user_group:"用户分组",device_group:"设备组",collection:"地址簿",policy:"安全策略",control_role:"控制角色",admin_role:"管理角色",deployment_record:"设备部署记录",trash_record:"回收站记录"};
  function pickerField(name,value,required,row,inputID=""){
    const kind=lookupKind(name,row),selected=String(value??"");
    const all=kind==="all",display=selected&&selected!=="0"?referenceText(kind,selected):"";
    const dep={to_id:"type",source_id:"source_type",target_id:"target_type",scope_id:"scope_type"}[name]||"";
    const empty=all?name==="target_id"?"":"0":selected;
    return '<div class="entity-picker" data-picker="'+esc(kind)+'" data-picker-dep="'+esc(dep)+'" data-picker-field="'+esc(name)+'">'+
      '<div class="picker-control"><button type="button" class="picker-trigger" data-action="picker-open" '+
      (all?"disabled":"")+' aria-label="选择'+esc(lookupLabels[kind]||"对象")+'">'+
      '<span class="picker-trigger-label">'+(kind==="user"&&display?userAvatar(selected,display):"")+esc(all?"适用于全部对象":display||"点击选择"+(lookupLabels[kind]||"对象"))+'</span>'+icon("search",17)+'</button>'+
      '<input type="hidden" class="picker-id" name="'+esc(name)+'" id="'+esc(inputID)+'" value="'+esc(empty)+'">'+
      '<button type="button" class="btn btn-sm" data-action="picker-clear" '+(all?"disabled":"")+'>清除</button></div>'+
      '<div class="picker-results" hidden></div>'+
      (kind==="device"?'<div class="picker-manual"><input type="text" class="picker-manual-value" maxlength="253" aria-label="手动填写设备 ID" placeholder="外部设备 ID">'+
      '<button class="btn btn-sm" type="button" data-action="picker-manual-single">使用此设备 ID</button></div>':"")+
      '<small class="picker-selection">'+esc(all?"适用于全部对象":display?"当前选择："+display:"请选择需要关联的对象")+'</small></div>';
  }
  function multiPicker(id,kind="user",initial=""){
    const ids=[...new Set(String(initial||"").split(/[,;，\s]+/).map(x=>x.trim()).filter(Boolean))];
    const object=lookupLabels[kind]||"用户";
    return '<div class="entity-picker entity-picker-multi" data-picker="'+esc(kind)+'" data-target="'+esc(id)+'">'+
      '<div class="picker-control"><button type="button" class="picker-trigger" data-action="picker-open" aria-label="选择'+object+'">'+
      '<span class="picker-trigger-label">点击搜索并选择'+object+'</span>'+icon("search",17)+'</button>'+
      '<button type="button" class="btn btn-sm" data-action="picker-clear">全部清除</button></div>'+
      '<input type="hidden" id="'+esc(id)+'" name="'+esc(id)+'" value="'+esc(ids.join(","))+'">'+
      '<div class="picker-results" hidden></div>'+
      (kind==="device"?'<div class="picker-manual"><input type="text" class="picker-manual-value" aria-label="填写外部设备 ID 或匹配规则" placeholder="外部设备 ID 或 desk-* 等匹配规则" maxlength="253">'+
      '<button type="button" class="btn btn-sm" data-action="picker-manual-add">添加设备 ID</button></div>':"")+
      '<div class="picker-selected" aria-live="polite">'+
      ids.map(value=>'<button type="button" class="picker-chip" data-action="picker-remove" data-id="'+esc(value)+'" aria-label="移除'+object+' '+esc(value)+'">'+
        (kind==="device"&&Object.prototype.hasOwnProperty.call(state.deviceNames,value)?deviceStatusDot(value):kind==="user"?userAvatar(value,referenceText("user",value)):"")+esc(["user","user_group","deployment_record","trash_record"].includes(kind)?referenceText(kind,value):object+" "+value)+' ×</button>').join("")+'</div>'+
      '<small class="picker-selection">'+(ids.length?"已选择 "+ids.length+" 个"+object:
        kind==="device"?"选择设备或填写外部设备 ID，留空表示适用于所有设备":"请选择"+object)+'</small></div>';
  }
  function closePickerDialog(){
    clearTimeout(state.pickerDialog?.dialog?.searchTimer);
    const opener=state.pickerDialog?.picker;
    root.querySelector(".picker-overlay")?.remove();
    state.pickerDialog=null;syncDialogFocus();opener?.querySelector(".picker-trigger")?.focus();
  }
  async function openPickerDialog(picker){
    if(!picker||picker.dataset.picker==="all")return;
    closePickerDialog();
    const kind=picker.dataset.picker,object=lookupLabels[kind]||"对象";
    const overlay='<div class="picker-overlay" role="presentation">'+
      '<section class="picker-dialog" data-picker="'+esc(kind)+'" role="dialog" aria-modal="true" aria-label="选择'+esc(object)+'">'+
      '<header class="picker-dialog-head"><div><h2>选择'+esc(object)+'</h2><p>可根据名称、编号或其他信息搜索。选择后自动填写对应编号。</p></div>'+
      '<button type="button" class="icon-btn" data-action="picker-close" aria-label="关闭搜索">'+icon("close")+'</button></header>'+
      '<div class="picker-dialog-body"><div class="picker-dialog-toolbar"><input type="search" class="picker-query" aria-label="搜索'+esc(object)+'" placeholder="输入名称、编号或关键词" autocomplete="off">'+
      '<button type="button" class="btn btn-primary" data-action="picker-search">搜索</button></div>'+
      '<div class="picker-results" role="listbox"><div class="loading-table">正在读取可选择的'+esc(object)+'…</div></div></div>'+
      '<footer class="picker-dialog-footer"><span>选择结果后将显示名称和编号</span>'+
      '<button type="button" class="btn" data-action="picker-close">完成</button></footer></section></div>';
    root.insertAdjacentHTML("beforeend",overlay);
    const dialog=root.querySelector(".picker-dialog");
    state.pickerDialog={picker,dialog};syncDialogFocus();
    dialog.querySelector(".picker-query")?.focus();
    await lookupPicker(dialog);
  }
  function schedulePickerSearch(input,composing=false){
    const dialog=input.closest(".picker-dialog");
    if(!dialog)return false;
    clearTimeout(dialog.searchTimer);
    dialog.dataset.sequence=String((Number(dialog.dataset.sequence)||0)+1);
    const results=dialog.querySelector(".picker-results");
    if(results){results.hidden=false;results.textContent="正在搜索…";}
    if(!composing)dialog.searchTimer=setTimeout(()=>{if(dialog.isConnected)lookupPicker(dialog);},250);
    return true;
  }
  async function lookupPicker(picker,startPage=1,direction=1){
    if(!picker||!picker.isConnected||picker.dataset.picker==="all")return;
    clearTimeout(picker.searchTimer);
    const epoch=accountEpoch,kind=picker.dataset.picker,q=picker.querySelector(".picker-query")?.value.trim()||"";
    const results=picker.querySelector(".picker-results");
    if(!results)return;
    const sequence=(Number(picker.dataset.sequence)||0)+1;
    picker.dataset.sequence=String(sequence);
    results.hidden=false;
    const directoryUser=kind==="user"&&!hasPrivilege("users.view"),directoryDevice=kind==="device"&&!hasPrivilege("devices.view");
    const singleUserID=directoryUser&&/^[1-9]$/.test(q);
    if((directoryUser||directoryDevice)&&q.length<2&&!singleUserID){results.textContent=directoryUser?"请输入至少两个字符或用户编号搜索用户":"请输入至少两个字符搜索设备";return;}
    let page=startPage,hasNext=false,hasPrevious=false;
    const transferOwner=kind==="user"&&state.modal?.kind==="transfer-device"?String(state.modal.device.user_id):null;
    const eligibleRows=rows=>transferOwner===null?rows:rows.filter(item=>String(item.id)!==transferOwner&&
      (item.status===undefined||Number(item.status)===1));
    const current=()=>epoch===accountEpoch&&picker.isConnected&&Number(picker.dataset.sequence)===sequence;
    results.textContent="正在搜索…";
    try{
      let rows=[];
      if(kind==="user"&&!state.isAdmin&&!hasPrivilege("users.view")){
        if(singleUserID){const user=await request("/my/directory/user?id="+encodeURIComponent(q));rows=user?.id?[user]:[];}
        else{const data=await request("/my/directory/users?keyword="+encodeURIComponent(q));rows=data.list||[];}
      }else{
        const paths={
          user:"/user/list",device:state.isAdmin||hasPrivilege("devices.view")?"/peer/list":"/my/directory/devices",
          user_group:canPageAction("groups","view")?"/group/list":"/my/group/list",
          device_group:"/device_group/list",collection:state.modal?.kind==="rules-batch"||!state.isAdmin?"/my/address_book_collection/list":"/address_book_collection/list",
          policy:"/device_policy/list",control_role:"/control_role/list",admin_role:"/admin_role/list",deployment_record:"/device_deployment/list",trash_record:"/my/address_book/trash/list"
        };
        const path=paths[kind];
        if(!path){results.textContent="无法查询此类对象";return;}
        const groupPicker=kind==="user_group"||kind==="device_group";
        const filter=["user","device","collection","user_group","device_group"].includes(kind)?"&keyword="+encodeURIComponent(q):"";
        const summary=groupPicker?"&summary=0":"";
        const pageSize=100,normalized=q.toLowerCase();
        while(true){
          const data=await request(path+"?page="+page+"&page_size="+pageSize+filter+summary);
          if(epoch!==accountEpoch||!picker.isConnected||Number(picker.dataset.sequence)!==sequence)return;
          const batch=Array.isArray(data)?data:data?.list||[];
          hasNext=!directoryDevice&&!Array.isArray(data)&&batch.length>0&&page*pageSize<Number(data?.total||0);
          rows=eligibleRows(filter?batch:batch.filter(item=>[item.id,item.row_id,item.device_id,item.hostname,item.name,item.alias,item.username,item.nickname,item.email,item.status].some(value=>String(value??"").toLowerCase().includes(normalized))));
          if(groupPicker||rows.length||(direction>0?!hasNext:page<=1))break;
          page+=direction;
        }
        hasPrevious=page>1;
        if(kind==="device"&&rows.length){
          for(const row of rows){
            const id=String(row.id||"").trim();
            if(!id)continue;
            const name=[row.alias,row.hostname].map(v=>String(v||"").trim()).find(v=>v&&v!==id);
            state.deviceNames[id]=name||id;
          }
        }
      }
      if(!current())return;
      rows=eligibleRows(rows);
      results.innerHTML=rows.length?rows.map(item=>{
        const id=kind==="trash_record"?item.row_id:item.id;
        const name=kind==="device"?[item.alias,item.hostname,item.username,item.os].filter(Boolean).join(" · "):
          kind==="deployment_record"?[item.device_id,item.status==="approved"?"已批准":item.status==="revoked"?"已撤销":item.status].filter(Boolean).join(" · "):
          kind==="trash_record"?[item.alias||item.id,item.hostname||item.id].filter(Boolean).join(" · "):
          [item.name,item.nickname||item.username,item.email].filter(Boolean).join(" · ");
        if(!state.referenceNames[kind])state.referenceNames[kind]={};
        state.referenceNames[kind][String(id)]=name||String(id);
        const secondary="编号："+id+(name?" · "+(item.email||item.hostname||item.os||""):"");
        return '<div role="option" class="picker-result-row"><button type="button" class="picker-result'+(kind==="user"?' user-identity':'')+'" data-action="picker-select" data-id="'+esc(id)+'" data-username="'+esc(item.username||"")+'" data-title="'+esc(name)+'">'+
          (kind==="user"?userIdentityContent(id,name||id,secondary,{url:item.avatar,avatarLabel:item.nickname||item.username||name}):
            '<strong>'+(kind==="device"?deviceStatusDot(id):"")+esc(name||id)+'</strong><span>'+esc(secondary)+'</span>')+'</button>'+
          (["user","device"].includes(kind)?'<button type="button" class="picker-result-detail" data-action="entity-detail" data-entity-type="'+kind+'" data-entity-id="'+esc(id)+'" data-entity-label="'+esc(name||id)+'">查看信息</button>':"")+'</div>';
      }).join(""):'<p class="picker-empty">没有找到匹配项，请尝试其他关键词。</p>';
      if(hasNext||hasPrevious)results.innerHTML+='<div class="picker-page-actions">'+(hasPrevious?'<button type="button" class="btn btn-sm" data-action="picker-page" data-direction="-1" data-page="'+(page-1)+'">上一页</button>':"")+'<span>第 '+page+' 页</span>'+(hasNext?'<button type="button" class="btn btn-sm" data-action="picker-page" data-page="'+(page+1)+'">继续搜索</button>':"")+'</div>';
      hydrateAvatars(results);
      if(kind==="device"&&rows.length){
        const ids=[...new Set(rows.map(row=>String(row.id||"").trim()).filter(Boolean))].slice(0,100);
        if(ids.length){
          try{
            const reply=await request("/geoip/lookup","POST",{device_ids:ids});
            if(!current())return;
            const statuses=reply.device_status||{};
            for(const id of ids)state.devicePresence[id]=Object.prototype.hasOwnProperty.call(statuses,id)?statuses[id]===true:null;
            Object.assign(state.deviceNames,reply.device_names||{});
            for(const button of results.querySelectorAll?.(".picker-result")||[]){
              const dot=button.querySelector(".device-status-dot");
              if(!dot)continue;
              const active=state.devicePresence[String(button.dataset.id||"").trim()];
              const label=active===true?"在线":active===false?"离线":"状态暂不可用";
              dot.className="device-status-dot "+(active===true?"online":active===false?"offline":"unknown");
              dot.setAttribute("aria-label",label);dot.title=label;
            }
          }catch{/* Device selection remains available without presence data. */}
        }
      }
    }catch(err){
      if(!current())return;
      results.textContent=err.message;
    }
  }
  function fieldInput(field,row){
    const [name,label,type="text",required=false]=field;
    const value=row&&row[name]!==undefined?row[name]:type==="status"?1:type==="group_type"?1:type==="rule_type"?1:type==="rule"?1:
      type==="checkbox"?(name==="enabled"&&["adminRoles","accessRules"].includes(state.page)):type==="permission_state"?0:type==="control_target"?"device":type==="admin_scope"?"global":type==="access_source"?"all":type==="access_target"?"all":type==="access_effect"?"allow":"";
    let input;
    if(type==="checkbox")input='<label class="check"><input type="checkbox" name="'+esc(name)+'" '+(value?"checked":"")+'>启用</label>';
    else if(type==="admin_permissions"){
      const enabled=new Set(String(value||"").split(",").map(x=>x.trim()));
      input='<div class="option-grid" style="display:grid;grid-template-columns:repeat(auto-fill,minmax(185px,1fr));gap:8px">'+
        administratorPermissions.map(([permission,title])=>
          '<label class="check"><input type="checkbox" name="permissions" value="'+esc(permission)+'" '+
          (enabled.has(permission)?"checked":"")+'>'+esc(title)+'</label>').join("")+'</div>';
    }
    else if(["policy_access","policy_bool","policy_approve"].includes(type)){
      const opts={
        policy_access:[["","沿用设备设置"],["custom","自定义权限"],["full","允许完整控制"],["view","仅查看"]],
        policy_bool:[["","沿用设备设置"],["Y","允许"],["N","禁止"]],
        policy_approve:[["","沿用设备设置"],["password-click","密码或手动确认"],["password","仅密码"],["click","仅手动确认"]]
      }[type];
      input='<select name="'+esc(name)+'">'+opts.map(([key,label])=>
        '<option value="'+esc(key)+'" '+(String(value)===String(key)?"selected":"")+'>'+
        esc(label)+'</option>').join("")+'</select>';
    }
    else if(name==="id_whitelist")input=multiPicker(name,"device",value);
    else if(name==="auto_group_ids")input=multiPicker(name,"user_group",value);
    else if(type==="textarea")input='<textarea name="'+esc(name)+'" rows="3">'+esc(value)+'</textarea>';
    else if(type==="color"){
      const color=Number(value===0||value==="0"?0:value||0xff5b9bd5)>>>0;
      const rgb="#"+(color&0xffffff).toString(16).padStart(6,"0");
      const alpha=color>>>24;
      input='<div class="color-picker"><input name="'+esc(name)+'" type="color" value="'+rgb+'" required aria-label="选择颜色">'+
        '<label>透明度（0 表示完全透明，255 表示完全不透明）<input type="range" name="'+esc(name)+'_alpha" min="0" max="255" step="1" value="'+alpha+'"></label></div>';
    }
    else if(lookupKind(name,row))input=pickerField(name,value,required,row);
    else if(type==="trusted_days"){
      const choices=[[0,"不限期限"],[1,"1 天"],[7,"7 天"],[30,"30 天"],[90,"90 天"]];
      input='<select name="'+esc(name)+'">'+choices.map(([days,text])=>'<option value="'+days+'" '+(Number(value)===days?"selected":"")+'>'+text+'</option>').join("")+'</select>';
    }
    else if(["group_type","status","oauth_type","rule_type","rule","permission_state","control_target","admin_scope","access_source","access_target","access_effect"].includes(type)){
      const opts={group_type:[[1,"普通组"],[2,"共享组"],[3,"公共锚点组"]],status:[[1,"已启用"],[2,"已停用"]],oauth_type:[["oidc","OIDC"],["github","GitHub"],["google","Google"],["linuxdo","Linux.do"]],rule_type:[[1,"用户"],[2,"群组"],[3,"所有用户"]],rule:[[1,"只读"],[2,"读写"],[3,"完全控制"]],permission_state:[[0,"沿用设备设置"],[1,"禁止"],[2,"允许"]],control_target:[["device","单台设备"],["user","设备所有者"],["device_group","设备组"]],admin_scope:[["global","全部账户"],["group","指定用户组"],["individual","指定用户"]],access_source:[["all","所有已登录用户"],["user","指定用户"],["group","指定用户组"]],access_target:[["all","所有设备"],["device","指定设备"],["user","指定所有者的设备"],["device_group","指定设备组"]],access_effect:[["allow","允许访问"],["deny","禁止访问"]]}[type];
      input='<select name="'+esc(name)+'">'+opts.map(o=>'<option value="'+esc(o[0])+'" '+(String(o[0])===String(value)?"selected":"")+'>'+esc(o[1])+'</option>').join("")+'</select>';
    }else input='<input name="'+esc(name)+'" type="'+esc(type)+'" value="'+esc(value)+'" '+(required?'required':"")+' autocomplete="off">';
    return '<div class="field '+(type==="textarea"?"full":"")+'"><label>'+esc(label)+(required?' <span class="required">*</span>':"")+'</label>'+input+(name==="auto_group_ids"?'<small>例如：2,3。登录后将自动加入这些组，并保留原有主要分组。</small>':"")+'</div>';
  }
  function entityDataRow(label,value,html=false){
    if(value===undefined||value===null||String(value)==="")return "";
    return '<div class="entity-data-row"><dt>'+esc(label)+'</dt><dd>'+(html?value:esc(value))+'</dd></div>';
  }
  function entityPanel(m){
    const info=m.info||{},id=String(m.entityId),device=m.entityType==="device",group=["group","device_group"].includes(m.entityType);
    const status=state.devicePresence[id],relations=m.relations||{};
    const groupName=group?String(info.name||m.label||id):"";
    const groupType={1:"普通组",2:"共享组",3:"公共锚点组"};
    const sections=group?[
      ["分组编号",info.id||id],["分组名称",groupName],["分组类型",m.entityType==="device_group"?"设备分组":groupType[Number(info.type)]||"—"],
      ["创建者",info.owner_user_id?entityLink("user",info.owner_user_id,referenceText("user",info.owner_user_id)): "",true],
      ["创建时间",info.created_at?date(info.created_at):""],["修改时间",info.updated_at?date(info.updated_at):""]
    ]:device?[
      ["设备 ID",id],["在线状态",status===true?"在线":status===false?"离线":"状态暂不可用"],
      ["备注",info.alias],["主机名",info.hostname],["操作系统",info.os],
      ["操作系统用户",info.username],["设备版本",info.version],["处理器",info.cpu],
      ["内存",info.memory],
      ["最后在线时间",info.last_online_time?date(info.last_online_time):""],
      ["最近上线 IP",info.last_online_ip?showIP(info.last_online_ip):"",true],
      ["设备分组",info.group_id?entityLink("device_group",info.group_id,referenceText("device_group",info.group_id)):"",true],
      ["设备备注",info.note],
      ["所有者",info.owner_username?entityLink("user",info.user_id||info.owner_username,info.owner_username):info.user_id?entityLink("user",info.user_id,referenceText("user",info.user_id)):"",true],
      ["创建时间",info.created_at?date(info.created_at):""],
      ["修改时间",info.updated_at?date(info.updated_at):""]
    ]:[
      ["用户编号",info.id||(/^[0-9]+$/.test(id)?id:"")],
      ["用户名",info.username||(/^[0-9]+$/.test(id)?"":id)],
      ["真实姓名",info.nickname],["邮箱",info.email],
      ["账户类型",info.is_admin===undefined?"":info.is_admin?"管理员":"普通用户"],
      ["账户状态",info.status===undefined?"":Number(info.status)===1?"已启用":"已停用"],
      ["主要分组",info.group_id?entityLink("group",info.group_id,relations.groups?.find(item=>Number(item.id)===Number(info.group_id))?.name||referenceText("user_group",info.group_id)):"",true],
      ["备注",info.remark],["创建时间",info.created_at?date(info.created_at):""],
      ["修改时间",info.updated_at?date(info.updated_at):""]
    ];
    const rows=sections.map(([label,value,html])=>entityDataRow(label,value,html)).join("");
    const groupCards=!device&&!group&&Array.isArray(relations.groups)?
      '<section class="entity-related-section"><h3>所属用户组 <span>'+relations.groups.length+' 个</span></h3>'+
      (relations.groups.length?'<div class="entity-related-list">'+relations.groups.map(item=>
        '<div class="entity-related-item">'+entityLink("group",item.id,item.name||"用户组 "+item.id)+
        (Number(item.id)===Number(info.group_id)?'<span class="pill">主要分组</span>':"")+
        '<small>'+esc(groupType[Number(item.type)]||"用户组")+'</small></div>').join("")+'</div>':
        '<p class="entity-related-empty">没有关联用户组。</p>')+'</section>':"";
    const devices=Array.isArray(relations.devices)?relations.devices:[];
    const deviceCards=!device&&!group&&Array.isArray(relations.devices)?
      '<section class="entity-related-section"><h3>名下设备 <span>'+esc(relations.device_total??devices.length)+' 台</span></h3>'+
      (devices.length?'<div class="entity-related-list">'+devices.map(item=>
        '<div class="entity-related-item">'+entityLink("device",item.id,
        [item.alias,item.hostname].map(v=>String(v||"").trim()).find(v=>v&&v!==String(item.id))||"未设置设备名称",
        true,item.id)+
        '<small>'+esc(item.os||"")+'</small></div>').join("")+'</div>':
        '<p class="entity-related-empty">当前没有设备。</p>')+
      (Number(relations.device_total)>devices.length?'<p class="entity-related-empty">此处展示最近 '+devices.length+' 台设备，其余设备可在设备管理页面查看。</p>':"")+
      '</section>':"";
    const memberCards=m.entityType==="group"&&m.membersFailed?
      '<section class="entity-related-section"><h3>分组成员</h3><p class="entity-related-empty" role="status">成员详情暂不可用。可关闭后重新打开查看。</p></section>':
      m.entityType==="group"&&Array.isArray(m.members)?
      '<section class="entity-related-section"><h3>分组成员 <span>'+m.members.length+' 人</span></h3>'+
      (m.members.length?'<div class="entity-related-list">'+m.members.map(item=>
        '<div class="entity-related-item">'+entityLink("user",item.id,item.nickname||item.username||item.id,false,"@"+(item.username||item.id),{url:item.avatar})+
        '</div>').join("")+'</div>':
        '<p class="entity-related-empty">没有关联成员。</p>')+'</section>':"";
    const owned=Boolean(info.owned||state.page==="mydevices"&&state.rows.some(row=>String(row.id)===id)||info.user_id&&Number(info.user_id)===Number(state.user?.id));
    const editable=device?
      !m.found?"":owned?"mydevices":available("devices")?"devices":available("shared")?"shared":"":
      group?m.entityType==="device_group"&&available("devicegroups")?"devicegroups":available("groups")?"groups":"":
      available("users")?"users":(String(state.user?.id)===id||String(state.user?.username)===id)?"profile":"";
    m.destination=editable;
    const summary='<div class="entity-summary">'+(device?'<div class="entity-presence">'+deviceStatusDot(id)+'<strong>'+esc(m.label||id)+'</strong></div>':
      '<strong>'+(!group?userAvatar(info.id||id,info.nickname||info.username||m.label||id,"entity-avatar",{url:info.avatar,byName:!info.id&&!/^[1-9][0-9]*$/.test(id)}):"")+esc(group?groupName:m.label||id)+'</strong>')+
      (m.loading?'<p class="subtitle">正在读取可查看的详情…</p>':"")+
      '<dl class="entity-data">'+rows+'</dl>'+groupCards+deviceCards+memberCards+
      (m.loading?"":!m.found?'<p class="subtitle">当前账户可查看的信息已显示。其他详情需要相应管理权限。</p>':"")+'</div>';
    const connectButton=device?'<button type="button" class="btn btn-primary" data-action="device-connect" data-device-id="'+esc(id)+'" data-device-name="'+esc(info.alias||info.hostname||(m.label!==id?m.label:""))+'">连接设备</button>':"";
    const buttons=editable&&editable!=="users"?'<button type="button" class="btn" data-action="entity-open-list">'+
      esc(editable==="devices"?"在设备管理中查看":editable==="mydevices"?"查看设备":editable==="shared"?"在共享设备中查看":
      editable==="groups"?"在用户分组中查看":editable==="devicegroups"?"在设备分组中查看":"打开个人设置")+'</button>':"";
    const adminUser=!device&&!group&&Number(info.id)>0&&available("users");
    const userActions=adminUser&&canPageAction("users","edit")&&(state.isAdmin||!info.is_admin)?
      '<button type="button" class="btn btn-primary" data-action="entity-admin-edit" data-id="'+esc(info.id)+'">编辑用户信息</button>':"";
    return modal(device?"设备信息":group?m.entityType==="device_group"?"设备组信息":"用户组信息":"用户信息",
      device?"设备 ID："+id:group?(m.entityType==="device_group"?"设备组：":"用户组：")+groupName:"用户："+(m.label||id),summary,
      '<button type="button" class="btn" data-action="entity-back">'+(m.previous?"返回":"关闭")+'</button>'+connectButton+userActions+buttons);
  }
  async function openEntityDetail(type,id,label){
    if(!["device","user","group","device_group"].includes(type)||!String(id||"").trim())return;
    const epoch=accountEpoch,overlay=root.querySelector("#modal-overlay"),pickerOverlay=root.querySelector(".picker-overlay");
    const savedView=overlay||pickerOverlay?saveCurrentView():null;
    const m={kind:"entity",savedView,entityType:type,entityId:String(id),label:label||String(id),
      previous:state.modal,loading:true,found:false,info:{},relations:{}};
    state.modal=m;state.pickerDialog=null;render();
    try{
      let data=null;
      if(type==="device"){
        data=state.rows.find(row=>deviceRowPages.has(state.page)&&String(row.id)===String(id))||
          state.metrics?.recent?.find(row=>String(row.id)===String(id))||null;
        try{
          const detail=await request("/my/directory/device?id="+encodeURIComponent(id));
          if(detail?.id)data=detail;
        }catch{
          if(epoch!==accountEpoch||state.modal!==m)return;
          if(!data&&available("devices")){
            const list=await request("/peer/list?page=1&page_size=80&keyword="+encodeURIComponent(id));
            data=(list.list||[]).find(row=>String(row.id)===String(id))||null;
          }
        }
        if(epoch!==accountEpoch||state.modal!==m)return;
        if(state.devicePresence[id]===undefined){
          try{
            const presence=await request("/geoip/lookup","POST",{device_ids:[String(id)]});
            if(epoch!==accountEpoch||state.modal!==m)return;
            state.devicePresence[id]=Object.prototype.hasOwnProperty.call(presence.device_status||{},id)?presence.device_status[id]===true:null;
          }catch{if(epoch===accountEpoch&&state.modal===m)state.devicePresence[id]=null;}
        }
      }else if(type==="group"||type==="device_group"){
        const canView=type==="group"?available("groups"):available("devicegroups");
        if(canView){
          data=await request((type==="group"?"/group/detail/":"/device_group/detail/")+encodeURIComponent(id));
          if(type==="group"){
            try{
              const members=await request("/group/members?group_id="+encodeURIComponent(id));
              if(Array.isArray(members?.users))m.members=members.users;
              else m.membersFailed=true;
            }catch{m.membersFailed=true;}
          }
        }else{
          data={id,name:m.label};
        }
      }else{
        data=state.page==="users"?state.rows.find(row=>String(row.id)===String(id)||row.username===String(id)):null;
        if(!data&&(state.isAdmin||hasPrivilege("users.view"))){
          const list=await request("/user/list?page=1&page_size=80&keyword="+encodeURIComponent(id));
          data=(list.list||[]).find(row=>String(row.id)===String(id)||row.username===String(id))||null;
        }
        if(!data){
          try{data=await request("/my/directory/user?id="+encodeURIComponent(id));}catch{}
        }
        if(!data&&(String(state.user?.id)===String(id)||String(state.user?.username)===String(id)))data=state.user;
        if(epoch!==accountEpoch||state.modal!==m)return;
        if(data?.id&&(state.isAdmin||hasPrivilege("users.view"))){
          try{
            const detail=await request("/user/detail/"+encodeURIComponent(data.id));
            if(detail?.id)data=detail;
          }catch{}
          if(epoch!==accountEpoch||state.modal!==m)return;
          try{
            m.relations=await request("/user/relations/"+encodeURIComponent(data.id));
          }catch{}
        }
        if(epoch!==accountEpoch||state.modal!==m)return;
        if(data?.id&&!Array.isArray(m.relations.groups)){
          try{
            m.relations=await request("/my/directory/user/relations?id="+encodeURIComponent(data.id));
          }catch{}
        }
      }
      if(state.modal!==m)return;
      m.info=data||{};m.found=!!data;
    }catch{
      if(state.modal!==m)return;
    }
    m.loading=false;render();
  }
  function modal(title,desc,body,footer,actor=null,closable=true){
    return '<div class="overlay" id="modal-overlay"><section class="drawer" role="dialog" aria-modal="true" aria-label="'+esc(title)+'"><div class="drawer-head"><div><h2>'+esc(title)+'</h2><p>'+(actor?userAvatar(actor.id||actor.username,actor.username,"",{url:actor.avatar,byName:!actor.id})+" ":"")+esc(desc||"")+'</p></div>'+(closable?'<button type="button" class="icon-btn" aria-label="关闭" data-action="close-modal">'+icon("close")+'</button>':"")+'</div><div class="drawer-body">'+body+'</div><div class="drawer-footer">'+footer+'</div></section></div>';
  }
  function editorFields(p,m){
    return (p.fields||[]).filter(f=>{
      if(state.page==="users"&&((m.action==="edit"&&f[0]==="password")||(!state.isAdmin&&f[0]==="is_admin")))return false;
      if(state.page==="addressbooks"&&f[0]==="user_id"&&(!state.isAdmin||activeKey()==="collections"&&m.action==="edit"))return false;
      return true;
    });
  }
  function renderModal(){
    const m=state.modal;if(!m)return "";
    if(m.kind==="avatar-policy"){
      const required=m.required===true,account=state.user||{};
      const body='<section class="avatar-policy-prompt"><div class="avatar-policy-identity">'+userAvatar(account.id||account.username,account.nickname||account.username,"profile-avatar",{url:account.avatar,byName:!account.id})+'<div><strong>'+esc(account.nickname||account.username||"当前账户")+'</strong><p>当前尚未设置个人头像。</p></div></div><p>请选择一张图片，裁剪后保存。原始图片只在本机处理，您也可以在个人设置中更换头像。</p></section>';
      return modal("设置个人头像",required?"管理员要求设置头像后开始使用管理网页。":"管理员建议设置头像，便于识别账户。",body,
        '<button type="button" class="btn btn-primary avatar-policy-action" data-action="avatar-edit">设置头像</button>'+
        (required?'<button type="button" class="btn avatar-policy-action" data-action="logout">退出登录</button>':'<button type="button" class="btn avatar-policy-action" data-action="close-modal">暂不设置</button>'),null,!required);
    }
    if(m.kind==="account-profile"){
      const required=needsProfileCompletion(),account=state.user||{};
      const body='<form id="account-profile-form"><div class="form-grid">'+
        '<div class="field"><label for="profile-username">用户名</label><input id="profile-username" name="username" autocomplete="username" value="'+esc(required?"":account.username||"")+'" '+(required?'minlength="2" maxlength="64" required':'readonly')+'></div>'+
        '<div class="field"><label for="profile-nickname">真实姓名（选填）</label><input id="profile-nickname" name="nickname" autocomplete="name" maxlength="100" value="'+esc(account.nickname||"")+'"></div></div></form>';
      return modal(required?"完善个人资料":"编辑个人资料",required?"请设置正式用户名。真实姓名可留空。":"真实姓名用于在 RustDesk 中显示。",body,
        (required?'<button type="button" class="btn" data-action="logout">退出登录</button>':'<button type="button" class="btn" data-action="close-modal">取消</button>')+
        '<button type="submit" class="btn btn-primary" form="account-profile-form">保存资料</button>',null,!required);
    }
    if(m.kind==="device-group-devices"&&deviceGroupManager)return deviceGroupManager.renderModal(m);
    if(m.kind==="entity")return entityPanel(m);
    if(m.kind==="edit"){
      const p=pages[activeKey()],fields=editorFields(p,m).map(f=>{
        if(state.page==="oauth"&&m.action==="edit"&&f[0]==="client_secret")return [f[0],"Client Secret（留空表示保持当前密钥）",f[2],false];
        if(state.page==="apiTokens"&&!state.isAdmin&&f[0]==="user_id")return [f[0],"所属普通账户 ID（留空为自己）",f[2],f[3]];
        if(state.page==="apiTokens"&&!state.isAdmin&&f[0]==="permissions")return [f[0],"允许的操作（devices.assign、devices.deploy、events.read，以逗号分隔）",f[2],f[3]];
        return f;
      });
      const providerHint=state.page==="oauth"?'<p class="subtitle">登录按钮名称可以修改。认证标识用于现有登录地址及账户绑定，GitHub 等预设类型保持固定。</p>':"";
      const identity=fields.some(f=>f[0]==="id")?"":'<input type="hidden" name="id" value="'+esc(m.data.id??"")+'">';
      const body='<form id="edit-form">'+identity+'<input type="hidden" name="row_id" value="'+esc(m.data.row_id??"")+'">'+providerHint+'<div class="form-grid">'+fields.map(f=>
        state.page==="oauth"&&m.action==="edit"&&f[0]==="op"?
          '<div class="field"><label>认证标识</label><input name="op" type="text" value="'+esc(m.data.op||"")+'" readonly><small>认证标识用于登录及账户绑定，修改上面的登录按钮名称即可。</small></div>':
          state.page==="devices"&&m.action==="edit"&&!state.isAdmin&&f[0]==="id"?
          '<div class="field"><label>设备 ID</label><input name="id" type="text" value="'+esc(m.data.id||"")+'" readonly></div>':
          fieldInput(f,m.data)).join("")+'</div></form>';
      const saveButton=state.page==="apiTokens"?
        '<button class="btn btn-primary" type="button" data-action="submit-api-token">创建令牌</button>':
        state.page==="invitations"?
        '<button class="btn btn-primary" type="button" data-action="submit-invitation">发送邀请</button>':
        state.page==="controlRoles"?
        '<button class="btn btn-primary" type="button" data-action="submit-control-role">保存控制角色</button>':
        state.page==="adminRoles"?
        '<button class="btn btn-primary" type="button" data-action="submit-admin-role">保存管理员角色</button>':
        state.page==="accessRules"?
        '<button class="btn btn-primary" type="button" data-action="submit-access-rule">保存连接规则</button>':
        '<button class="btn btn-primary" type="submit" form="edit-form">保存</button>';
      const userManagement=state.page==="users"&&m.action==="edit"?
        '<div class="user-edit-security"><span>账户安全操作</span>'+
        (hasPrivilege("users.edit_password")?'<button type="button" class="btn" data-action="reset-password" data-id="'+esc(m.data.id)+'">重设密码</button>':"")+
        (hasPrivilege("users.manage_2fa")?'<button type="button" class="btn btn-danger" data-action="reset-user-mfa" data-id="'+esc(m.data.id)+'">清除双重认证</button>':"")+'</div>':"";
      return modal(m.action==="create"?"新建"+p.name:"编辑"+p.name,"修改完成后保存，变更会立即生效。",body+userManagement,
        '<button class="btn" data-action="close-modal">取消</button>'+saveButton);
    }
    if(m.kind==="csv"){
      const importing=m.operation==="import";
      const ownerInput=state.isAdmin?'<div class="field"><label>所属账户</label>'+
        pickerField("user_id",state.user?.id||1,true,{},"csv-owner")+
        '<small>管理员可以指定需要管理的用户账户。</small></div>':"";
      const upload=importing?'<div class="field full"><label for="csv-file">选择 UTF-8 CSV 文件</label>'+
        '<input id="csv-file" type="file" accept=".csv,text/csv" aria-describedby="csv-file-help" required>'+
        '<small id="csv-file-help">最多 4 MB、5000 条设备。根据设备 ID 和地址簿编号更新同一条目，未列出的字段及原有连接密码保持不变。</small></div>':
        '<div class="field full"><p>将导出设备 ID、别名、主机名、系统、标签、备注等字段。连接密码和认证信息不包含在导出文件中。</p></div>';
      const body='<div class="form-grid">'+ownerInput+upload+'</div>'+
        '<p id="csv-transfer-status" role="status" class="subtitle"'+(m.saving?'':' hidden')+'>'+(importing?"正在导入地址簿，请勿关闭此窗口。":"正在生成 CSV 文件，请稍候。")+'</p>';
      return modal(importing?"导入地址簿 CSV":"导出地址簿 CSV","仅处理指定账户的地址簿条目。",body,
        '<button class="btn" data-action="close-modal">取消</button>'+
        '<button type="button" class="btn btn-primary" data-action="csv-submit"'+(m.saving?' disabled':'')+'>'+(m.saving?(importing?"正在导入…":"正在生成…"):(importing?"导入 CSV":"下载 CSV"))+'</button>');
    }
    if(m.kind==="email-change"){
      const password=state.user?.has_local_password!==false?
        '<div class="field"><label for="email-change-password">当前密码</label><input id="email-change-password" name="current_password" type="password" maxlength="72" autocomplete="current-password" required></div>':"";
      const body='<form id="email-change-form"><div class="form-grid">'+
        '<div class="field"><label>当前邮箱</label><input readonly value="'+esc(state.user?.email||"未设置")+'"></div>'+
        '<div class="field"><label for="email-change-address">新邮箱</label><input id="email-change-address" name="email" type="email" autocomplete="email" maxlength="253" value="'+esc(m.email||"")+'" required></div>'+
        password+'</div></form><p class="subtitle">验证成功后才会更新邮箱。通过 LDAP 或 SSO 登录时，身份提供方的有效邮箱会自动同步。</p>';
      return modal(state.user?.email?"修改邮箱":"设置邮箱","请输入需要验证的新邮箱。",body,
        '<button type="button" class="btn" data-action="close-modal">取消</button>'+
        '<button type="submit" class="btn btn-primary" form="email-change-form">发送确认链接</button>');
    }
    if(m.kind==="email-address-link"){
      const preview=addressLinkPreview(m.token);
      const title=preview.purpose==="change-address"?"确认修改邮箱":"确认启用邮箱登录验证";
      const body='<p>仅在你发起过此操作，并确认目标邮箱为 <strong>'+esc(preview.destination||"未知")+'</strong> 时继续。</p>';
      return modal(title,"必须使用发起此操作的账户。",body,
        '<button type="button" class="btn" data-action="close-modal">取消</button>'+
        '<button type="button" class="btn btn-primary" data-action="email-address-confirm">确认邮箱</button>');
    }
    if(m.kind==="mfa-setup"){
      const body='<p>在身份验证器中添加账户，输入下面的密钥或导入配置链接，再填写当前 6 位验证码。</p>'+
        '<div class="field"><label>身份验证器密钥</label><input readonly value="'+esc(m.secret)+'" autocomplete="off"></div>'+
        '<div class="field"><label>身份验证器配置链接</label><textarea readonly rows="3">'+esc(m.uri)+'</textarea></div>'+
        '<form id="mfa-activate-form"><div class="field"><label for="mfa-activate-code">6 位动态验证码</label>'+
        '<input id="mfa-activate-code" name="code" inputmode="numeric" pattern="[0-9]{6}" minlength="6" maxlength="6" autocomplete="one-time-code" required></div></form>';
      return modal("启用双重认证","身份验证器密钥只在绑定时显示，验证成功后生成恢复码。",body,
        '<button type="button" class="btn" data-action="close-modal">取消</button>'+
        '<button type="submit" class="btn btn-primary" form="mfa-activate-form">验证并启用</button>');
    }
    if(m.kind==="mfa-codes"){
      const list=(m.codes||[]).map(code=>'<li><code>'+esc(code)+'</code></li>').join("");
      const body='<p>请保存下面 6 个一次性恢复码。如果身份验证器无法使用，可以在登录时输入其中一个恢复码。</p>'+
        '<ol style="margin-top:12px">'+list+'</ol><p>恢复码关闭后不会再次显示。</p>';
      return modal("保存双重认证恢复码","建议将恢复码保存在安全的位置。",body,
        '<button type="button" class="btn btn-primary" data-action="close-modal">我已保存恢复码</button>');
    }
    if(m.kind==="mfa-action"){
      const actionName=m.action==="disable"?"解除双重认证":"重新生成恢复码";
      const body='<form id="mfa-confirm-form"><div class="field"><label for="mfa-confirm-code">动态验证码或恢复码</label>'+
        '<input id="mfa-confirm-code" name="code" autocomplete="one-time-code" minlength="6" maxlength="20" required></div></form>';
      return modal(actionName,"确认后将应用当前账户的双重认证设置。",body,
        '<button type="button" class="btn" data-action="close-modal">取消</button>'+
        '<button type="submit" class="btn btn-primary" form="mfa-confirm-form">确认</button>');
    }
    if(m.kind==="audit-note"){
      const body='<form id="audit-note-form">'+
        '<div class="field"><label for="audit-note-input">连接备注</label>'+
        '<textarea id="audit-note-input" name="note" rows="7" maxlength="2000" placeholder="填写连接用途、问题描述或处理记录">'+esc(m.data.note||"")+'</textarea>'+
        '<small>最多 2000 字。内容将显示在连接记录中，并可随 CSV 导出。</small></div></form>';
      return modal("编辑连接备注","连接编号："+m.data.id,body,
        '<button type="button" class="btn" data-action="close-modal">取消</button>'+
        '<button type="button" class="btn btn-primary" data-action="audit-note-save"'+(m.saving?' disabled':'')+'>'+(m.saving?"正在保存…":"保存备注")+'</button>');
    }
    if(m.kind==="created-api-token"){
      const body='<div class="field"><label for="api-token-secret">请保存以下令牌</label>'+
        '<input id="api-token-secret" readonly value="'+esc(m.token)+'" autocomplete="off">'+
        '<small>令牌原文仅显示一次，关闭页面后无法再次查看。</small></div>';
      return modal("API 管理令牌已创建","可用于已授权的 RustDesk 客户端命令及自动化管理接口。",body,
        '<button class="btn btn-primary" data-action="copy-api-token">复制令牌</button><button class="btn" data-action="close-modal">关闭</button>');
    }
    if(m.kind==="audit-export"){
      const activeRange=dateBoundsForLog(state.page);
      const field=(id,label,type="text")=>'<div class="field"><label for="audit-filter-'+id+'">'+label+'</label>'+
        (["peer_id","from_peer"].includes(id)?pickerField(id,"",false,{},"audit-filter-"+id):
          '<input id="audit-filter-'+id+'" type="'+type+'" value="'+esc(activeRange[id]||"")+'">')+'</div>';
      const body='<div class="form-grid">'+
        field("from_date","开始日期","date")+field("to_date","结束日期（含当日）","date")+
        (["audit_conn","audit_file","audit_alarm"].includes(m.kindName)?
          field("peer_id","目标设备 ID"):"")+
        (["audit_conn","audit_file"].includes(m.kindName)?
          field("from_peer","来源设备 ID"):"")+
        (m.kindName==="audit_conn"?'<div class="field"><label for="audit-filter-action">连接事件</label>'+
           '<select id="audit-filter-action"><option value="">全部</option><option value="new">连接建立</option>'+
           '<option value="close">连接结束</option></select></div>':"")+
        '<div class="field full"><label for="audit-filter-from_id">续页起始 ID（可选）</label>'+
          '<input id="audit-filter-from_id" type="text" inputmode="numeric" maxlength="19" pattern="[0-9]{1,19}" autocomplete="off" placeholder="上一批 CSV 最后一条记录的 ID">'+
          '<small>仅导出 ID 小于此编号的记录；日期及其他筛选请保持一致。</small></div>'+
        '<p class="full audit-export-error" id="audit-export-error" role="alert" hidden></p></div>';
      return modal("筛选并导出审计记录","每批最多导出 10000 条匹配记录（从新到旧）。",body,
        '<button class="btn" data-action="close-modal">取消</button>'+
        '<button type="button" class="btn btn-primary" data-action="audit-export-submit"'+(m.saving?' disabled':'')+'>'+(m.saving?"正在生成…":"下载 CSV")+'</button>');
    }
    if(m.kind==="rules-batch"){
      const revoke=m.action==="revoke";
      const body='<div class="form-grid">'+
        '<div class="field full"><label>选择需要共享的地址簿</label>'+
        pickerField("collection_id","",true,{},"rules-batch-collection")+'</div>'+
        '<div class="field full"><label>搜索并选择目标用户（最多 100 位）</label>'+
        multiPicker("rules-batch-users")+'</div>'+
        (revoke?"":'<div class="field full"><label for="rules-batch-level">共享权限</label>'+
        '<select id="rules-batch-level"><option value="1">只读</option>'+
        '<option value="2">可读写</option><option value="3">完全控制</option></select></div>')+
        '</div>';
      return modal(revoke?"批量撤销地址簿共享":"批量共享地址簿",
        "只能修改您本人拥有的地址簿，服务器会在保存前检查所有目标用户。",body,
        '<button class="btn" data-action="close-modal">取消</button>'+
        '<button class="btn btn-primary" data-action="rules-batch-submit">确认保存</button>');
    }
    if(m.kind==="deployment-batch"){
      const revoke=m.action==="revoked";
      const body='<div class="field"><label>选择需要修改的设备部署记录（最多 200 条）</label>'+
        multiPicker("deployment-batch-ids","deployment_record")+
        '<small>搜索设备名称或设备 ID，可在弹窗中同时选择多条记录。</small></div>';
      return modal(revoke?"批量撤销设备部署":"批量批准设备部署",
        revoke?"撤销后设备将无法在严格登记模式下重新登记。":"选中设备将被批准登记。",body,
        '<button class="btn" data-action="close-modal">取消</button>'+
        '<button class="btn btn-primary" data-action="deployment-batch-submit">确认修改</button>');
    }
    if(m.kind==="contact-batch"){
      const remove=m.action==="remove";
      const body='<div class="field"><label>搜索并选择联系人</label>'+
        multiPicker("contact-batch-ids")+
        '<small>每次最多处理 100 位用户，编号可通过用户列表或现有联系人查看。所有共享关系均属于当前账户。</small></div>';
      return modal(remove?"批量撤销联系人共享":"批量添加联系人",
        remove?"选中联系人将无法再通过联系人关系查看您的设备。":"添加后对方可查看您公开的设备。",body,
        '<button class="btn" data-action="close-modal">取消</button>'+
        '<button class="btn btn-primary" data-action="contact-batch-submit">'+(remove?"确认撤销":"批量添加")+'</button>');
    }
    if(m.kind==="trash-batch"){
      const body='<div class="field"><label>选择回收站记录（最多 200 条）</label>'+
        multiPicker("trash-batch-ids","trash_record")+
        '<small>按设备 ID、备注或主机名搜索需要恢复或永久删除的记录。</small></div>';
      const purging=m.action==="purge";
      return modal(purging?"批量永久删除地址簿条目":"批量恢复地址簿条目",
        purging?"删除后无法恢复，请确认编号。":"整批检查完成后才会恢复记录。",body,
        '<button class="btn" data-action="close-modal">取消</button>'+
        '<button class="btn btn-primary" data-action="trash-batch-submit">'+(purging?"确认永久删除":"批量恢复")+'</button>');
    }
    if(m.kind==="transfer-device"){
      const body='<form id="device-transfer-form"><div class="form-grid">'+
        '<div class="field full"><label>设备 ID</label><div class="device-status-inline">'+deviceStatusDot(m.device.id)+'<input readonly value="'+esc(m.device.id)+'"></div></div>'+
        '<div class="field full"><label>新所有者的用户编号 <span class="required">*</span></label>'+
        pickerField("user_id","",true,m.device,"transfer-user-id")+
        '<small>当前所有者：'+userAvatar(m.device.user_id||m.device.owner_username,m.device.owner_username||referenceText("user",m.device.user_id),"",{byName:!m.device.user_id})+esc(state.referenceNames.user?.[String(m.device.user_id)]||m.device.owner_username||"用户 "+m.device.user_id)+'。请选择另一位有权管理的用户。</small></div></div></form>';
      return modal("转移设备所有者","设备登记记录将同步更新。",body,
        '<button class="btn" data-action="close-modal">取消</button>'+
        '<button class="btn btn-primary" type="submit" form="device-transfer-form">确认转移</button>');
    }
    if(m.kind==="reset-password"){
      const body='<form id="reset-password-form"><input type="hidden" name="id" value="'+esc(m.user.id)+'"><div class="form-grid"><div class="field full"><label for="new-user-password">新密码 <span class="required">*</span></label><input id="new-user-password" name="password" type="password" required minlength="8" maxlength="72" autocomplete="new-password"></div></div></form>';
      return modal("重设用户密码","账户："+m.user.username,body,'<button class="btn" type="button" data-action="close-modal">取消</button><button class="btn btn-primary" type="submit" form="reset-password-form">保存新密码</button>',m.user);
    }
    if(m.kind==="group-administrators"){
      const footer='<button class="btn" data-action="close-modal">关闭</button>';
      if(m.loading||m.error)return modal("群组管理员",m.group.name,m.loading?'<div class="loading-table"><span class="spinner"></span>正在读取成员…</div>':'<div class="empty"><p>'+esc(m.error)+'</p></div>',footer);
      const rows=m.users.map(user=>{
        const id=Number(user.id),role=rosterRole(m.group,user);
        const locked=role===3||(m.personal&&personalGroupRole(m.group)===2&&id===Number(state.user?.id));
        const control=locked?'<span>'+groupRoleLabel(role)+'</span>':'<select name="group-role" data-user-id="'+esc(id)+'" aria-label="设置 '+esc(user.username)+' 的群组角色">'+[0,1,2].map(value=>'<option value="'+value+'" '+(m.roles.get(id)===value?"selected":"")+'>'+groupRoleLabel(value)+'</option>').join("")+'</select>';
        return '<div class="status-row">'+entityLink("user",user.id,user.nickname||user.username,false,"@"+user.username+" · ID "+user.id,{url:user.avatar})+control+'</div>';
      }).join("");
      return modal("群组管理员",m.group.name,'<p class="subtitle">为本组成员设置管理员身份。高级管理员可以管理其他管理员。</p>'+largeRosterTools(m)+'<div id="member-choices">'+(rows||'<p class="empty">暂无成员</p>')+'</div>',footer+'<button class="btn btn-primary" data-action="group-roles-save">保存管理员设置</button>');
    }
    if(m.kind==="members"||m.kind==="anchors"){
      const anchor=m.kind==="anchors";
      if(m.loading||m.error)return modal(anchor?"公共成员":"群组成员",m.group.name,
        m.loading?'<div class="loading-table"><span class="spinner"></span>正在读取成员…</div>':'<div class="empty"><h3>读取成员失败</h3><p>'+esc(m.error)+'</p></div>',
        '<button type="button" class="btn" data-action="close-modal">关闭</button>');
      const rows=(m.users||[]).map(u=>'<div class="status-row">'+entityLink("user",u.id,u.nickname||u.username,false,"@"+u.username+" · ID "+u.id+(!anchor&&rosterRole(m.group,u)>0?" · "+groupRoleLabel(rosterRole(m.group,u)):""),{url:u.avatar})+'<input style="width:18px;height:18px;accent-color:var(--main)" type="checkbox" name="selected" aria-label="选择用户 '+esc(u.username)+'" value="'+esc(u.id)+'" '+(m.selected.has(Number(u.id))?"checked":"")+(!anchor&&(m.paged||m.selected.has(Number(u.id)))&&protectedGroupMember(m,u)?" disabled":"")+'>'+(m.paged&&anchor?'<span>'+(u.is_anchor?"公共成员":"普通成员")+'</span>':"")+'</div>').join("");
      if(m.readOnly){
        const list=m.users.map(u=>'<div class="status-row">'+entityLink("user",u.id,u.nickname||u.username,false,"@"+u.username+" · ID "+u.id,{url:u.avatar}) +(!anchor&&rosterRole(m.group,u)>0?'<span>'+groupRoleLabel(rosterRole(m.group,u))+'</span>':"")+'</div>').join("");
        return modal(anchor?"公共成员":"群组成员",m.group.name,largeRosterTools(m)+(list||'<p class="empty">暂无成员</p>'),'<button class="btn" data-action="close-modal">关闭</button>');
      }
      if(m.paged){
        const instructions=anchor?"选择成员后，可单独添加或取消公共成员身份。":"选择已有成员可以将其移出群组；通过用户搜索添加新成员。";
        const form='<form id="member-form">'+(anchor?"":'<div class="field"><label>搜索并添加用户</label>'+multiPicker("manual_ids","user",m.manualIDs||"")+'</div>')+'<div id="member-choices" style="margin-top:12px">'+(rows||'<p class="empty">暂无成员</p>')+'</div></form>';
        const actions='<button class="btn" data-action="close-modal">关闭</button><button class="btn" data-action="member-remove">'+(anchor?"取消公共成员":"移除选中成员")+'</button><button class="btn btn-primary" data-action="member-add">'+(anchor?"设为公共成员":"添加用户")+'</button>';
        return modal(anchor?"设置公共成员":"批量管理成员",m.group.name,'<p class="subtitle">'+instructions+'</p>'+largeRosterTools(m)+form,actions);
      }
      const personalHint="";
      const details='<p class="subtitle">'+(anchor?"从本组成员中选择公共成员。组内其他成员可以看到这些账户及其设备。":"当前成员已经勾选。取消勾选可以移除成员，添加新用户后保存即可一次修改多人。")+'</p>'+personalHint+'<div class="field" style="margin-top:20px"><label for="user-filter">筛选已显示的用户</label><input id="user-filter" placeholder="输入用户名或编号"></div><form id="member-form">'+(anchor?"":'<div class="field" style="margin-top:16px"><label>搜索并添加用户</label>'+multiPicker("manual_ids")+'</div>')+'<div id="member-choices" style="margin-top:12px">'+rows+'</div></form>';
      const footer='<button class="btn" data-action="close-modal">取消</button><button class="btn btn-primary" data-action="member-replace">'+(anchor?"保存公共成员":"保存群组成员")+'</button>';
      return modal(anchor?"设置公共成员":"批量管理成员",m.group.name,details,footer);
    }
    return "";
  }
  async function openEditor(rowId,action){
    const p=pages[activeKey()];let row={};
    if(action==="edit"){
      row=state.rows.find(r=>rowIdentifier(r)===rowId)||{};
      if(!Object.keys(row).length){toast("未找到记录",true);return;}
      if(state.page==="users"&&row.is_admin&&!state.isAdmin)return;
      if(state.page==="mygroups"&&!canManagePersonalGroup(row))return;
    }
    state.modal={kind:"edit",action,data:row};render();
  }
  async function saveEditor(form){
    const m=state.modal;if(m?.kind!=="edit"||m.saving)return;
    const p=pages[activeKey()],data={};
    const oldData=m.data;
    for(const f of editorFields(p,m)){
      const [name,,type="text",required=false]=f;
      const el=form.elements.namedItem(name);
      if(!el)continue;
      if(type==="admin_permissions"){
        const checked=[...form.querySelectorAll('input[name="permissions"]:checked')].map(input=>input.value);
        if(checked.length===0){toast("请至少选择一项管理权限",true);return;}
        data[name]=checked.join(",");
      }
      else if(type==="checkbox")data[name]=el.checked;
      else if(type==="color"){
        const alpha=Number(form.elements.namedItem(name+"_alpha").value);
        if(!Number.isInteger(alpha)||alpha<0||alpha>255){toast("请选择有效的透明度",true);return;}
        data[name]=((alpha*16777216)+parseInt(el.value.slice(1),16))>>>0;
      }
      else if(name==="auto_group_ids")data[name]=el.value.trim();
      else if(lookupKind(name,oldData)){
        const raw=el.value.trim(),kind=lookupKind(name,oldData);
        if(required&&kind!=="all"&&!raw){toast("请先搜索并选择："+f[1],true);return;}
        data[name]=kind==="device"||name==="target_id"?raw:Number(raw||0);
      }
      else if(type==="number"||["status","group_type","rule_type","rule","permission_state"].includes(type)){
        if(el.value.trim()!==""||required)data[name]=Number(el.value||0);
      }else data[name]=el.value.trim();
    }
    if(state.modal.action==="edit"){
      if(oldData.id!==undefined&&!Object.prototype.hasOwnProperty.call(data,"id"))data.id=oldData.id;
      if(oldData.row_id!==undefined)data.row_id=oldData.row_id;
    }
    const buttons=[...(root.querySelector(".drawer-footer")?.querySelectorAll("button")||[])];
    m.saving=true;for(const btn of buttons)btn.disabled=true;
    try{
      const operation=m.action==="edit"?"update":"create";
      const result=await request(endpoint(activeKey())+"/"+operation,"POST",data);
      if(state.modal!==m)return;
      if(p.endpoint==="api_token"&&m.action==="create"){
        if(!result?.token)throw Error("服务器未返回新令牌");
        state.modal={kind:"created-api-token",token:result.token};
        render();
        return;
      }
      state.modal=null;
      if(["groups","mygroups","devicegroups","users","policies","collections","adminRoles","controlRoles"].includes(activeKey()))invalidateReferences();
      await load();
      toast(p.endpoint==="invite"?"邀请邮件已发送":"保存成功");
    }catch(e){toast(e.message,true);}
    finally{m.saving=false;for(const btn of buttons)btn.disabled=false;}
  }
  async function deleteEntry(id){
    const p=pages[activeKey()],r=state.rows.find(x=>rowIdentifier(x)===id);
    if(!r||(state.page==="mygroups"&&!canManagePersonalGroup(r))||!window.confirm("确定删除这条记录吗？"))return;
    const epoch=accountEpoch,key=activeKey();
    try{
      await request(endpoint(key)+"/delete","POST",{id:r.id,row_id:r.row_id});
      if(epoch!==accountEpoch)return;
      if(["groups","mygroups","devicegroups","users","policies","collections","adminRoles","controlRoles"].includes(key))invalidateReferences();
      toast("已删除");await load();
    }catch(e){if(epoch===accountEpoch)toast(e.message,true);}
  }
  function personalGroupRole(group){
    const userId=Number(state.user?.id);
    if(userId>0&&Number(group?.owner_user_id)===userId)return 3;
    const role=Number(group?.personal_role);
    return role===1||role===2?role:0;
  }
  function canManagePersonalGroup(group){return personalGroupRole(group)>=1;}
  function canManageGroupRoles(group,personal){return personal?personalGroupRole(group)>=2:canPageAction("groups","edit");}
  function rosterRole(group,user){
    if(Number(group?.owner_user_id)>0&&Number(group.owner_user_id)===Number(user.id))return 3;
    const role=Number(user.group_role);
    return role===1||role===2?role:0;
  }
  function groupRoleLabel(role){return ["普通成员","普通管理员","高级管理员","创建者"][role]||"普通成员";}
  function protectedGroupMember(m,user){
    if(!m.personal)return false;
    const role=personalGroupRole(m.group),target=rosterRole(m.group,user);
    return target===3||(role===2&&Number(user.id)===Number(state.user?.id))||(role===1&&target>=1);
  }
  function largeRosterTools(m){
    if(!m.paged)return "";
    const max=Math.max(1,Math.ceil(m.total/m.pageSize));
    const selectable=!m.readOnly&&["members","anchors"].includes(m.kind);
    const selection=selectable?'<div class="status-row"><span id="group-roster-selection-count" aria-live="polite">已选择 '+esc(m.selected.size)+' 名用户（包含其他页面）</span><button class="btn btn-sm" type="button" data-action="group-roster-clear">清除选择</button></div>':"";
    return '<div class="field"><label for="group-roster-keyword">搜索群组成员</label><input id="group-roster-keyword" value="'+esc(m.keyword)+'" placeholder="用户名、昵称或编号"><button class="btn btn-sm" type="button" data-action="group-roster-search">搜索</button></div>'+
      '<div class="status-row"><span>共 '+esc(m.total)+' 名成员 · 第 '+esc(m.page)+' / '+esc(max)+' 页</span><span>'+
      '<button class="btn btn-sm" type="button" data-action="group-roster-page" data-page="'+(m.page-1)+'" '+(m.page<=1?'disabled':'')+'>上一页</button> '+
      '<button class="btn btn-sm" type="button" data-action="group-roster-page" data-page="'+(m.page+1)+'" '+(m.page>=max?'disabled':'')+'>下一页</button></span></div>'+selection;
  }
  async function loadLargeGroupRoster(m,page=1,keyword=""){
    if(!m||!m.paged||m.saving)return;
    const manual=document.getElementById("member-form")?.elements?.manual_ids;
    if(manual)m.manualIDs=manual.value;
    const epoch=accountEpoch,sequence=(m.rosterSequence||0)+1;
    m.rosterSequence=sequence;m.loading=true;m.error="";m.keyword=keyword;
    const current=()=>state.modal===m&&epoch===accountEpoch&&m.rosterSequence===sequence;
    render();
    try{
      const base=m.personal?"/my/group":"/group";
      const path=m.kind==="anchors"&&m.readOnly?"/anchors":"/members";
      const params=new URLSearchParams({group_id:m.group.id,page,page_size:m.pageSize,keyword});
      const result=await request(base+path+"?"+params.toString());
      if(!current())return;
      m.total=Number(result.total)||0;m.page=Number(result.page)||page;
      m.users=result.users||[];
      m.roles=new Map(m.users.map(user=>[Number(user.id),m.roleChanges.get(Number(user.id))??rosterRole(m.group,user)]));
    }catch(e){if(current())m.error=e.message;}
    if(current()){m.loading=false;render();}
  }
  async function groupMembers(id,anchor,administrators=false){
    const group=state.rows.find(r=>String(r.id)===String(id));
    if(!group)return;
    const personal=state.page==="mygroups",epoch=accountEpoch;
    const readOnly=personal?!canManagePersonalGroup(group):!canPageAction("groups","edit");
    if(administrators&&!canManageGroupRoles(group,personal))return;
    const m={kind:administrators?"group-administrators":anchor?"anchors":"members",group,personal,readOnly,loading:true,error:"",selected:new Set(),users:[],roles:new Map()};
    const current=()=>state.modal===m&&epoch===accountEpoch;
    state.modal=m;
    if(Number(group.member_count)>500){
      Object.assign(m,{paged:true,page:1,pageSize:100,total:Number(group.member_count),keyword:"",roleChanges:new Map(),manualIDs:""});
      await loadLargeGroupRoster(m);
      return;
    }
    render();
    try{
      const rootPath=personal?"/my/group":"/group";
      const selected=await request(rootPath+"/"+(anchor?"anchors":"members")+"?group_id="+encodeURIComponent(id));
      if(!current())return;
      const candidates=administrators||readOnly?selected.users:anchor?
        (await request(rootPath+"/members?group_id="+encodeURIComponent(id))).users:
        (personal||!canPageAction("users","view"))?selected.users:
        (await request("/user/list?page=1&page_size=500")).list;
      if(!current())return;
      const rows=[...(candidates||[])];
      const displayed=new Map(rows.map((x,i)=>[Number(x.id),i]));
      for(const member of anchor?[]:(selected.users||[])){
        const index=displayed.get(Number(member.id));
        if(index===undefined){displayed.set(Number(member.id),rows.length);rows.push(member);}
        else rows[index]={...rows[index],...member};
      }
      m.selected=new Set((selected.user_ids||[]).map(Number));m.users=rows;
      m.roles=new Map(rows.map(user=>[Number(user.id),rosterRole(group,user)]));
    }catch(e){if(!current())return;m.error=e.message;}
    if(current()){m.loading=false;render();}
  }
  async function saveGroupRoles(){
    const m=state.modal;
    if(m?.kind!=="group-administrators"||m.loading||m.saving||m.error||!canManageGroupRoles(m.group,m.personal))return;
    const changes=m.paged?[...m.roleChanges].map(([user_id,role])=>({user_id,role})):
      m.users.filter(user=>m.roles.get(Number(user.id))!==rosterRole(m.group,user))
      .map(user=>({user_id:Number(user.id),role:m.roles.get(Number(user.id))}));
    if(!changes.length){state.modal=null;render();return;}
    const epoch=accountEpoch;
    const buttons=[...(root.querySelector(".drawer-footer")?.querySelectorAll("button")||[])];
    m.saving=true;for(const button of buttons)button.disabled=true;
    try{
      await request((m.personal?"/my/group":"/group")+"/administrators","POST",{group_id:m.group.id,changes});
      if(epoch!==accountEpoch||state.modal!==m)return;
      state.modal=null;toast("群组管理员已更新");await load();
    }catch(e){if(epoch===accountEpoch&&state.modal===m)toast(e.message,true);}
    finally{m.saving=false;for(const button of buttons)button.disabled=false;}
  }
  function parseIds(value){
    if(!value.trim())return [];
    const list=value.split(",").map(x=>x.trim()).filter(Boolean);
    if(list.some(x=>!/^[1-9][0-9]*$/.test(x)))throw Error("用户 ID 需要用逗号分隔的正整数");
    return list.map(Number);
  }
  async function submitMembers(action){
    const m=state.modal,form=document.getElementById("member-form");if(!m||!form||m.loading||m.saving||m.error)return;
    let ids;try{
      if(m.paged){
        if(!["add","remove"].includes(action))return;
        ids=m.kind!=="anchors"&&action==="add"?parseIds(form.elements.manual_ids.value):[...m.selected];
        ids=[...new Set(ids)];
        if(!ids.length){toast("请先选择用户",true);return;}
      }else{
        ids=[...new Set([...Array.from(form.querySelectorAll('input[name="selected"]:checked')).map(x=>Number(x.value)),...(m.kind==="anchors"?[]:parseIds(form.elements.manual_ids.value))])];
      }
    }catch(e){toast(e.message,true);return;}
    if(m.readOnly)return;
    if(action==="remove"){
      const prompt=m.kind==="anchors"?"确定取消所选 "+ids.length+" 名用户的公共成员身份吗？":"确定将所选 "+ids.length+" 名用户移出群组吗？";
      if(!window.confirm(prompt))return;
    }
    if(action==="replace"&&!window.confirm("确定将"+(m.kind==="anchors"?"公共成员":"群组成员")+"设为选中的 "+ids.length+" 人吗？"))return;
    const epoch=accountEpoch;
    const buttons=[...(root.querySelector(".drawer-footer")?.querySelectorAll("button")||[])];
    m.saving=true;for(const button of buttons)button.disabled=true;
    try{
      const base=m.personal?"/my/group":"/group";
      const url=m.kind==="anchors"?base+"/anchors":base+"/members/batch";
      const payload=m.kind==="anchors"&&!m.paged?{group_id:m.group.id,user_ids:ids}:{group_id:m.group.id,user_ids:ids,action};
      await request(url,"POST",payload);
      if(epoch!==accountEpoch||state.modal!==m)return;
      state.modal=null;toast("群组成员已更新");await load();
    }catch(e){if(epoch===accountEpoch&&state.modal===m)toast(e.message,true);}
    finally{m.saving=false;for(const button of buttons)button.disabled=false;}
  }
  async function transferAddressBookCSV(){
    const m=state.modal,operation=m?.operation;
    if(m?.kind!=="csv"||m.saving||!["import","export"].includes(operation))return;
    const ownerField=document.getElementById("csv-owner");
    const owner=ownerField?Number(ownerField.value):null;
    if(ownerField&&(!Number.isSafeInteger(owner)||owner<=0)){toast("请填写有效的所属账户 ID",true);return;}
    const path=endpoint("addressbooks")+"/"+operation+(ownerField?"?user_id="+encodeURIComponent(owner):"");
    const headers={"api-token":state.token,"Accept":operation==="import"?"application/json":"text/csv"};
    let body;
    if(operation==="import"){
      const file=document.getElementById("csv-file")?.files?.[0];
      if(!file){toast("请选择 CSV 文件",true);return;}
      if(file.size>4*1024*1024){toast("CSV 文件不能超过 4 MB",true);return;}
      // Submit the original bytes so that the server can validate UTF-8 and size.
      body=file;
      headers["Content-Type"]="text/csv; charset=utf-8";
    }
    const epoch=accountEpoch,current=()=>epoch===accountEpoch&&state.modal===m;
    const controller=new AbortController(),timer=setTimeout(()=>controller.abort(),120000);
    m.saving=true;
    const updateControls=()=>{
      const button=document.querySelector('[data-action="csv-submit"]');
      if(button){
        button.disabled=m.saving;
        button.textContent=m.saving?(operation==="import"?"正在导入…":"正在生成…"):(operation==="import"?"导入 CSV":"下载 CSV");
      }
      const dialog=document.getElementById("modal-overlay");
      dialog?.querySelectorAll('#csv-file,[data-action="close-modal"],.entity-picker button').forEach(control=>{control.disabled=m.saving;});
      const status=document.getElementById("csv-transfer-status");
      if(status)status.hidden=!m.saving;
    };
    updateControls();
    try{
      const reply=await fetch(API+path,{
        method:operation==="import"?"POST":"GET",headers,body,
        cache:"no-store",credentials:"same-origin",signal:controller.signal
      });
      if(!current())return;
      if(operation==="import"){
        const res=await reply.json();
        if(!current())return;
        if(!reply.ok||res.code!==0)throw Error(res.error||res.message||"地址簿导入失败");
        const result=res.data||{};
        state.modal=null;
        toast("CSV 导入完成：新增 "+(result.created||0)+" 条，更新 "+(result.updated||0)+" 条");
        await load();
      }else{
        const blob=await readCSVResponse(reply,"地址簿导出失败");
        if(!current())return;
        downloadCSV(blob,"rustdesk-addressbook.csv");
        state.modal=null;render();toast("CSV 文件已生成");
      }
    }catch(err){if(current())toast(err.name==="AbortError"?"请求超时，请检查地址簿后再重试":err.message,true);}
    finally{clearTimeout(timer);m.saving=false;if(current())updateControls();}
  }

  function isValidIP(value){
    let ip=String(value||"").trim();
    const ipv4=text=>{
      const parts=text.split(".");
      return parts.length===4&&parts.every(part=>/^(0|[1-9]\d{0,2})$/.test(part)&&Number(part)<=255);
    };
    if(!ip.includes(":"))return ipv4(ip);
    if(ip.length>45)return false;
    if(ip.includes(".")){
      const tail=ip.slice(ip.lastIndexOf(":")+1);
      if(!ipv4(tail))return false;
      ip=ip.slice(0,ip.lastIndexOf(":")+1)+"0:0";
    }
    const halves=ip.split("::");
    if(halves.length>2)return false;
    const groups=halves.flatMap(part=>part===""?[]:part.split(":"));
    if(!groups.every(part=>/^[0-9a-fA-F]{1,4}$/.test(part)))return false;
    return halves.length===2?groups.length<8:groups.length===8;
  }
  async function submitServerForm(form){
    const feature=serverCombinedFeatures[state.commandSelected];
    if(feature?.write)return sendCommand(form,feature.write);
    if(feature?.actions)return sendCommand(form,feature.actions[0]);
    if(feature?.enable&&feature?.disable){
      const selected=form.elements.policy?.value;
      if(!["yes","no"].includes(selected)){toast("请选择启用或关闭",true);return;}
      return sendCommand(form,selected==="yes"?feature.enable:feature.disable);
    }
    return sendCommand(form);
  }
  async function sendCommand(form,commandID=state.commandSelected,resultKey=state.commandSelected){
    const cmd=serverCommandByID(commandID);
    if(!cmd||serverActionsDisabled())return;
    let option="",value=String(form.elements.option?.value||form.elements.device_id?.value||"").trim();
    if(cmd.mode.startsWith("fixed-"))option=cmd.mode.slice(6);
    else if(cmd.mode==="ip-pair"){
      const a=form.elements.ip1.value.trim(),b=form.elements.ip2.value.trim();
      if(!isValidIP(a)||!isValidIP(b)){toast("请填写两个有效的 IP 地址",true);return;}
      option=a+" "+b;
    }else if(cmd.mode==="ip"||cmd.mode==="ip-remove"){
      if(!isValidIP(value)){toast("请输入有效的 IPv4 或 IPv6 地址",true);return;}
      option=value+(cmd.mode==="ip-remove"?" -":"");
    }else if(cmd.mode==="identifier"||cmd.mode==="identifier-remove"){
      if(!/^[a-zA-Z0-9_.:-]{1,128}$/.test(value)){toast("请先选择有效的设备 ID",true);return;}
      option=value+(cmd.mode==="identifier-remove"?" -":"");
    }else if(cmd.mode==="number"){
      const num=Number(value);
      if(!value||!Number.isFinite(num)||num<=0||num>1e9||cmd.cmd==="downgrade-threshold"&&num>1||cmd.cmd==="downgrade-start-check"&&!Number.isInteger(num)){toast("请填写符合当前设置范围的正数",true);return;}
      option=String(num);
    }else if(cmd.mode==="servers"){
      const entries=value.split(",").map(x=>x.trim()).filter(Boolean);
      if(!entries.length||entries.length>32||entries.some(x=>!/^[a-zA-Z0-9._:\[\]-]+$/.test(x))){
        toast("请使用英文逗号分隔有效的服务器地址，最多 32 个",true);return;
      }
      option=entries.join(",");
    }
    if(cmd.mode!=="none"&&!cmd.mode.startsWith("fixed-")&&!option){toast("请填写该操作要求的参数",true);return;}
    const isRead=cmd.mode==="none"&&cmd.cmd!=="reload-geo"||cmd.mode==="identifier"||cmd.mode==="ip-pair"||
      cmd.mode==="ip"&&["blacklist","blocklist","ip-blocker"].includes(cmd.cmd);
    if(!isRead&&!window.confirm("确认执行“"+cmd.title+"”吗？"))return;
    resetServerQuery();
    const epoch=accountEpoch,submittedPolicy=document.getElementById("server-policy-value")?.value;
    state.serverBusy=true;state.serverPendingCommand=resultKey;
    // Keep the editor values and focus while the request is in progress.
    updateServerActionButtons();
    const resultNode=document.getElementById("server-result");
    if(resultNode)resultNode.innerHTML='<div class="loading-table"><span class="spinner"></span>正在读取服务器状态…</div>';
    try{
      const response=await request("/rustdesk/execute","POST",{target:cmd.target,cmd:cmd.cmd,option});
      if(!response||typeof response!=="object"||!response.kind)throw Error("服务器返回的数据格式无效");
      let displayed=response;
      const refreshMap={
        "blacklist-add":"blacklist","blacklist-remove":"blacklist",
        "blocklist-add":"blocklist","blocklist-remove":"blocklist"
      };
      const refresh=refreshMap[cmd.cmd]||(
        !isRead&&["relay-servers","always-use-relay","must-login","downgrade-threshold",
          "downgrade-start-check","limit-speed","total-bandwidth","single-bandwidth",
          "ip-blocker","ip-changes"].includes(cmd.cmd)?cmd.cmd:"");
      if(refresh&&epoch===accountEpoch){
        try{
          const current=await request("/rustdesk/execute","POST",{target:cmd.target,cmd:refresh,option:""});
          if(!current||typeof current!=="object"||!current.kind)throw Error("服务器返回的数据格式无效");
          displayed=current;
        }catch{displayed=response;}
      }
      if(epoch!==accountEpoch)return;
      state.serverResults[resultKey]=displayed;
      if(isServerCommandSelected(resultKey))state.serverError="";
      toast(isRead?"查询完成":"操作请求已发送至服务器");
    }catch(err){
      if(epoch!==accountEpoch)return;
      if(isServerCommandSelected(resultKey))state.serverError=err.message;
      toast(err.message,true);
    }finally{
      if(epoch===accountEpoch){
        state.serverPendingCommand="";
        if(isServerCommandSelected(resultKey)){
          state.serverBusy=false;
          const currentPolicy=document.getElementById("server-policy-value")?.value;
          updateServerResult(serverCommandByID(resultKey),!isRead&&currentPolicy===submittedPolicy);
        }else{updateServerActionButtons();}
      }
    }
  }

  function addMultiPickerValue(picker,id){
    const target=document.getElementById(picker?.dataset.target||"");
    if(!target)return;
    const values=target.value.split(/[,，\s]+/).filter(Boolean);
    if(!values.includes(id))values.push(id);
    target.value=values.join(",");
    const kind=picker.dataset.picker,label=lookupLabels[kind]||"用户";
    const selected=picker.querySelector(".picker-selected");
    selected.innerHTML=values.map(value=>'<button type="button" class="picker-chip" data-action="picker-remove" data-id="'+esc(value)+'" aria-label="移除'+label+' '+esc(value)+'">'+(kind==="device"&&Object.prototype.hasOwnProperty.call(state.deviceNames,value)?deviceStatusDot(value):kind==="user"?userAvatar(value,referenceText("user",value)):"")+( ["user","user_group","deployment_record","trash_record"].includes(kind)?esc(referenceText(kind,value)):esc(label+" "+value))+' ×</button>').join("");
    picker.querySelector(".picker-results").hidden=true;
    picker.querySelector(".picker-selection").textContent="已选择 "+values.length+" 个"+label;
    hydrateAvatars(picker);
  }
  function openWebClientDevice(id,name){
    const deviceId=String(id||"").trim();
    if(!deviceId)return;
    const params=new URLSearchParams({id:deviceId});
    if(name)params.set("name",String(name).slice(0,160));
    const tab=window.open("/webclient2/?"+params.toString(),"_blank");
    if(tab)tab.opener=null;
    else toast("浏览器阻止了打开新标签页，请在浏览器中允许该操作。",true);
  }
  const deviceGroupManager=window.RustDeskDeviceGroupManager?.({state,request,render,modal,toast,esc,dateTime,deviceStatusDot,referenceText,canPageAction,reloadDirectory:load})||null;
  document.addEventListener("click",async event=>{
    const clickTarget=event.target;
    if(clickTarget?.closest?.(".picker-overlay")&&!clickTarget.closest(".picker-dialog")){
      closePickerDialog();return;
    }
    if((clickTarget?.id==="modal-overlay"||clickTarget?.closest?.("#modal-overlay"))&&!clickTarget?.closest?.(".drawer")){
      if(state.modal?.saving||needsProfileCompletion()||avatarPromptRequired())return;
      if(dismissAvatarPrompt())return;
      if(state.modal?.previous||state.modal?.savedView)restorePreviousModal();else{state.modal=null;render();}return;
    }
    const el=event.target.closest("[data-action],[data-view]");
    if(!el)return;
    if(el.dataset.view){view(el.dataset.view);return;}
    const a=el.dataset.action;
    if(a==="avatar-policy-retry"){if(!state.avatarPolicyLoading){const pending=refreshAvatarPolicy();render();await pending;}return;}
    if(a==="avatar-edit"){
      if(!state.user||!state.token||avatarEditor||avatarMutation)return;
      if(!window.RustDeskAvatar){toast("头像编辑器暂不可用，请刷新页面",true);return;}
      const token=state.token,prompt=state.modal?.kind==="avatar-policy",accountID=state.user.id;
      avatarEditor=window.RustDeskAvatar.openEditor({
        closed:()=>{avatarEditor=null;},
        save:async blob=>{
          if(token!==state.token||!state.user)throw Error("登录状态已变更，请重新登录");
          const result=await request("/user/avatar","POST",blob);
          if(token!==state.token||!state.user)throw Error("登录状态已变更，请重新登录");
          if(!/^\/avatar\/[1-9][0-9]{0,19}\/[a-f0-9]{48}\.webp$/.test(result?.avatar||""))throw Error("服务器未返回有效头像地址");
          if(prompt){
            const confirmed=await request("/user/current");
            if(token!==state.token||!state.user||String(confirmed?.id)!==String(accountID))throw Error("登录状态已变更，请重新登录");
            if(confirmed.avatar!==result.avatar)throw Error("暂未确认头像已保存，请重试");
          }
          avatarRevision++;state.user={...state.user,avatar:result.avatar};
          if(state.modal?.kind==="avatar-policy")state.modal=null;
          avatarDirectory?.clear();render();toast("头像已保存");
        }
      });
      return;
    }
    if(a==="avatar-remove"){
      if(!state.user||!state.token||avatarMutation||avatarEditor||!state.user.avatar)return;
      if(!window.confirm("确定移除当前头像？"))return;
      const token=state.token;avatarMutation=true;el.disabled=true;
      try{
        await request("/user/avatar","DELETE");
        if(token===state.token&&state.user){avatarRevision++;state.user={...state.user,avatar:""};avatarDirectory?.clear();render();toast("头像已移除");}
      }catch(err){toast(err.message,true);}
      finally{avatarMutation=false;el.disabled=false;}
      return;
    }
    if(a==="device-group-devices"){if(deviceGroupManager)await deviceGroupManager.open(el.dataset.id);return;}
    if(deviceGroupManager&&await deviceGroupManager.handleAction(a,el))return;
    if(a==="device-connect"){
      openWebClientDevice(el.dataset.deviceId,el.dataset.deviceName);
      return;
    }
    if(a==="entity-detail"){
      await openEntityDetail(el.dataset.entityType,el.dataset.entityId,el.dataset.entityLabel);
      return;
    }
    if(a==="entity-back"){
      restorePreviousModal();return;
    }
    if(a==="entity-admin-edit"){
      const m=state.modal,record=m?.kind==="entity"&&m.entityType==="user"?m.info:null;
      if(!record?.id||!canPageAction("users","edit")||(!state.isAdmin&&record.is_admin))return;
      state.page="users";state.query=record.username||"";state.pageNo=1;
      clearTimeout(debounce);pushViewHash("#/users?search="+encodeURIComponent(state.query));
      state.modal=null;render();await load();
      const row=state.rows.find(item=>String(item.id)===String(record.id));
      if(row)await openEditor(String(row.id),"edit");
      return;
    }
    if(a==="entity-open-list"){
      const m=state.modal;if(m?.kind!=="entity"||!m.destination)return;
      view(m.destination,m.destination==="profile"?"":m.entityType==="user"?String(m.info.username||m.entityId):m.entityId);
      return;
    }
    if(a==="refresh"){
      const page=state.page,command=state.commandSelected,sequence=state.serverQuerySequence;
      if(page==="settings")resetSettingsLogTraversal();
      invalidateReferences();
      await load();
      if(page==="server"&&isServerCommandSelected(command)&&sequence===state.serverQuerySequence)await querySelectedServerCommand(serverSelectedCommand());
      return;
    }
    if(a==="server-tab"){
      const tab=el.dataset.tab;
      if(!["overview","id","relay"].includes(tab))return;
      state.serverTab=tab;
      state.serverCategory="";
      state.commandSelected=tab==="relay"?"relay-usage":"id-relay-read";
      if(tab==="overview"){resetServerQuery();render();}
      else await querySelectedServerCommand(serverSelectedCommand());
      return;
    }
    if(a==="server-category"){
      const section=state.serverTab==="relay"?"中继服务器":"ID 服务器";
      const command=serverCommandCatalog.find(cmd=>cmd.section===section&&!serverHiddenCommands.has(cmd.id)&&
        serverCommandCategory(cmd)===el.dataset.category);
      if(!command)return;
      state.serverCategory=el.dataset.category;
      state.commandSelected=command.id;
      await querySelectedServerCommand(command);return;
    }
    if(a==="server-select"){
      const command=serverCommandCatalog.find(item=>item.id===el.dataset.id);
      if(!command)return;
      state.commandSelected=command.id;state.serverCategory=serverCommandCategory(command);
      const pending=querySelectedServerCommand(command);
      document.getElementById("server-command-panel")?.scrollIntoView({block:"nearest"});
      await pending;
      return;
    }
    if(a==="settings-tab"){
      const key=el.dataset.tab;
      if(!["general","server","storage","runtime","overview","all"].includes(key))return;
      state.settingsTab=key;state.settingsCategory="";state.settingsSearch="";render();return;
    }
    if(a==="settings-category"){
      state.settingsCategory=el.dataset.category||"";state.settingsSearch="";render();return;
    }
    if(a==="server-query"){await querySelectedServerCommand(serverSelectedCommand());return;}
    if(a==="server-modify"){
      const form=document.getElementById("command-form");
      if(form&&form.reportValidity())await sendCommand(form,el.dataset.id,state.commandSelected);
      return;
    }
    if(a==="server-policy-save"){
      const selected=document.getElementById("server-policy-value")?.value;
      const feature=serverCombinedFeatures[state.commandSelected];
      if(!feature||!["yes","no"].includes(selected)){toast("请选择启用或关闭",true);return;}
      const form=document.getElementById("command-form");
      if(form)await sendCommand(form,selected==="yes"?feature.enable:feature.disable,state.commandSelected);
      return;
    }
    if(a==="picker-open"){await openPickerDialog(el.closest(".entity-picker"));return;}
    if(a==="picker-close"){closePickerDialog();return;}
    if(a==="picker-page"){const picker=el.closest(".picker-dialog");if(picker)await lookupPicker(picker,Number(el.dataset.page),Number(el.dataset.direction)||1);return;}
    if(a==="picker-search"){
      const picker=el.closest(".picker-dialog")||el.closest(".entity-picker");
      if(!picker)return;
      clearTimeout(picker.searchTimer);
      await lookupPicker(picker);
      return;
    }
    if(a==="picker-clear"){
      const picker=el.closest(".entity-picker");
      if(!picker)return;
      clearTimeout(picker.searchTimer);
      picker.dataset.sequence=String(Number(picker.dataset.sequence||0)+1);
      if(picker.dataset.target){
        const target=document.getElementById(picker.dataset.target);
        if(target)target.value="";
        picker.querySelector(".picker-selected").replaceChildren();
      }else picker.querySelector(".picker-id").value="";
      picker.querySelector(".picker-trigger-label").textContent="点击选择"+(lookupLabels[picker.dataset.picker]||"对象");
      picker.querySelector(".picker-results").hidden=true;
      picker.querySelector(".picker-selection").textContent="尚未选择";
      return;
    }
    if(a==="picker-manual-single"){
      const picker=el.closest(".entity-picker"),input=picker?.querySelector(".picker-manual-value");
      if(!picker||!input)return;
      const value=input.value.trim();
      if(!/^[A-Za-z0-9_.:*?@-]{1,253}$/.test(value)){toast("请输入有效的设备 ID",true);return;}
      picker.querySelector(".picker-id").value=value;
      picker.querySelector(".picker-trigger-label").textContent=value;
      picker.querySelector(".picker-results").hidden=true;
      picker.querySelector(".picker-selection").textContent="已填写设备 ID："+value;
      input.value="";return;
    }
    if(a==="picker-manual-add"){
      const picker=el.closest(".entity-picker"),input=picker?.querySelector(".picker-manual-value");
      if(!picker?.dataset.target||!input)return;
      const value=input.value.trim();
      if(!/^[A-Za-z0-9_.:*?@-]{1,253}$/.test(value)){toast("请输入有效的设备 ID 或匹配规则",true);return;}
      addMultiPickerValue(picker,value);input.value="";return;
    }
    if(a==="picker-select"){
      const fromDialog=!!el.closest(".picker-dialog");
      const picker=fromDialog?state.pickerDialog?.picker:el.closest(".entity-picker");
      if(!picker)return;
      const id=el.dataset.id,title=el.dataset.title;
      if(picker.dataset.target){
        addMultiPickerValue(picker,id);
        if(fromDialog){
          const q=state.pickerDialog?.dialog?.querySelector(".picker-query");
          if(q){q.focus();}
        }
      }else{
        picker.querySelector(".picker-id").value=id;
        picker.dataset.username=el.dataset.username||"";
        const label=(title||referenceText(picker.dataset.picker,id));
        if(picker.dataset.picker==="user"){
          picker.querySelector(".picker-trigger-label").innerHTML=userAvatar(id,label)+esc(label+"（编号 "+id+"）");
          hydrateAvatars(picker);
        }else picker.querySelector(".picker-trigger-label").textContent=label+"（编号 "+id+"）";
        picker.querySelector(".picker-selection").textContent="已选择："+label+"（"+id+"）";
      }
      picker.querySelector(".picker-results").hidden=true;
      if(fromDialog&&!picker.dataset.target)closePickerDialog();
      return;
    }
    if(a==="picker-remove"){
      const picker=el.closest(".entity-picker"),target=document.getElementById(picker?.dataset.target||"");
      if(!picker||!target)return;
      const values=target.value.split(",").filter(v=>v&&v!==el.dataset.id);
      target.value=values.join(",");
      el.remove();
      picker.querySelector(".picker-selection").textContent="已选择 "+values.length+" 个"+(lookupLabels[picker.dataset.picker]||"用户");
      return;
    }
    if(a==="toggle-section"){
      const section=el.dataset.section;
      state.navCollapsed[section]=!state.navCollapsed[section];
      localStorage.setItem("rustdesk.console.nav-collapsed",JSON.stringify(state.navCollapsed));
      render();return;
    }
    if(a==="mobile-sort-dir"){
      const order=tableSortOrder(activeKey());
      if(defaultDescendingLogTables.has(activeKey())&&!state.sort[activeKey()]&&!pages[activeKey()]?.columns?.some(([key])=>key===order.key))return;
      state.sort[activeKey()]={key:order.key||pages[activeKey()]?.columns?.[0]?.[0],dir:order.dir===-1?1:-1};
      state.pageNo=1;await load();return;
    }
    if(a==="table-details"){
      const row=document.querySelector('.table-detail-row[data-details-row="'+el.dataset.row+'"]');
      if(row){row.hidden=!row.hidden;el.setAttribute("aria-expanded",String(!row.hidden));el.textContent=row.hidden?"查看详情":"收起详情";}
      return;
    }
    if(a==="table-autofit"){autoFitTableColumns();return;}
    if(a==="table-columns"){state.showAllColumns[state.page]=!state.showAllColumns[state.page];render();return;}
    if(a==="sort-table"){
      const key=el.dataset.column,order=state.sort[activeKey()]||{};
      if(!pages[activeKey()]?.columns?.some(([column])=>column===key))return;
      state.sort[activeKey()]={key,dir:order.key===key&&order.dir===1?-1:1};
      state.pageNo=1;await load();return;
    }
    if(a==="storage-settings-save"){
      const current=state.settings;
      if(!current)return;
      const changes=[];
      for(const item of current.items.filter(x=>x.active&&x.key.startsWith("storage."))){
        const field=document.getElementById("setting-value-"+item.key);
        if(!field)continue;
        const clear=item.sensitive&&document.getElementById("setting-value-"+item.key+"-clear")?.checked;
        if(item.sensitive){
          if(clear)changes.push({key:item.key,enabled:true,value:""});
          else if(field.value!=="")changes.push({key:item.key,enabled:true,value:field.value});
        }else{
          const saved=item.override_enabled?item.stored_value:item.current_value;
          if(field.value!==String(saved??""))changes.push({key:item.key,enabled:true,value:field.value});
        }
      }
      if(!changes.length){toast("没有需要保存的文件存储配置","info");return;}
      if(!window.confirm("保存全部已编辑的文件存储配置？切换存储位置前，请先迁移现有文件。保存后需要重新启动 API。"))return;
      const payload={bootstrap_version:current.bootstrap_version,database_version:current.database_version,changes};
      el.disabled=true;
      try{
        await request("/settings/validate","POST",payload);
        await request("/settings/overrides","PATCH",payload);
        toast("已保存文件存储配置，重启 API 后生效");await load();
      }catch(e){toast(e.message,true);}finally{el.disabled=false;}
      return;
    }
    if(a==="setting-save"||a==="setting-reset"){
      const item=state.settings?.items?.find(x=>x.key===el.dataset.id);
      if(!item)return;
      const reset=a==="setting-reset";
      const field=document.getElementById("setting-value-"+item.key);
      const change={key:item.key,enabled:!reset};
      if(!reset){
        if(!field)return;
        if(!item.sensitive||field.value!=="")change.value=field.value;
        if(item.sensitive&&field.value===""&&!item.override_enabled){
          toast("请先填写需要保存的敏感设置值",true);return;
        }
        const notice=[item.name,item.key==="admin.avatar-policy"?"仅影响管理网页头像提示，保存后生效。":"保存后需要重新启动 API。",riskNotice(item.key)].filter(Boolean).join("\n");
        if(!window.confirm(notice+"\n确认保存吗？"))return;
      }
      const current=state.settings;
      const payload={bootstrap_version:current.bootstrap_version,
        database_version:current.database_version,changes:[change]};
      try{
        if(!reset)await request("/settings/validate","POST",payload);
        await request(reset?"/settings/overrides/reset":"/settings/overrides",reset?"POST":"PATCH",payload);
        if(item.key==="admin.avatar-policy"){
          await refreshAvatarPolicy();
          toast(reset?"已恢复头像策略的基础配置":"头像策略已保存");
        }else toast(reset?"已关闭网页覆盖，重启后恢复原设置":"已保存覆盖设置，重启 API 后生效");
        await load();
      }catch(e){toast(e.message,true);}
      return;
    }
    if(a==="settings-log-page"){
      const key=el.dataset.key;if(state.page!=="settings"||state.loading||!["settings","settingsOutbox"].includes(key))return;
      const current=state.settingsLogCursors[key];
      if(el.dataset.direction==="next"&&current.next&&!current.stack.includes(current.next))current.stack.push(current.next);
      else if(el.dataset.direction==="previous"&&current.stack.length>1)current.stack.pop();else return;
      current.next="";await load();return;
    }
    if(a==="settings-outbox-category"){
      if(!["push","notification"].includes(el.dataset.category))return;
      if(state.settingsFailedCategory!==el.dataset.category)resetSettingsLogCursor("settingsOutbox");state.settingsFailedCategory=el.dataset.category;
      await load();
      return;
    }
    if(a==="settings-outbox-retry"){
      if(!window.confirm("确定重新处理此通知事件吗？"))return;
      try{await request("/settings/outbox/retry","POST",
        {category:el.dataset.category,id:Number(el.dataset.id)});
        toast("已重新提交事件");resetSettingsLogCursor("settingsOutbox");await load();
      }catch(e){toast(e.message,true);}
      return;
    }

    if(a==="push-stream-copy"){
      const field=document.getElementById("push-stream-secret");
      if(!field)return;
      field.focus();field.select();
      try{
        if(window.navigator?.clipboard?.writeText){
          await window.navigator.clipboard.writeText(field.value);
          toast("已复制 SSE 密钥");
        }else toast("已选择密钥，请手动复制","info");
      }catch{toast("已选择密钥，请手动复制","info");}
      return;
    }
    if(a==="push-stream-revoke"){
      const id=Number(el.dataset.id);
      if(!Number.isSafeInteger(id)||id<=0||!window.confirm("确定撤销该 SSE 密钥吗？现有订阅连接将在凭据重新检查后关闭。"))return;
      try{await request("/push/stream-keys/revoke","POST",{id});toast("密钥已撤销");await load();}
      catch(e){toast(e.message,true);}
      return;
    }
    if(a==="push-new"){state.pushEditing=null;render();return;}
    if(a==="push-edit"){
      const found=state.pushChannels.find(item=>String(item.id)===String(el.dataset.id));
      if(found){state.pushEditing={...found};render();}
      return;
    }
    if(a==="push-delete"){
      const id=Number(el.dataset.id);
      if(!Number.isSafeInteger(id)||id<=0||!window.confirm("确定删除该推送渠道和发送记录吗？"))return;
      try{
        await request("/push/channels/delete","POST",{id});
        state.pushEditing=null;toast("推送渠道已删除");await load();
      }catch(err){toast(err.message,true);}
      return;
    }
    if(a==="push-test"){
      const id=Number(el.dataset.id);
      if(!Number.isSafeInteger(id)||id<=0)return;
      try{await request("/push/channels/test","POST",{id});toast("测试通知已加入发送队列");await load();}
      catch(err){toast(err.message,true);}
      return;
    }
    if(a==="log-cleanup-preview"||a==="log-cleanup-run"){
      try{
        const input=readLogCleanupInput();
        if(a==="log-cleanup-preview"){
          const params=new URLSearchParams(input);
          state.cleanupRequest={...input,days:input.days||30};
          state.cleanupPreview=await request("/audit/cleanup/preview?"+params.toString());
          render();
        }else{
          if(!state.cleanupPreview||state.cleanupPreview.total<1||
             input.kind!==state.cleanupRequest.kind||input.mode!==state.cleanupRequest.mode||
             (input.mode==="older"&&input.days!==state.cleanupRequest.days)){
            toast("请先查看当前条件下符合清理要求的记录",true);return;
          }
          const category=cleanupKinds.find(([key])=>key===input.kind)?.[1]||"记录";
          if(!window.confirm("确定永久清理 "+category+" 中的 "+state.cleanupPreview.total+" 项历史数据吗？删除后无法恢复。"))return;
          const result=await request("/audit/cleanup","POST",{...input,confirmation:"DELETE_LOGS"});
          state.cleanupPreview=null;
          toast("已清理 "+(result.deleted||0)+" 项历史数据");
          await load();
        }
      }catch(error){toast(error.message,true);}
      return;
    }
    if(a==="push-retry"){
      const id=Number(el.dataset.id);
      if(!Number.isSafeInteger(id)||id<=0)return;
      try{await request("/push/history/retry","POST",{id});toast("消息已重新提交");await load();}
      catch(err){toast(err.message,true);}
      return;
    }
    if(a==="book-entries"||a==="book-collections"){state.bookTab=a==="book-entries"?"entries":"collections";state.pageNo=1;state.query="";await load();return;}
    if(a==="retry-session"){await bootstrap();return;}
    if(a==="theme"){state.theme=state.theme==="dark"?"light":"dark";document.documentElement.dataset.theme=state.theme;localStorage.setItem("rustdesk.console.theme",state.theme);render();return;}
    if(a==="mobile-open"||a==="mobile-close"){setMobileNavigation(a==="mobile-open");return;}
    if(a==="close-modal"){
      if(state.modal?.saving||needsProfileCompletion()||avatarPromptRequired())return;
      if(dismissAvatarPrompt())return;
      if(state.modal?.kind==="mfa-login"){state.modal=null;await getOptions();render();return;}
      if(state.modal?.previous||state.modal?.savedView){restorePreviousModal();return;}
      if(["public-reset-password","accept-invitation"].includes(state.modal?.kind))location.hash="#/overview";
      state.modal=null;render();return;
    }
    if(a==="passkey-login"){await passkeyLogin();return;}
    if(a==="passkey-register"){await passkeyRegister();return;}
    if(a==="passkey-rename"){
      const found=state.passkeys.find(item=>String(item.id)===String(el.dataset.id));
      if(!found)return;
      state.passkeyRename=Number(found.id);state.passkeyRenameDraft=passkeyDisplayName(found);render();
      document.getElementById("passkey-rename-name")?.focus?.();
      document.getElementById("passkey-rename-name")?.select?.();
      return;
    }
    if(a==="passkey-rename-cancel"){closePasskeyRename();return;}
    if(a==="passkey-revoke"){
      const found=state.passkeys.find(item=>String(item.id)===String(el.dataset.id)),epoch=accountEpoch;
      if(!found||!window.confirm("确定移除通行密钥“"+passkeyDisplayName(found)+"”吗？"))return;
      try{
        await request("/passkey/revoke","POST",{id:Number(found.id)});
        if(epoch!==accountEpoch)return;
        state.passkeys=state.passkeys.filter(item=>String(item.id)!==String(found.id));
        render();
        (document.querySelector('[data-action="passkey-revoke"]')||document.getElementById("passkey-name"))?.focus?.();
        toast("通行密钥已移除");
      }catch(err){if(epoch===accountEpoch)toast(passkeyMessage(err),true);}
      return;
    }
    if(a==="register-account"&&state.options?.register&&!state.token){state.modal={kind:"register-account"};render();return;}
    if(a==="edit-account-profile"&&state.user){state.modal={kind:"account-profile"};render();return;}
    if(a==="forgot-password"){state.modal={kind:"forgot-password"};render();return;}
    if(a==="logout"){await logout();return;}
    if(a==="submit-access-rule"){
      const form=document.getElementById("edit-form");
      if(form&&form.reportValidity())await saveEditor(form);
      return;
    }
    if(a==="submit-admin-role"){
      const form=document.getElementById("edit-form");
      if(form&&form.reportValidity())await saveEditor(form);
      return;
    }
    if(a==="submit-control-role"){
      const form=document.getElementById("edit-form");
      if(form&&form.reportValidity())await saveEditor(form);
      return;
    }
    if(a==="submit-invitation"){
      const form=document.getElementById("edit-form");
      if(form&&form.reportValidity())await saveEditor(form);
      return;
    }
    if(a==="submit-api-token"){
      const form=document.getElementById("edit-form");
      if(form&&form.reportValidity())await saveEditor(form);
      return;
    }
    if(a==="rules-batch-share"||a==="rules-batch-revoke"){
      state.modal={kind:"rules-batch",action:a==="rules-batch-share"?"share":"revoke"};
      render();return;
    }
    if(a==="rules-batch-submit"){
      if(state.modal?.kind!=="rules-batch")return;
      const collection=document.getElementById("rules-batch-collection");
      const field=document.getElementById("rules-batch-users");
      if(!collection||!field)return;
      const collectionID=Number(collection.value);
      const ids=[...new Set(field.value.trim().split(/[,，\s]+/).filter(Boolean).map(Number))];
      if(!Number.isSafeInteger(collectionID)||collectionID<=0||
        !ids.length||ids.length>100||ids.some(id=>!Number.isSafeInteger(id)||id<=0)){
        toast("请输入有效的地址簿编号以及最多 100 位用户编号",true);return;
      }
      const action=state.modal.action;
      const level=document.getElementById("rules-batch-level");
      const rule=action==="share"?Number(level?.value):0;
      if(action==="share"&&![1,2,3].includes(rule)){toast("共享权限无效",true);return;}
      if(action==="revoke"&&!window.confirm("确定撤销选中用户的地址簿共享吗？"))return;
      try{
        await request("/my/address_book_collection_rule/batch","POST",
          {collection_id:collectionID,target_user_ids:ids,action,rule});
        state.modal=null;toast(action==="share"?"地址簿共享已更新":"地址簿共享已撤销");
        await load();
      }catch(e){toast(e.message,true);}
      return;
    }
    if(a==="contact-batch-add"||a==="contact-batch-remove"){
      state.modal={kind:"contact-batch",action:a==="contact-batch-add"?"add":"remove"};
      render();return;
    }
    if(a==="contact-batch-submit"){
      if(state.modal?.kind!=="contact-batch")return;
      const field=document.getElementById("contact-batch-ids");
      if(!field)return;
      const ids=[...new Set(field.value.trim().split(/[,，\s]+/).filter(Boolean).map(Number))];
      if(!ids.length||ids.length>100||ids.some(id=>!Number.isSafeInteger(id)||id<=0)){
        toast("请输入 1 至 100 个有效的账户编号",true);return;
      }
      const action=state.modal.action;
      if(action==="remove"&&!window.confirm("确认撤销选中用户的设备共享吗？"))return;
      try{
        await request("/contact/batch","POST",{user_ids:ids,action});
        state.modal=null;toast(action==="add"?"联系人已批量添加":"联系人共享已批量撤销");
        await load();
      }catch(err){toast(err.message,true);}
      return;
    }
    if(a==="trash-batch-restore"||a==="trash-batch-purge"){
      state.modal={kind:"trash-batch",action:a==="trash-batch-purge"?"purge":"restore"};
      render();
      return;
    }
    if(a==="trash-batch-submit"){
      if(state.modal?.kind!=="trash-batch")return;
      const field=document.getElementById("trash-batch-ids");
      if(!field)return;
      const parts=field.value.trim().split(/[,，\s]+/).filter(Boolean);
      const ids=[...new Set(parts.map(Number))];
      if(!ids.length||ids.length>200||ids.some(x=>!Number.isSafeInteger(x)||x<=0)){
        toast("请输入 1 至 200 个有效的记录编号",true);return;
      }
      const purge=state.modal.action==="purge";
      if(purge&&!window.confirm("确认永久删除选中的 "+ids.length+" 条地址簿记录吗？"))return;
      try{
        await request(endpoint("trash")+"/"+(purge?"batchPurge":"batchRestore"),"POST",{row_ids:ids});
        state.modal=null;toast(purge?"已批量永久删除地址簿条目":"已批量恢复地址簿条目");
        await load();
      }catch(err){toast(err.message,true);}
      return;
    }
    if(a==="trash-restore"||a==="trash-purge"){
      const row=state.rows.find(item=>String(item.row_id)===String(el.dataset.id));
      if(!row)return;
      const purge=a==="trash-purge";
      if(purge&&!window.confirm("此操作会永久删除设备 "+row.id+" 的地址簿记录，确定继续吗？"))return;
      try{
        await request(endpoint("trash")+"/"+(purge?"purge":"restore"),"POST",{row_id:Number(row.row_id)});
        toast(purge?"地址簿条目已永久删除":"地址簿条目已恢复");
        await load();
      }catch(err){toast(err.message,true);}
      return;
    }
    if(a==="csv-import"||a==="csv-export"){
      state.modal={kind:"csv",operation:a==="csv-import"?"import":"export"};
      render();
      return;
    }
    if(a==="csv-submit"){await transferAddressBookCSV();return;}
    if(a==="email-change"&&state.user&&state.emailVerification?.mail_configured!==false){
      state.modal={kind:"email-change"};render();return;
    }
    if(a==="email-verification-setup"){
      const epoch=accountEpoch;
      try{
        await request("/mfa/email/setup","POST",{});
        if(epoch===accountEpoch)toast("确认链接已发送，请检查邮箱。");
      }catch(err){if(epoch===accountEpoch)toast(err.message,true);}
      return;
    }
    if(a==="email-address-confirm"){
      const m=state.modal,epoch=accountEpoch;
      if(!state.user||m?.kind!=="email-address-link"||el.disabled)return;
      el.disabled=true;
      try{
        const result=await request("/mfa/email/address/confirm","POST",{token:m.token});
        if(epoch!==accountEpoch||state.modal!==m)return;
        state.user={...state.user,email:result.email};
        state.emailVerification=await request("/mfa/email/status");
        if(epoch!==accountEpoch||state.modal!==m)return;
        state.modal=null;invalidateReferences();render();await load();
        if(epoch===accountEpoch)toast("邮箱已确认");
      }catch(err){if(epoch===accountEpoch&&state.modal===m){el.disabled=false;toast(err.message,true);}}
      return;
    }
    if(a==="email-verification-disable"){
      if(!window.confirm("关闭后将使用现有的密码登录方式。确认关闭邮箱验证吗？"))return;
      try{
        await request("/mfa/email/disable","POST",{});
        state.emailVerification=await request("/mfa/email/status");
        render();toast("邮箱登录验证已关闭");
      }catch(err){toast(err.message,true);}
      return;
    }
    if(a==="mfa-setup"){
      try{
        const setup=await request("/mfa/setup","POST",{});
        state.modal={kind:"mfa-setup",...setup};render();
      }catch(err){toast(err.message,true);}
      return;
    }
    if(a==="mfa-disable"||a==="mfa-regenerate"){
      state.modal={kind:"mfa-action",action:a==="mfa-disable"?"disable":"regenerate"};render();
      return;
    }
    if(a==="audit-note"){
      const record=state.rows.find(x=>String(x.id)===String(el.dataset.id));
      if(record){state.modal={kind:"audit-note",data:record};render();}
      return;
    }
    if(a==="audit-note-save"){
      const m=state.modal,epoch=accountEpoch;
      if(m?.kind!=="audit-note"||m.saving)return;
      const input=document.getElementById("audit-note-input");
      if(!input)return;
      const note=input.value,current=()=>epoch===accountEpoch&&state.modal===m;
      const controls=Array.from(document.getElementById("modal-overlay")?.querySelectorAll('[data-action="close-modal"],#audit-note-input')||[],control=>[control,control.disabled]);
      const updateSubmit=()=>{
        const button=document.querySelector('[data-action="audit-note-save"]');
        if(button){button.disabled=m.saving;button.textContent=m.saving?"正在保存…":"保存备注";}
      };
      m.saving=true;
      for(const [control] of controls)control.disabled=true;
      updateSubmit();
      try{
        await request("/audit_conn/note","POST",{id:Number(m.data.id),note});
        if(!current())return;
        state.modal=null;toast("连接备注已保存");await load();
      }catch(err){if(current())toast(err.message,true);}
      finally{
        m.saving=false;
        if(current()){
          for(const [control,disabled] of controls)control.disabled=disabled;
          updateSubmit();
        }
      }
      return;
    }
    if(a==="invitation-revoke"){
      const row=state.rows.find(x=>String(x.id)===String(el.dataset.id));
      if(!row||!window.confirm("确定撤销发送到 "+row.email+" 的邀请吗？"))return;
      try{await request("/invite/revoke","POST",{id:Number(row.id)});toast("邀请已撤销");await load();}
      catch(err){toast(err.message,true);}
      return;
    }
    if(a==="revoke-api-token"){
      const item=state.rows.find(x=>String(x.id)===String(el.dataset.id));
      if(!item||item.revoked_at||(item.owner_is_admin&&!state.isAdmin)||!canPageAction("apiTokens","delete")||!window.confirm("撤销后使用此令牌的自动部署将停止。确定撤销吗？"))return;
      try{await request("/api_token/delete","POST",{id:Number(item.id)});toast("管理令牌已撤销");await load();}
      catch(err){toast(err.message,true);}
      return;
    }
    if(a==="copy-api-token"){
      const field=document.getElementById("api-token-secret");
      if(!field)return;
      field.focus();field.select();
      try{
        if(window.navigator?.clipboard?.writeText){
          await window.navigator.clipboard.writeText(field.value);
          toast("已复制令牌");
        }else toast("已选择令牌文本，请手动复制","info");
      }catch{toast("已选择令牌文本，请手动复制","info");}
      return;
    }
    if(a==="transfer-device"){
      const device=state.rows.find(row=>String(rowIdentifier(row))===String(el.dataset.id));
      if(device){state.modal={kind:"transfer-device",device};render();}
      return;
    }
    if(a==="client-save"){
      await saveClientProfile(document.getElementById("client-profile-form"));
      return;
    }
    if(a==="client-new"){state.clientEditing=null;render();return;}
    if(a==="client-edit"){
      const profile=state.clientProfiles.find(item=>String(item.id)===String(el.dataset.id));
      if(profile){state.clientEditing={...profile};render();}
      return;
    }
    if(a==="client-delete"){
      const id=Number(el.dataset.id);
      if(!Number.isSafeInteger(id)||id<=0||!window.confirm("确定删除此配置吗？历史任务和安装包仍会保留。"))return;
      try{
        await request("/client_builder/profiles/delete","POST",{id});
        if(state.clientEditing?.id===id)state.clientEditing=null;
        toast("客户端配置已删除");await load();
      }catch(e){toast(e.message,true);}
      return;
    }
    if(a==='client-clear-file'){
      clientInstallerFile=null;
      const input=document.getElementById('client-local-file');
      if(input)input.value='';
      syncInstallerSource();return;
    }
    if(a==="client-build-local"){
      try{
        if(!clientInstallerFile)throw Error('请先选择本地 RustDesk 安装文件');
        const form=document.getElementById('client-profile-form');
        const settings=Object.fromEntries(new FormData(form));
        await saveLocalInstaller(clientInstallerFile,settings.platform,settings);
      }catch(error){toast(error.message,true);}
      return;
    }
    if(a==="client-build"){
      const profile_id=Number(el.dataset.id);
      if(!Number.isSafeInteger(profile_id)||profile_id<=0)return;
      if(clientInstallerFile){
        try{
          const profile=state.clientProfiles.find(item=>Number(item.id)===profile_id);
          if(!profile)throw Error('未找到所选配置');
          await saveLocalInstaller(clientInstallerFile,profile.platform,profile);
        }catch(error){toast(error.message,true);}
        return;
      }
      try{await request("/client_builder/tasks","POST",{profile_id});toast("安装包任务已创建");await load();}
      catch(e){toast(e.message,true);}
      return;
    }
    if(a==="client-retry"){
      if(clientInstallerFile)return;
      const id=Number(el.dataset.id);
      if(!Number.isSafeInteger(id)||id<=0)return;
      try{await request("/client_builder/tasks/retry","POST",{id});toast("任务已重新提交");await load();}
      catch(e){toast(e.message,true);}
      return;
    }
    if(a==="client-download"){
      const task=state.clientTasks.find(item=>String(item.id)===String(el.dataset.id));
      if(!task||task.status!=="ready")return;
      try{
        const reply=await fetch(API+"/client_builder/tasks/"+encodeURIComponent(task.id)+"/download",{
          headers:{"api-token":state.token,"Accept":"application/octet-stream"},
          cache:"no-store",credentials:"same-origin"
        });
        if(!reply.ok)throw Error("安装包下载失败，HTTP "+reply.status);
        const body=await reply.blob(),url=URL.createObjectURL(body);
        try{
          const link=document.createElement("a");
          link.href=url;link.download=task.filename;
          document.body.append(link);link.click();link.remove();
        }finally{URL.revokeObjectURL(url);}
        toast("安装程序已下载，请确认服务器地址后安装");
      }catch(e){toast(e.message,true);}
      return;
    }
    if(a==="notification-retry"){
      const id=Number(el.dataset.id);
      if(!Number.isSafeInteger(id)||id<=0)return;
      try{await request("/notification/retry","POST",{id});toast("已提交重新发送请求");await load();}
      catch(e){toast(e.message,true);}
      return;
    }
    if(a==="session-revoke"){
      const session=state.rows.find(item=>String(item.id)===String(el.dataset.id));
      if(!session)return;
      if(!window.confirm(session.current?"结束当前登录后，需要重新登录。确定继续吗？":"确定结束选中的登录会话吗？"))return;
      try{
        await request(state.page==="mysessions"?"/my/user_token/revoke":"/user_token/delete","POST",{id:Number(session.id)});
        if(session.current){await logout();return;}
        toast("登录会话已结束");await load();
      }catch(err){toast(err.message,true);}
      return;
    }
    if(a==="session-disconnect"){
      const deviceId=el.dataset.device, connId=Number(el.dataset.id);
      if(!deviceId||!connId)return;
      if(!window.confirm("确定请求结束设备 "+deviceId+" 的连接 "+connId+" 吗？"))return;
      try{
        await request(state.page==="myactiveSessions"?"/my/session/disconnect":"/session/disconnect","POST",{device_id:deviceId,conn_id:connId});
        toast("结束连接请求已提交，客户端下次发送心跳时会收到通知");
        await load();
      }catch(err){toast(err.message,true);}
      return;
    }
    if(a==="deployment-batch-approve"||a==="deployment-batch-revoke"){
      state.modal={kind:"deployment-batch",action:a==="deployment-batch-revoke"?"revoked":"approved"};
      render();return;
    }
    if(a==="deployment-batch-submit"){
      if(state.modal?.kind!=="deployment-batch")return;
      const field=document.getElementById("deployment-batch-ids");
      if(!field)return;
      const ids=[...new Set(field.value.trim().split(/[,，\s]+/).filter(Boolean).map(Number))];
      if(!ids.length||ids.length>200||ids.some(id=>!Number.isSafeInteger(id)||id<=0)){
        toast("请输入 1 至 200 个有效的设备部署记录编号",true);return;
      }
      const status=state.modal.action;
      if(status==="revoked"&&!window.confirm("确认批量撤销选中设备的登记许可吗？"))return;
      try{
        await request("/device_deployment/batchStatus","POST",{ids,status});
        state.modal=null;toast("设备部署状态已批量更新");await load();
      }catch(e){toast(e.message,true);}
      return;
    }
    if(a==="deployment-toggle"){
      const item=state.rows.find(x=>String(x.id)===String(el.dataset.id));
      if(!item)return;
      const status=item.status==="approved"?"revoked":"approved";
      const question=status==="revoked"?"撤销后该设备将无法在严格登记模式下重新登记。确认撤销吗？":"确定恢复该设备的登记许可吗？";
      if(!window.confirm(question))return;
      try{await request("/device_deployment/status","POST",{id:Number(item.id),status});toast("设备部署状态已更新");await load();}
      catch(err){toast(err.message,true);}
      return;
    }
    if(a==="webclient"){
      const tab=window.open("/webclient2/","_blank");
      if(tab)tab.opener=null;
      else toast("浏览器阻止了打开新标签页，请允许弹出窗口后重试。",true);
      return;
    }
    if(a==="devices-export"){
      const params=new URLSearchParams();
      if(state.query)params.set("search",state.query);
      const route="/peer/export"+(params.toString()?"?"+params:"");
      const epoch=accountEpoch,controller=new AbortController(),timer=setTimeout(()=>controller.abort(),120000);
      try{
        const reply=await fetch(API+route,{
          headers:{"api-token":state.token,"Accept":"text/csv"},
          cache:"no-store",credentials:"same-origin",signal:controller.signal
        });
        if(epoch!==accountEpoch)return;
        const data=await readCSVResponse(reply,"设备导出失败");
        if(epoch!==accountEpoch)return;
        downloadCSV(data,"rustdesk-devices.csv");
        toast("设备清单 CSV 已生成");
      }catch(error){
        if(epoch===accountEpoch)toast(error.name==="AbortError"?"设备导出超时，请重试":error.message,true);
      }finally{clearTimeout(timer);}
      return;
    }
    if(a==="log-date-clear"&&dateFilteredLogs.has(state.page)){
      const key=el.dataset.key||state.page;if(!logDateKeyInPage(key))return;
      state.logRanges[key]={};logDatePageReset(key);await load();return;
    }
    if(a==="audit-export"){
      state.modal={kind:"audit-export",kindName:el.dataset.id};render();return;
    }
    if(a==="audit-export-submit"){
      const m=state.modal,epoch=accountEpoch;
      if(m?.kind!=="audit-export"||m.saving)return;
      const filters={};
      for(const name of ["from_date","to_date","peer_id","from_peer","action","from_id"]){
        const value=document.getElementById("audit-filter-"+name)?.value?.trim();
        if(value)filters[name]=value;
      }
      clearAuditExportError();
      if(filters.from_date&&filters.to_date&&filters.from_date>filters.to_date){
        showAuditExportError("to_date","开始日期不能晚于结束日期");return;
      }
      if(filters.from_id && (!/^[0-9]{1,19}$/.test(filters.from_id) || /^0+$/.test(filters.from_id) ||
          (filters.from_id.length===19 && filters.from_id>"9223372036854775807"))){
        showAuditExportError("from_id","续页 ID 必须是有效的正整数记录编号");return;
      }
      const current=()=>epoch===accountEpoch&&state.modal===m;
      const controls=Array.from(document.getElementById("modal-overlay")?.querySelectorAll('[data-action="close-modal"],.drawer-body input,.drawer-body select,.drawer-body button')||[],control=>[control,control.disabled]);
      const updateSubmit=()=>{
        const button=document.querySelector('[data-action="audit-export-submit"]');
        if(button){button.disabled=m.saving;button.textContent=m.saving?"正在生成…":"下载 CSV";}
      };
      m.saving=true;
      for(const [control] of controls)control.disabled=true;
      updateSubmit();
      try{
        if(await exportAudit(m.kindName,filters,current)&&current()){
          state.modal=null;render();
        }
      }finally{
        m.saving=false;
        if(current()){
          for(const [control,disabled] of controls)control.disabled=disabled;
          updateSubmit();
        }
      }
      return;
    }
    if(a==="captcha"){await captcha();render();return;}
    if(a==="authorization-confirm"){await confirmAuthorization();return;}
    if(a==="authorization-cancel"){await confirmAuthorization(true);return;}
    if(a==="authorization-retry"){await loadAuthorization();return;}
    if(a==="authorization-switch"){if(!state.authorization?.busy)await logout();return;}
    if(a==="authorization-exit"){await exitAuthorization();return;}
    if(a==="authorization-close"){
      try{window.close();}catch{}
      if(state.authorization){state.authorization.closeBlocked=true;render();}
      return;
    }
    if(a==="oidc"){await oidc(el.dataset.id);return;}
    if(a==="oidc-retry"){state.ssoError="";await bootstrap();return;}
    if(a==="create"||a==="edit"){await openEditor(el.dataset.id,a);return;}
    if(a==="delete"){await deleteEntry(el.dataset.id);return;}
    if(a==="reset-user-mfa"){
      const member=state.rows.find(r=>String(r.id)===String(el.dataset.id))||(state.modal?.kind==="entity"&&state.modal.entityType==="user"&&String(state.modal.info?.id)===String(el.dataset.id)?state.modal.info:null);
      if(!member||!window.confirm("确认清除用户 "+member.username+" 的 TOTP 和邮箱登录验证吗？此操作将结束该用户现有的登录会话。"))return;
      try{
        await request("/user/mfa/reset","POST",{id:Number(member.id)});
        state.modal=null;toast("用户双重认证已清除，现有登录会话已结束");
        await load();
      }catch(err){toast(err.message,true);}
      return;
    }
    if(a==="reset-password"){
      const user=state.rows.find(r=>String(r.id)===String(el.dataset.id))||(state.modal?.kind==="entity"&&state.modal.entityType==="user"&&String(state.modal.info?.id)===String(el.dataset.id)?state.modal.info:null);
      if(user){state.modal={kind:"reset-password",user,previous:state.modal,savedView:saveCurrentView()};render();}
      return;
    }
    if(a==="members"||a==="anchors"||a==="group-administrators"){await groupMembers(el.dataset.id,a==="anchors",a==="group-administrators");return;}
    if(a==="group-roles-save"){await saveGroupRoles();return;}
    if(a==="group-roster-clear"){
      const m=state.modal;
      if(!m?.paged||m.readOnly||m.loading||m.saving||!["members","anchors"].includes(m.kind))return;
      m.selected.clear();
      for(const input of root.querySelectorAll?.('#member-choices input[name="selected"]')||[])input.checked=false;
      const count=document.getElementById("group-roster-selection-count");
      if(count)count.textContent="已选择 0 名用户（包含其他页面）";
      return;
    }
    if(a==="group-roster-search"||a==="group-roster-page"){
      const m=state.modal;
      if(!m?.paged)return;
      const keyword=a==="group-roster-search"?String(document.getElementById("group-roster-keyword")?.value||"").trim():m.keyword;
      const page=a==="group-roster-search"?1:Number(el.dataset.page);
      if(Number.isSafeInteger(page)&&page>=1)await loadLargeGroupRoster(m,page,keyword);
      return;
    }
    if(a==="lookup-user"){
      const m=state.modal,field=document.getElementById("lookup-username");
      if(!m?.personal||!field)return;
      const username=field.value.trim();
      if(username.length<2){toast("请输入完整的用户名",true);return;}
      try{
        const selected=document.querySelectorAll('#member-choices input[name="selected"]:checked');
        m.selected=new Set([...selected].map(x=>Number(x.value)));
        const found=await request("/my/group/user/lookup?username="+encodeURIComponent(username));
        if(!m.users.some(x=>Number(x.id)===Number(found.id)))m.users.push(found);
        m.selected.add(Number(found.id));
        toast("已选中成员："+found.username);
        render();
      }catch(e){toast(e.message,true);}
      return;
    }
    if(a.startsWith("member-")){await submitMembers(a.replace("member-",""));return;}
    if(a==="contact-delete"){
      if(!window.confirm("撤销对该联系人的设备共享吗？"))return;
      try{await request("/contact/delete","POST",{user_id:Number(el.dataset.id)});toast("已撤销共享");await load();}catch(e){toast(e.message,true);}return;
    }
    if(a==="contact-devices"){
      clearTimeout(debounce);state.page="shared";state.query="";state.pageNo=1;
      state.sourceType="contact";state.sourceId=el.dataset.id;state.mobile=false;state.modal=null;
      pushViewHash("#/shared");render();await load();return;
    }
    if(a==="page-index") {
      const next=Number(el.dataset.page),scope=el.dataset.scope;
      const total=scope==="profiles"?state.clientProfilesTotal:scope==="tasks"?state.clientTasksTotal:scope==="server"?(state.serverResults[state.commandSelected]?.rows?.length||0):state.total;
      const current=scope==="profiles"?state.clientProfilePageNo:scope==="tasks"?state.clientTaskPageNo:scope==="server"?state.serverResultPage:state.pageNo;
      const max=Math.max(1,Math.ceil(total/state.pageSize));
      if(!Number.isSafeInteger(next)||next<1||next>max||next===current)return;
      if(scope==="profiles")state.clientProfilePageNo=next;
      else if(scope==="tasks")state.clientTaskPageNo=next;
      else if(scope==="server"){state.serverResultPage=next;render();return;}
      else state.pageNo=next;
      await load();return;
    }
  });
  async function saveClientProfile(f){
    if(!f||!f.reportValidity())return;
    const values=new FormData(f),form={};
    for(const name of ["name","platform","version","host","public_key","api_server","relay_server"]){
      form[name]=String(values.get(name)||"").trim();
    }
    const id=Number(values.get("id"));
    if(Number.isSafeInteger(id)&&id>0)form.id=id;
    try{
      await request("/client_builder/profiles","POST",form);
      state.clientEditing=null;
      toast("客户端配置已保存");
      await load();
    }catch(e){toast(e.message,true);}
  }
  const pendingForms=new Set();
  document.addEventListener("submit",async event=>{
    const f=event.target;
    const formID=f.getAttribute("id");
    if(formID==="log-date-form"||f.dataset?.logDateForm==="true"){
      event.preventDefault();
      const key=f.dataset?.logKey||state.page;
      if(!dateFilteredLogs.has(key)||!logDateKeyInPage(key))return;
      const from_date=f.elements.from_date.value,to_date=f.elements.to_date.value;
      if(from_date&&to_date&&from_date>to_date){toast("开始日期不能晚于结束日期",true);f.elements.to_date.focus?.();return;}
      state.logRanges[key]={from_date,to_date};logDatePageReset(key);await load();return;
    }
    if(!["passkey-rename-form","login-form","register-account-form","account-profile-form","edit-form","contact-form","command-form","password-form","notification-form","client-profile-form","push-channel-form","push-stream-key-form","device-transfer-form","reset-password-form","retention-form","mail-settings-form","mail-test-form","forgot-password-form","public-password-reset-form","accept-invitation-form","mfa-login-form","mfa-activate-form","mfa-confirm-form","email-change-form"].includes(formID))return;
    event.preventDefault();
    const submission=accountEpoch+":"+formID;if(pendingForms.has(submission))return;pendingForms.add(submission);
    const submitter=event.submitter;if(submitter)submitter.disabled=true;
    try{
    if(formID==="passkey-rename-form"){
      const id=state.passkeyRename,epoch=accountEpoch;
      if(!id)return;
      const name=String(f.elements.name.value||"").trim();
      if(!name||[...name].length>80){toast("通行密钥名称须在 1 至 80 个字符之间",true);return;}
      try{
        const result=await request("/passkey/rename","POST",{id,name});
        if(epoch!==accountEpoch)return;
        state.passkeys=state.passkeys.map(item=>Number(item.id)===id?{...item,name:result.name}:item);
        if(state.passkeyRename===id)closePasskeyRename();else render();
        toast("通行密钥名称已更新");
      }catch(err){if(epoch===accountEpoch)toast(passkeyMessage(err),true);}
      return;
    }
    if(formID==="mfa-login-form"){
      const pending=state.modal;
      if(pending?.kind!=="mfa-login")return;
      try{
        const result=await request("/login","POST",{
          username:pending.username,
          type:pending.method==="email_check"?"email_code":"tfa_code",
          secret:pending.secret,tfaCode:f.elements.code.value.trim(),
          verificationCode:f.elements.code.value.trim(),platform:"web"
        });
        if(state.modal!==pending)return;
        if(!result?.token)throw Error("登录未返回访问令牌");
        state.modal=null;setAccountToken(result.token);
        saveConsoleToken(result.token);
        state.user=result;state.isAdmin=Array.isArray(result.route_names)&&result.route_names.includes("*");
        if(await resumeAuthorization())return;
        if(returnToWebClient())return;
        state.page="overview";location.hash="#/overview";render();await load();
        toast("登录成功");
      }catch(err){toast(err.message,true);}
      return;
    }
    if(formID==="email-change-form"){
      const m=state.modal,epoch=accountEpoch;
      if(m?.kind!=="email-change"||!state.user)return;
      const email=f.elements.email.value.trim();
      try{
        const result=await request("/mfa/email/change/begin","POST",{email,current_password:f.elements.current_password?.value||""});
        if(epoch!==accountEpoch||state.modal!==m)return;
        if(!result?.sent)throw Error("邮箱确认邮件未发送");
        state.modal=null;render();toast("确认链接已发送，请检查邮箱。");
      }catch(err){if(epoch===accountEpoch&&state.modal===m)toast(err.message,true);}
      return;
    }
    if(formID==="mfa-activate-form"){
      try{
        const result=await request("/mfa/enable","POST",{code:f.elements.code.value.trim()});
        if(!Array.isArray(result?.recovery_codes))throw Error("恢复码生成失败");
        state.mfa=await request("/mfa/status");
        state.modal={kind:"mfa-codes",codes:result.recovery_codes};
        render();
      }catch(err){toast(err.message,true);}
      return;
    }
    if(formID==="mfa-confirm-form"){
      const action=state.modal?.action;
      if(!["disable","regenerate"].includes(action))return;
      try{
        const result=await request(action==="disable"?"/mfa/disable":"/mfa/recovery/regenerate",
          "POST",{code:f.elements.code.value.trim()});
        state.mfa=await request("/mfa/status");
        state.modal=action==="regenerate"?{kind:"mfa-codes",codes:result.recovery_codes}:null;
        render();
        if(action==="disable")toast("双重认证已解除");
      }catch(err){toast(err.message,true);}
      return;
    }
    if(formID==="account-profile-form"){
      if(state.modal?.kind!=="account-profile"||!state.user)return;
      const epoch=accountEpoch;
      try{
        const result=await request("/user/profile","POST",{username:f.elements.username.value.trim(),nickname:f.elements.nickname.value.trim()});
        if(epoch!==accountEpoch)return;
        if(!result?.username||result.profile_completion_required)throw Error("请设置有效的用户名");
        state.user={...state.user,...result,token:state.token};
        state.modal=null;invalidateReferences();avatarDirectory?.clear();
        if(await resumeAuthorization())return;
        if(returnToWebClient())return;
        render();await load();toast("个人资料已保存");
      }catch(err){if(epoch===accountEpoch)toast(err.message,true);}
      return;
    }
    if(formID==="register-account-form"){
      if(state.modal?.kind!=="register-account"||state.token)return;
      const password=f.elements.password.value;
      if(password!==f.elements.confirm_password.value){toast("两次输入的密码不一致",true);return;}
      const epoch=accountEpoch;
      try{
        const result=await request("/user/register","POST",{username:f.elements.username.value.trim(),nickname:f.elements.nickname.value.trim(),email:f.elements.email.value.trim(),password,confirm_password:password});
        if(epoch!==accountEpoch)return;
        if(!result?.token)throw Error("账户已创建，请登录");
        setAccountToken(result.token);saveConsoleToken(result.token);state.user=result;
        state.isAdmin=Array.isArray(result.route_names)&&result.route_names.includes("*");
        if(await resumeAuthorization())return;
        if(returnToWebClient())return;
        state.page="overview";location.hash="#/overview";render();await load();toast("注册成功");
      }catch(err){if(epoch===accountEpoch)toast(err.message,true);}
      return;
    }
    if(formID==="accept-invitation-form"){
      const password=f.elements.password.value;
      if(password!==f.elements.confirm_password.value){
        toast("两次输入的密码不一致",true);return;
      }
      try{
        await request("/invite/accept","POST",{
          token:state.modal?.token,
          username:f.elements.username.value.trim(),
          nickname:f.elements.nickname.value.trim(),
          password
        });
        state.modal=null;location.hash="#/overview";render();
        toast("账户已创建，请使用新账户登录");
      }catch(err){toast(err.message,true);}
      return;
    }
    if(formID==="forgot-password-form"){
      try{
        await request("/password/forgot","POST",{email:f.elements.email.value.trim()});
        state.modal=null;render();
        toast("如果邮箱已登记，将收到密码恢复邮件");
      }catch(err){toast(err.message,true);}
      return;
    }
    if(formID==="public-password-reset-form"){
      const password=f.elements.password.value;
      if(password!==f.elements.confirm_password.value){
        toast("两次输入的新密码不一致",true);return;
      }
      try{
        await request("/password/reset","POST",{token:state.modal?.token,password});
        state.modal=null;
        location.hash="#/overview";
        render();
        toast("密码已更新，请使用新密码登录");
      }catch(err){toast(err.message,true);}
      return;
    }
    if(formID==="mail-settings-form"){
      const values=Object.fromEntries(new FormData(f).entries());
      values.enabled=f.elements.enabled.checked;
      values.clear_password=f.elements.clear_password.checked;
      values.port=Number(values.port);
      try{state.mail=await request("/mail/settings","POST",values);toast("邮件设置已保存");render();}
      catch(err){toast(err.message,true);}
      return;
    }
    if(formID==="mail-test-form"){
      try{await request("/mail/test","POST",{to:f.elements.to.value.trim()});toast("测试邮件已发送");}
      catch(err){toast(err.message,true);}
      return;
    }
    if(formID==="retention-form"){
      const values=Object.fromEntries(new FormData(f).entries());
      for(const key of Object.keys(values))values[key]=Number(values[key]);
      try{state.retention=await request("/audit/retention","POST",values);toast("日志保留设置已保存");render();}
      catch(err){toast(err.message,true);}
      return;
    }
    if(formID==="login-form")await handleLogin(f);
    if(formID==="client-profile-form"){await saveClientProfile(f);return;}
    if(formID==="notification-form"){
      const events=[...f.querySelectorAll('input[name="event"]:checked')].map(x=>x.value);
      try{
        await request("/notification/settings","POST",{
          enabled:f.elements.enabled.checked,
          recipients:f.elements.recipients.value.trim(),
          events:events.join(",")
        });
        toast("邮件通知设置已保存");await load();
      }catch(e){toast(e.message,true);}
      return;
    }
    if(formID==="edit-form")await saveEditor(f);
    if(formID==="device-transfer-form"){
      if(state.modal?.kind!=="transfer-device")return;
      const rowID=Number(state.modal.device.row_id),userID=Number(f.elements.user_id.value);
      if(!Number.isSafeInteger(rowID)||rowID<=0){toast("无法确定要转移的设备",true);return;}
      if(!Number.isSafeInteger(userID)||userID<=0){toast("请先选择新的设备所有者",true);return;}
      if(userID===Number(state.modal.device.user_id)){toast("请选择与当前所有者不同的用户",true);return;}
      try{
        await request("/peer/transfer","POST",{row_id:rowID,user_id:userID});
        state.modal=null;toast("设备所有者已更新");await load();
      }catch(e){toast(e.message,true);}
      return;
    }
    if(formID==="reset-password-form"){
      const id=state.modal?.user.id, password=f.elements.password.value;
      if(!id||password.length<8)return;
      try{
        await request("/user/changePwd","POST",{id,password});
        state.modal=null;toast("用户密码已更新");await load();
      }catch(e){toast(e.message,true);}
    }
    if(formID==="contact-form"){
      const picker=f.querySelector(".entity-picker"),username=picker?.dataset.username||"";
      if(!username){toast("请先搜索并选择要添加的用户",true);return;}
      try{await request("/contact/add","POST",{username});toast("已向联系人开放您的设备");await load();}catch(e){toast(e.message,true);}
    }
    if(formID==="command-form")await submitServerForm(f);
    if(formID==="push-stream-key-form"){
      const data=new FormData(f);
      const name=String(data.get("name")||"").trim();
      const days=Number(data.get("expires_in_days")||0);
      try{
        const result=await request("/push/stream-keys","POST",{name,expires_in_days:days});
        state.pushStreamSecret=String(result.token||"");
        toast("已生成 SSE 订阅密钥，请复制保存");
        await load();
      }catch(err){toast(err.message,true);}
      return;
    }
    if(formID==="push-channel-form"){
      const input=new FormData(f);
      const kind=String(f.elements.kind.value);
      const values={
        id:Number(input.get("id"))||0,
        kind,name:String(input.get("name")||"").trim(),
        enabled:f.elements.enabled.checked,
        events:[...f.querySelectorAll('input[name="event"]:checked')].map(item=>item.value),
        base_url:kind==="messagepusher"?String(input.get("mp_base_url")||""):
          kind==="serverchan"?String(input.get("sc_base_url")||""):
          kind==="webhook"?String(input.get("wh_base_url")||""):"",
        api_key:kind==="messagepusher"?String(input.get("mp_api_key")||""):
          kind==="serverchan"?String(input.get("sc_api_key")||""):
          kind==="webhook"?String(input.get("wh_api_key")||""):"",
        smtp_host:String(input.get("smtp_host")||""),
        smtp_port:Number(input.get("smtp_port")||587),
        smtp_security:String(input.get("smtp_security")||"starttls"),
        smtp_username:String(input.get("smtp_username")||""),
        smtp_password:String(input.get("smtp_password")||""),
        smtp_from:String(input.get("smtp_from")||""),
        smtp_to:String(input.get("smtp_to")||"")
      };
      try{
        await request("/push/channels","POST",values);
        state.pushEditing=null;toast("推送渠道已保存");await load();
      }catch(err){toast(err.message,true);}
      return;
    }
    if(formID==="password-form"){
      try{
        await request("/user/changeCurPwd","POST",Object.fromEntries(new FormData(f).entries()));
        toast("密码已修改，请重新登录");await logout();
      }catch(e){toast(e.message,true);}
    }
    }finally{pendingForms.delete(submission);if(submitter)submitter.disabled=false;}
  });
  function handleTableSearch(input,composing=false){
    state.query=input.value;clearTimeout(debounce);
    const p=pages[activeKey()];
    if(state.page==="shared"||p.search){
      const page=activeKey(),epoch=accountEpoch;
      seq++;state.pageNo=1;
      if(!composing)debounce=setTimeout(()=>{if(page===activeKey()&&epoch===accountEpoch)load();},350);
    }else if(!composing){
      const start=input.selectionStart,end=input.selectionEnd,value=input.value;
      render();
      const restored=document.getElementById("table-search");
      if(restored){restored.focus();restored.value=value;if(start!=null)restored.setSelectionRange(start,end);}
    }
  }
  document.addEventListener("compositionend",event=>{
    if(event.target.id==="device-group-query")deviceGroupManager?.handleInput(event.target);
    else if(event.target.id==="table-search")handleTableSearch(event.target);
    else if(event.target.classList.contains("picker-query"))schedulePickerSearch(event.target);
  });
  document.addEventListener("input",event=>{
    if(event.target.id==="passkey-name"){state.passkeyDraft=event.target.value;return;}
    if(event.target.id==="passkey-rename-name"){state.passkeyRenameDraft=event.target.value;return;}
    const el=event.target;
    if(state.modal?.kind==="audit-export"){
      const invalid=document.querySelector('.drawer [aria-describedby="audit-export-error"]');
      if(el===invalid||(el.id==="audit-filter-from_date"&&invalid?.id==="audit-filter-to_date"))
        clearAuditExportError();
    }
    if(deviceGroupManager?.handleInput(el,event.isComposing))return;
    if(el.classList.contains("picker-query")&&schedulePickerSearch(el,event.isComposing))return;
    if(el.id==="settings-search"){state.settingsSearch=el.value;
      document.querySelectorAll("[data-setting-item]").forEach(node=>{
        const item=state.settings?.items?.find(x=>x.key===node.dataset.settingItem);
        const text=[item?.key,item?.name,item?.description,item?.environment].join(" ").toLowerCase();
        node.hidden=!text.includes(el.value.toLowerCase());
      });
    }
    if(el.id==="table-search"){handleTableSearch(el,event.isComposing);return;}
    if(el.id==="user-filter"){
      const q=el.value.toLowerCase();
      document.querySelectorAll("#member-choices .status-row").forEach(row=>{row.style.display=row.textContent.toLowerCase().includes(q)?"":"none";});
    }
  });
  document.addEventListener("change",async event=>{
    const el=event.target;
    if(el.id==="passkey-sort"){
      state.passkeySort=["oldest","unused"].includes(el.value)?el.value:"recent";
      render();document.getElementById("passkey-sort")?.focus?.();return;
    }
    if(el.id==='client-local-file'){
      clientInstallerFile=el.files?.[0]||null;syncInstallerSource();return;
    }
    if(el.matches('#member-choices select[name="group-role"]')&&state.modal?.kind==="group-administrators"){
      const m=state.modal,id=Number(el.dataset.userId),role=Number(el.value);
      m.roles.set(id,role);
      if(m.paged){
        const user=m.users.find(row=>Number(row.id)===id);
        if(user&&role===rosterRole(m.group,user))m.roleChanges.delete(id);
        else if(user)m.roleChanges.set(id,role);
      }
      return;
    }
    if(el.matches('#member-choices input[name="selected"]') && ["members","anchors"].includes(state.modal?.kind)){
      const id=Number(el.value);
      if(el.checked)state.modal.selected.add(id);
      else state.modal.selected.delete(id);
      if(state.modal.paged){
        const count=document.getElementById("group-roster-selection-count");
        if(count)count.textContent="已选择 "+state.modal.selected.size+" 名用户（包含其他页面）";
      }
      return;
    }
    if(deviceGroupManager?.handleChange(el))return;
    if(["type","source_type","target_type","scope_type"].includes(el.name)&&el.closest("#edit-form")){
      const form=el.closest("#edit-form");
      form.querySelectorAll('.entity-picker[data-picker-dep="'+el.name+'"]').forEach(picker=>{
        const current=Object.fromEntries(new FormData(form));
        const kind=lookupKind(picker.dataset.pickerField,current);
        const field=picker.dataset.pickerField,id=picker.querySelector(".picker-id").id;
        picker.outerHTML=pickerField(field,"",false,current,id);
      });
    }
    if(el.classList.contains("pager-size")){
      const size=Number(el.value);
      if(![20,50,100].includes(size)||size===state.pageSize)return;
      state.pageSize=size;localStorage.setItem("rustdesk.console.page-size",String(size));
      state.pageNo=1;state.clientProfilePageNo=1;state.clientTaskPageNo=1;state.serverResultPage=1;
      if(state.page==="server"){render();return;}
      await load();return;
    }
    if(el.id==="table-sort-column"){state.sort[activeKey()]={key:el.value,dir:1};state.pageNo=1;await load();return;}
    if(el.id==="mobile-sort-column"){
      state.sort[activeKey()]={key:el.value,dir:1};
      state.pageNo=1;await load();return;
    }
    if(el.id==="settings-category"){state.settingsCategory=el.value;render();return;}
    if(el.id==="push-kind"){
      document.querySelectorAll("[data-push-kind]").forEach(item=>{
        item.hidden=item.dataset.pushKind!==el.value;
      });
    }
    if(el.id==="shared-source-type"){state.sourceType=el.value;state.sourceId="0";state.pageNo=1;await load();}
    if(el.id==="shared-source-id"){if(el.value==="0"){state.sourceId="0";}else{const parts=el.value.split(":");state.sourceType=parts[0];state.sourceId=parts[1];}state.pageNo=1;await load();}
  });
  async function receiveLoginFromOtherTab(){
    const token=localStorage.getItem(consoleTokenKey)||"";
    if(!token||token===state.token)return;
    setAccountToken(token);
    sessionStorage.removeItem("rustdesk.console.oidc");
    const epoch=accountEpoch;
    try{await bootstrap();}
    catch(error){if(epoch===accountEpoch){state.ssoError="无法恢复登录会话："+error.message;render();}}
  }
  window.addEventListener("storage",event=>{
    if(event.key!==consoleTokenKey)return;
    if(!event.newValue){
      setAccountToken("");
      sessionStorage.removeItem(consoleTokenKey);render();
      const epoch=accountEpoch;getOptions().then(()=>{if(epoch===accountEpoch)render();});
      return;
    }
    receiveLoginFromOtherTab();
  });
  window.addEventListener("focus",receiveLoginFromOtherTab);
  window.addEventListener("pageshow",receiveLoginFromOtherTab);
  window.addEventListener("hashchange",()=>{
    const hash=location.hash||"";
    if(captureEmailAddressLink(hash)){render();return;}
    for(const [prefix,kind] of [["#/password-reset?","public-reset-password"],["#/invite?","accept-invitation"]]){
      if(!hash.startsWith(prefix))continue;
      const token=new URLSearchParams(hash.slice(hash.indexOf("?")+1)).get("token");
      if(token){
        setAccountToken("");clearConsoleToken();
        state.modal={kind,token};render();
      }
      return;
    }
    if(hash.startsWith("#/oauth/")){
      captureAuthorization(hash);render();
      if(state.user)loadAuthorization();
      return;
    }
    if(state.authorization){
      state.authorization=null;sessionStorage.removeItem(authorizationStorageKey);
      render();
    }
    if(!state.user)return;
    const viewName=hash.replace(/^#\/?/,"").split("?")[0];
    const params=new URLSearchParams(hash.split("?")[1]||"");
    const type=params.get("entity"),id=params.get("value");
    if(available(viewName)&&(state.page!==viewName||state.query!==(params.get("search")||""))){
      clearTimeout(debounce);
      if(state.page==="server"&&viewName!=="server")resetServerQuery();
      if(viewName==="settings")resetSettingsLogTraversal();
      state.page=viewName;
      state.pageNo=1;
      state.query=params.get("search")||"";
      state.sourceType="all";
      state.sourceId="0";
      state.mobile=false;
      state.modal=null;
      state.error="";
      if(viewName==="addressbooks")state.bookTab="entries";
      render();
      load().then(()=>{
        if(state.page===viewName&&location.hash===hash&&["device","user"].includes(type)&&id)openEntityDetail(type,id,id);
      });
      return;
    }
    if(["device","user"].includes(type)&&id&&
      !(state.modal?.kind==="entity"&&state.modal.entityType===type&&state.modal.entityId===id)){
      openEntityDetail(type,id,id);
    }
  });
  bootstrap().catch(e=>{toast(e.message,true);render();});
})();
