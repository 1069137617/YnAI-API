package middleware

import (
	"github.com/gin-gonic/gin"
)

// Cache 给仪表盘这条 NoRoute 兜底链路设一个保守默认值：没被
// ServeFrontendFiles 认领的路径一律每次回源校验。真正的静态资源缓存策略在
// middleware/frontend_static.go 里按文件名是否带内容哈希决定，那里会覆盖这里的值。
func Cache() func(c *gin.Context) {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-cache")
		c.Header("Cache-Version", "b688f2fb5be447c25e5aa3bd063087a83db32a288bf6a4f35f2d8db310e40b14")
		c.Next()
	}
}
