package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/global"
	"github.com/nicksnyder/go-i18n/v2/i18n"
)

func renderOAuthResult(c *gin.Context, success bool, values gin.H) {
	localizer := global.Localizer(c.GetHeader("Accept-Language"))
	translate := func(key, fallback string) string {
		text, _ := localizer.Localize(&i18n.LocalizeConfig{
			MessageID: key, DefaultMessage: &i18n.Message{ID: key, Other: fallback},
		})
		return text
	}
	titleKey, title := "AuthorizationFailedTitle", "Unable to complete sign-in"
	hintKey, hint := "AuthorizationRetryHint", "Return to RustDesk and start a new sign-in request."
	template := "oauth_fail.html"
	if success {
		template = "oauth_success.html"
		titleKey, title = "AuthorizationSuccessTitle", "Authorization complete"
		hintKey, hint = "AuthorizationReturnHint", "Return to RustDesk. Your client will finish signing in automatically."
		if values["message"] == "BindSuccess" {
			titleKey, title = "AuthorizationLinkedTitle", "Account linked"
			hintKey, hint = "AuthorizationLinkedHint", "Your identity has been linked. You can return to the page where you started."
		}
	}
	lang := translate("AuthorizationLanguage", "en")
	message, _ := values["message"].(string)
	subMessage, _ := values["sub_message"].(string)
	if message != "" {
		message = translate(message, message)
	}
	if subMessage != "" {
		subMessage = translate(subMessage, subMessage)
	}
	c.Header("Cache-Control", "no-store")
	c.Header("Referrer-Policy", "no-referrer")
	c.Header("X-Content-Type-Options", "nosniff")
	c.HTML(http.StatusOK, template, gin.H{
		"success": success, "lang": lang,
		"title": translate(titleKey, title), "hint": translate(hintKey, hint),
		"message": message, "sub_message": subMessage,
		"heading":    translate("AuthorizationHeading", "Account authorization"),
		"close":      translate("AuthorizationClose", "Close this page"),
		"console":    translate("AuthorizationConsole", "Open console"),
		"close_hint": translate("AuthorizationCloseHint", "You can close this tab manually and return to RustDesk."),
	})
}
