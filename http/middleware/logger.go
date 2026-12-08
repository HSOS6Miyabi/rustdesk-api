package middleware

import (
	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/global"
	"github.com/sirupsen/logrus"
)

// Logger 日志中间件
func Logger() gin.HandlerFunc {
	return func(c *gin.Context) {
		if global.Logger != nil && global.Logger.IsLevelEnabled(logrus.DebugLevel) {
			path := c.FullPath()
			if path == "" {
				path = c.Request.URL.Path
			}
			global.Logger.WithFields(
			logrus.Fields{
				"uri":    path,
				"ip":     c.ClientIP(),
				"method": c.Request.Method,
			}).Debug("Request")
		}
		c.Next()
	}
}
