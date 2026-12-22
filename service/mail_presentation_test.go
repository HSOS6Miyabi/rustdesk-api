package service

import (
	"html"
	"mime"
	"net/mail"
	"strings"
	"testing"
	"time"

	"github.com/lejianwen/rustdesk-api/v2/internal/mailtest"
)

func TestOutboundMailAlternatives(t *testing.T) {
	const link = "https://console.example.test/_admin/#/invite?token=synthetic-example"
	const body = "首行的中文内容\n\n" + link + "\n尾行\n"
	tests := []struct {
		name                    string
		presentation            mailPresentation
		heading, detail, action string
	}{
		{"enroll", emailCodePresentation("enroll", "314159", 10), "验证你的邮箱", "314159", ""},
		{"login", emailCodePresentation("login", "314159", 10), "确认你的登录", "314159", ""},
		{"change", emailCodePresentation("change", "314159", 10), "确认你的新邮箱", "314159", ""},
		{"address confirm", mailPresentation{Category: "账户安全", Heading: "确认邮箱", Intro: "请在 24 小时内使用原账户确认此操作。", ActionLabel: "确认邮箱", ActionURL: strings.Replace(link, "invite", "email-address", 1), Note: "如果不是你发起的，请忽略。"}, "确认邮箱", "24 小时", "确认邮箱"},
		{"reset", passwordResetPresentation(strings.Replace(link, "invite", "password-reset", 1), 15), "重设你的密码", "15 分钟", "重设密码"},
		{"invite", invitationPresentation(link, 2), "加入你的 RustDesk 团队", "2 天", "接受邀请"},
		{"admin notice", noticePresentation("管理员通知", "部署审批", "第一行\n第二行\n\n> 剩余信息"), "部署审批", "第一行<br>第二行", ""},
		{"personal notice", noticePresentation("个人通知", "设备状态", "主机 A\n状态：离线"), "设备状态", "状态：离线", ""},
		{"channel test", noticePresentation("渠道测试", "测试通知", "渠道：本地测试"), "测试通知", "渠道：本地测试", ""},
		{"system test", mailPresentation{Category: "系统邮件", Heading: "邮件服务测试", Intro: "RustDesk API 邮件服务已配置完成。"}, "邮件服务测试", "配置完成", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			const brand = "测试团队 <研发> & 维护"
			from := (&mail.Address{Name: brand, Address: "sender@example.test"}).String()
			wire, err := composeOutboundMail(from, "recipient@example.test", "原有主题", body, brand, tt.presentation, time.Unix(0, 0).UTC())
			if err != nil {
				t.Fatal(err)
			}
			v := mailtest.Read(t, string(wire))
			parsed, err := v.Header.AddressList("From")
			if err != nil || len(parsed) != 1 || parsed[0].Name != brand {
				t.Fatalf("configured sender name was not preserved: %v", err)
			}
			if normalizeMailNewlines(v.Plain) != body || v.Subject != "原有主题" {
				t.Fatal("plain alternative or subject changed")
			}
			for _, want := range []string{tt.heading, tt.detail, html.EscapeString(brand), `lang="zh-CN"`, `meta name="viewport"`, `role="presentation"`, `meta name="color-scheme" content="light dark"`, `@media (prefers-color-scheme: dark)`, `bgcolor="#ffffff"`} {
				if !strings.Contains(v.HTML, want) {
					t.Fatalf("HTML did not include %q", want)
				}
			}
			for _, unexpected := range []string{"<script", "<img", "<iframe", "src=", "url("} {
				if strings.Contains(v.HTML, unexpected) {
					t.Fatalf("unexpected external content %q", unexpected)
				}
			}
			if tt.action != "" {
				if !strings.Contains(v.HTML, `href="`+tt.presentation.ActionURL+`"`) || !strings.Contains(v.HTML, tt.action) ||
					strings.Count(v.HTML, tt.presentation.ActionURL) != 2 {
					t.Fatal("button and copyable fallback must use the exact existing destination")
				}
			} else if strings.Contains(v.HTML, `href="`) {
				t.Fatal("no link expected for this message")
			}
			for _, line := range strings.Split(string(wire), "\r\n") {
				if len(line) > 998 {
					t.Fatal("overlong SMTP wire line")
				}
			}
		})
	}
}

