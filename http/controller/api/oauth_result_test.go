package api

import (
	"html/template"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/global"
	log "github.com/sirupsen/logrus"
)

func TestOAuthResultPages(t *testing.T) {
	oldConfig, oldLocalizer, oldLogger := global.Config, global.Localizer, global.Logger
	t.Cleanup(func() { global.Config, global.Localizer, global.Logger = oldConfig, oldLocalizer, oldLogger })
	global.Config.Gin.ResourcesPath = "../../../resources"
	global.Config.Lang = "en"
	global.Logger = log.New()
	global.Logger.SetOutput(io.Discard)
	global.InitI18n()
	templates, err := template.ParseGlob("../../../resources/templates/*")
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.SetHTMLTemplate(templates)
	router.GET("/success", func(c *gin.Context) { renderOAuthResult(c, true, gin.H{"message": "OauthSuccess"}) })
	router.GET("/failure", func(c *gin.Context) {
		renderOAuthResult(c, false, gin.H{"message": "OauthExpired", "sub_message": `<script>alert("x")</script>`})
	})
	router.GET("/linked", func(c *gin.Context) { renderOAuthResult(c, true, gin.H{"message": "BindSuccess"}) })
	for _, language := range []string{"en", "zh-CN", "zh-TW", "es", "fr", "ko", "ru"} {
		for _, route := range []string{"success", "failure", "linked"} {
			t.Run(language+"/"+route, func(t *testing.T) {
				request := httptest.NewRequest("GET", "/"+route, nil)
				request.Header.Set("Accept-Language", language)
				rec := httptest.NewRecorder()
				router.ServeHTTP(rec, request)
				html := rec.Body.String()
				if rec.Code != 200 || !strings.Contains(html, `id="result-title"`) || !strings.Contains(html, `id="close-hint"`) {
					t.Fatalf("result page: %d %s", rec.Code, html)
				}
				if strings.Contains(html, "document.writeln") || strings.Contains(html, "<script>alert") || strings.Contains(html, "bytecdntp") {
					t.Fatal("unsafe result page content")
				}
				if rec.Header().Get("Cache-Control") != "no-store" {
					t.Fatal("authorization result was cacheable")
				}
				if route == "failure" && !strings.Contains(html, "&lt;script&gt;") {
					t.Fatal("failure details were not escaped")
				}
				if output := os.Getenv("RUSTDESK_OAUTH_RENDER_DIR"); output != "" {
					if err := os.MkdirAll(output, 0755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(filepath.Join(output, route+"-"+language+".html"), rec.Body.Bytes(), 0644); err != nil {
						t.Fatal(err)
					}
				}
			})
		}
	}
}
