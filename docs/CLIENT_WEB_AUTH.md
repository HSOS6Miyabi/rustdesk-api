# 客户端网页授权

RustDesk 客户端在登录窗口选择 WebAuth 后，会通过 `POST /api/oidc/auth` 创建有效期为五分钟的授权请求，再打开 `/_admin/#/oauth/<code>`。

浏览器中已有登录会话时，页面显示当前账户、设备名称、设备 ID 和操作系统，用户确认后执行授权。浏览器尚未登录时，页面会保留授权请求；使用密码、双重认证、Passkey 或单点登录完成身份验证后，继续显示设备授权页面。切换账户时同样保留原来的请求。

## 授权流程

控制台通过 `GET /api/admin/oauth/info` 读取待授权设备的信息，通过 `POST /api/admin/oauth/confirm` 确认授权。用户选择取消时，控制台通过 `POST /api/admin/oauth/cancel` 删除待处理请求。

RustDesk 客户端通过 `GET /api/oidc/auth-query` 查询授权结果。WebAuth 查询必须携带创建请求时的设备 ID 和 UUID。授权成功后，服务端为该客户端建立独立会话，并删除已使用的请求。浏览器的登录令牌继续用于控制台，不会作为客户端令牌返回。授权请求的确认、取消与消费均检查缓存版本；使用 Redis 时，这些操作在 Redis 中原子执行。内存和文件缓存适用于单个 API 进程。关闭 `app.web-sso` 后，服务端拒绝新的 WebAuth 请求及未完成的授权。

单点登录的浏览器回调使用独立的授权状态。回调中的返回地址经过服务端检查，仅接受本站 WebClient2 页面或有效的客户端授权页面。客户端请求标识保留在 URL 片段中。单点登录在另一个标签页完成时，原页面也可以通过共享的浏览器登录会话继续授权。

当身份认证服务关闭自动注册时，用户进入 `/_admin/#/oauth/bind/<code>`，登录现有账户并确认关联身份，然后继续原来的登录请求。

OIDC 登录校验 ID Token 的签名、发行者、受众、有效期和 nonce，并核对 UserInfo 的 subject。自动注册仅采用身份提供商已验证的邮箱进行账户匹配。账户创建与第三方身份关联在同一数据库事务中完成。

## 页面与维护

授权成功、授权失败和账户关联结果共用 `resources/templates/oauth_result.html`。页面使用本地样式、SVG 图标和脚本，提示文字沿用服务端语言设置。关闭页面后应返回 RustDesk；浏览器不支持脚本关闭标签页时，页面会提示用户手动关闭。

新增的提示文字包含英语、简体中文、繁体中文、西班牙语、法语、韩语和俄语。授权确认页面沿用控制台的中文界面及明暗主题。

## 自动测试

```sh
go test ./... -count=1
node --test resources/admin/app.test.cjs
RUSTDESK_OAUTH_RENDER_DIR="$PWD/oauth-test-results" \
  go test ./http/controller/api -run TestOAuthResultPages -count=1
RUSTDESK_OAUTH_RENDER_DIR="$PWD/oauth-test-results" \
  node --test resources/admin/webauth.e2e.cjs
```

浏览器测试使用 Playwright。测试包括密码和双重认证登录、Passkey 交互、单点登录返回、设备授权确认与取消、请求失效、重复提交、账户关联，以及桌面、平板和手机的明暗主题页面。Go 测试通过真实 HTTP 处理器和数据库检查客户端令牌、设备归属、请求有效期和重复使用限制。
