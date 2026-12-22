package service

import (
	"bytes"
	_ "embed"
	"fmt"
	"html/template"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/textproto"
	"net/url"
	"strings"
	"time"
)

//go:embed mail_layout.html
var outboundMailLayout string

var outboundMailTemplate = template.Must(template.New("outbound-mail").Parse(outboundMailLayout))

type mailPresentation struct {
	Brand, Category, Heading  string
	Intro, Code, Detail, Note string
	ActionLabel, ActionURL    string
	Paragraphs                [][]string
}

func noticePresentation(category, heading, body string) mailPresentation {
	p := mailPresentation{Category: category, Heading: heading}
	for _, paragraph := range strings.Split(normalizeMailNewlines(body), "\n\n") {
		if paragraph != "" {
			p.Paragraphs = append(p.Paragraphs, strings.Split(paragraph, "\n"))
		}
	}
	return p
}

func adminNoticePresentation(eventLabel, subject, body string) mailPresentation {
	heading := strings.TrimPrefix(subject, "[RustDesk] ")
	p := noticePresentation("管理员通知", heading, body)
	// The administrative delivery queue prepends the event label in plaintext.
	// HTML already displays that label as its heading, so do not repeat it.
	if eventLabel != "" && subject == "[RustDesk] "+eventLabel && len(p.Paragraphs) > 1 && len(p.Paragraphs[0]) == 1 && p.Paragraphs[0][0] == eventLabel {
		p.Paragraphs = p.Paragraphs[1:]
	}
	return p
}
func normalizeMailNewlines(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}

func (p mailPresentation) html(brand string) ([]byte, error) {
	p.Brand = strings.TrimSpace(brand)
	if p.Brand == "" {
		p.Brand = "RustDesk"
	}
	// Only the existing account recovery/invitation destinations may become links.
	// Text from queued events is never linkified.
	if u, err := url.Parse(p.ActionURL); err != nil || u.Hostname() == "" ||
		(u.Scheme != "https" && u.Scheme != "http") || u.User != nil {
		p.ActionURL = ""
	}
	var out bytes.Buffer
	if err := outboundMailTemplate.Execute(&out, p); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// composeOutboundMail preserves the existing subject and plain-text body, and
// gives MIME-aware clients a separate, escaped HTML alternative. Encoding both
// alternatives keeps SMTP wire lines within the usual limits without requiring
// 8BITMIME support from an upstream relay.
func composeOutboundMail(sender, recipient, subject, plain, brand string, p mailPresentation, date time.Time) ([]byte, error) {
	// The SMTP paths supply addresses validated by net/mail or channel settings.
	if strings.ContainsAny(sender+recipient+subject, "\r\n") || strings.Contains(plain, "\x00") {
		return nil, fmt.Errorf("invalid email content")
	}
	html, err := p.html(brand)
	if err != nil {
		return nil, err
	}
	var message bytes.Buffer
	parts := multipart.NewWriter(&message)
	fmt.Fprintf(&message, "From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMIME-Version: 1.0\r\nContent-Type: %s\r\n\r\n",
		sender, recipient, mime.QEncoding.Encode("utf-8", subject), date.Format(time.RFC1123Z),
		mime.FormatMediaType("multipart/alternative", map[string]string{"boundary": parts.Boundary()}))
	for _, part := range []struct{ media, body string }{
		{"text/plain", plain}, {"text/html", string(html)},
	} {
		h := make(textproto.MIMEHeader)
		h.Set("Content-Type", part.media+"; charset=UTF-8")
		h.Set("Content-Transfer-Encoding", "quoted-printable")
		w, err := parts.CreatePart(h)
		if err != nil {
			return nil, err
		}
		encoded := quotedprintable.NewWriter(w)
		if _, err := encoded.Write([]byte(strings.ReplaceAll(normalizeMailNewlines(part.body), "\n", "\r\n"))); err != nil {
			return nil, err
		}
		if err := encoded.Close(); err != nil {
			return nil, err
		}
	}
	if err := parts.Close(); err != nil {
		return nil, err
	}
	return message.Bytes(), nil
}

func emailCodePresentation(purpose, code string, minutes int64) mailPresentation {
	p := mailPresentation{
		Category: "账户安全", Heading: "验证你的邮箱", Code: code,
		Intro:  "你正在启用邮件登录验证。请在当前验证页面输入下方验证码。",
		Detail: fmt.Sprintf("验证码 %d 分钟内有效。", minutes),
		Note:   "如果不是你发起的操作，可以忽略这封邮件。请勿与他人分享验证码。",
	}
	switch purpose {
	case "login":
		p.Heading, p.Intro = "确认你的登录", "你正在登录 RustDesk。请在当前验证页面输入下方验证码。"
	case "change":
		p.Heading, p.Intro = "确认你的新邮箱", "你正在变更 RustDesk 账户邮箱。请在当前验证页面输入下方验证码。"
	}
	return p
}

func passwordResetPresentation(link string, minutes int64) mailPresentation {
	return mailPresentation{
		Category: "账户安全", Heading: "重设你的密码",
		Intro:       "收到 RustDesk 账户密码恢复请求。你可以通过下方按钮设置新密码。",
		ActionLabel: "重设密码", ActionURL: link,
		Detail: fmt.Sprintf("链接 %d 分钟内有效。", minutes),
		Note:   "如果你没有请求重设密码，可以忽略这封邮件。",
	}
}

func invitationPresentation(link string, days int) mailPresentation {
	return mailPresentation{
		Category: "团队邀请", Heading: "加入你的 RustDesk 团队",
		Intro:       "你收到了 RustDesk 自托管团队的账户邀请。你可以通过下方按钮创建账户。",
		ActionLabel: "接受邀请", ActionURL: link,
		Detail: fmt.Sprintf("请在 %d 天内接受邀请。", days),
		Note:   "如果不需要加入这个团队，可以忽略这封邮件。",
	}
}
