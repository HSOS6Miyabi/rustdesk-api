package middleware

import (
	"bytes"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/global"
	"github.com/sirupsen/logrus"
)

func TestDebugRequestLoggerOmitsQueryAndRouteParameters(t *testing.T) {
	old := global.Logger
	defer func() { global.Logger = old }()
	var output bytes.Buffer
	logger := logrus.New()
	logger.SetOutput(&output)
	logger.SetLevel(logrus.DebugLevel)
	global.Logger = logger
	router := gin.New()
	router.Use(Logger())
	router.GET("/callback/:id", func(c *gin.Context) { c.Status(204) })
	router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/callback/private-path?code=private-query&state=private-state", nil))
	log := output.String()
	if !strings.Contains(log, "/callback/:id") || strings.Contains(log, "private-") {
		t.Fatalf("unexpected request log: %s", log)
	}
}