func TestOutboundMailTreatsDynamicValuesAsText(t *testing.T) {
	const literal = `模拟提示 <测试项> & "引用" '同事'`
	p := noticePresentation(literal, literal, literal+"\nhttps://preview.example.test/")
	b, err := p.html(literal)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(b); strings.Contains(got, literal) || !strings.Contains(got, html.EscapeString(literal)) || strings.Contains(got, `href="`) {
		t.Fatal("dynamic labels must be escaped, and plain event URLs must not become links")
	}
	p = invitationPresentation("ftp://console.example.test/", 2)
	b, err = p.html("")
	if err != nil || strings.Contains(string(b), `href="`) {
		t.Fatal("unsupported configured scheme became a link")
	}
	// Confirm MIME retains a long URL as a single logical line even though the
	// SMTP transfer encoding folds it into several physical lines.
	link := "https://console.example.test/very-long/" + strings.Repeat("a", 520) + "/_admin/#/invite?token=synthetic"
	wire, err := composeOutboundMail("sender@example.test", "receiver@example.test", "邀请", link, "", invitationPresentation(link, 2), time.Unix(0, 0))
	if err != nil {
		t.Fatal(err)
	}
	m := mailtest.Read(t, string(wire))
	if m.Plain != link || !strings.Contains(m.HTML, `href="`+link+`"`) {
		t.Fatal("MIME failed to preserve a long invitation address")
	}
	media, _, _ := mime.ParseMediaType(m.Header.Get("Content-Type"))
	if media != "multipart/alternative" {
		t.Fatalf("wrong MIME type: %s", media)
	}
}

func TestAdminNoticeOnlyRemovesQueueHeading(t *testing.T) {
 cases:=[]struct{body string;n int}{
 {"Title\n\nDescription",1},{"Title\r\n\r\nDescription",1},{"Title",1},
 {"Title\nSecond line\n\nDescription",2},{"Other\n\nDescription",2},{"Title revised\n\nDescription",2},
 }
 for _,c:=range cases{
 p:=adminNoticePresentation("Title","[RustDesk] Title",c.body)
 if p.Heading!="Title"||len(p.Paragraphs)!=c.n{t.Fatalf("%q: %#v",c.body,p)}
 if strings.Contains(c.body,"Description") && p.Paragraphs[len(p.Paragraphs)-1][0]!="Description"{t.Fatal("lost description")}
 }
 for _,p:=range []mailPresentation{
 adminNoticePresentation("Previous label","[RustDesk] Title","Title\n\nDescription"),
 adminNoticePresentation("Title","Title","Title\n\nDescription"),
 adminNoticePresentation("","[RustDesk] Title","Title\n\nDescription"),
 }{if len(p.Paragraphs)!=2{t.Fatal("unproven queue header was removed")}}
}

func TestAdminNoticePreservesExactQueueMailMIME(t *testing.T) {
	const label = "登录异常"
	const subject = "[RustDesk] " + label
	const description = "来源设备 <测试>\n请核对。"
	const plain = label + "\n\n" + description
	p := adminNoticePresentation(label, subject, plain)
	wire, err := composeOutboundMail("sender@example.test", "recipient@example.test", subject, plain, "合成团队", p, time.Unix(0, 0).UTC())
	if err != nil {
		t.Fatal(err)
	}
	mail := mailtest.Read(t, string(wire))
	if normalizeMailNewlines(mail.Plain) != plain || mail.Subject != subject {
		t.Fatal("configured subject or decoded plaintext changed")
	}
	if !strings.Contains(mail.HTML, ">"+label+"</h1>") || strings.Contains(mail.HTML, ">"+label+"</p>") || !strings.Contains(mail.HTML, "来源设备 &lt;测试&gt;<br>请核对。") {
		t.Fatal("expected one visible event heading and intact HTML description")
	}
	unrecognized := adminNoticePresentation("", subject, plain)
	if len(unrecognized.Paragraphs) != 2 || unrecognized.Paragraphs[0][0] != label {
		t.Fatal("unrecognized event must retain all original paragraphs")
	}
}
