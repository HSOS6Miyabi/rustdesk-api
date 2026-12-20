package service

import (
	"strings"
	"testing"
	"time"

	"github.com/lejianwen/rustdesk-api/v2/internal/mailtest"
	"github.com/lejianwen/rustdesk-api/v2/model"
)

func awaitRenderedMail(t *testing.T, received <-chan string) mailtest.Captured {
	t.Helper()
	select {
	case wire := <-received:
		return mailtest.Read(t, wire)
	case <-time.After(3 * time.Second):
		t.Fatal("the loopback SMTP receiver did not receive the email")
		return mailtest.Captured{}
	}
}

func TestSystemSMTPTestEmail(t *testing.T) {
	defer setupGroupDB(t)()
	if err := DB.AutoMigrate(&model.SMTPSetting{}); err != nil {
		t.Fatal(err)
	}
	port, received := startMockSMTP(t)
	_, err := SaveMailSettings(MailSettingsInput{
		Enabled: true, Host: "127.0.0.1", Port: port, Security: "none",
		SenderEmail: "system@example.test", SenderName: "演示团队",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := SendTestMail("admin@example.test"); err != nil {
		t.Fatal(err)
	}
	got := awaitRenderedMail(t, received)
	if got.Subject != "RustDesk 邮件服务测试" || got.Plain != "RustDesk API 邮件服务已配置完成。" ||
		!strings.Contains(got.HTML, "系统邮件") || !strings.Contains(got.HTML, "演示团队") ||
		strings.Contains(got.HTML, "href=") {
		t.Fatal("unexpected system test email")
	}
}

func TestPersonalSMTPQueuedTestAndEvent(t *testing.T) {
	defer setupPushTestDB(t)()
	t.Setenv("RUSTDESK_API_PUSH_ALLOW_PRIVATE_URLS", "true")
	owner := &model.User{Username: "mail-test-owner", Status: model.COMMON_STATUS_ENABLE}
	if err := DB.Create(owner).Error; err != nil {
		t.Fatal(err)
	}
	const channelName = "测试 <通知> & 维护"
	for _, manual := range []bool{true, false} {
		port, received := startMockSMTP(t)
		channel, err := SavePushChannel(owner.Id, PushChannelInput{
			Kind: "smtp", Name: channelName, Enabled: true, SMTPHost: "127.0.0.1",
			SMTPPort: port, SMTPSecurity: "none", SMTPFrom: "push@example.test",
			SMTPTo: "member@example.test", Events: []string{"device.offline"},
		})
		if err != nil {
			t.Fatal(err)
		}
		if manual {
			err = QueuePushTest(owner.Id, channel.Id)
		} else {
			err = QueuePushForUsers(PushEvent{
				Code: "device.offline", Reference: "synthetic-offline-event",
				DeviceID: "802000121", When: time.Now(),
			}, []uint{owner.Id})
		}
		if err != nil {
			t.Fatal(err)
		}
		var row model.PushDelivery
		if err := DB.Where("channel_id = ?", channel.Id).First(&row).Error; err != nil {
			t.Fatal(err)
		}
		if n, err := ProcessPushQueue(1); n != 1 || err != nil {
			t.Fatalf("real loopback queue delivery: %d (%v)", n, err)
		}
		got := awaitRenderedMail(t, received)
		if got.Subject != row.Title || normalizeMailNewlines(got.Plain) != row.Body ||
			strings.Contains(got.HTML, "href=") {
			t.Fatal("personal SMTP changed the stored notification or added a link")
		}
		if manual {
			if !strings.Contains(got.HTML, "渠道测试") || !strings.Contains(got.HTML, "测试 &lt;通知&gt; &amp; 维护") {
				t.Fatal("expected literal channel name and manual delivery styling")
			}
		} else if !strings.Contains(got.HTML, "个人通知") || !strings.Contains(got.HTML, "802000121") {
			t.Fatal("expected real offline event details")
		}
		if err := DeletePushChannel(owner.Id, channel.Id); err != nil {
			t.Fatal(err)
		}
	}
}
