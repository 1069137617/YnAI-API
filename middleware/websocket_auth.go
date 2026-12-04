/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// DashboardWebSocketTokenProtocolPrefix 是仪表盘 WebSocket 握手时用来携带访问令牌的
// 子协议前缀。浏览器的 WebSocket API 无法自定义请求头，只能借助 Sec-WebSocket-Protocol
// 在握手阶段把令牌带上来。
const DashboardWebSocketTokenProtocolPrefix = "newapi-dash-token."

// DashboardWebSocketAuth 把子协议里的访问令牌搬到 Authorization 请求头，之后照常走
// RootAuth 等标准鉴权链路（包含禁用状态、角色、审计）。没有令牌时不改动请求，
// 让后续鉴权中间件正常返回未授权。
func DashboardWebSocketAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.GetHeader("Authorization") == "" {
			for _, protocol := range websocketSubprotocols(c.Request.Header) {
				token, ok := strings.CutPrefix(protocol, DashboardWebSocketTokenProtocolPrefix)
				if ok && token != "" {
					c.Request.Header.Set("Authorization", "Bearer "+token)
					break
				}
			}
		}
		c.Next()
	}
}

func websocketSubprotocols(header http.Header) []string {
	values := header.Values("Sec-WebSocket-Protocol")
	if len(values) == 0 {
		return nil
	}
	protocols := make([]string, 0, len(values))
	for _, value := range values {
		for _, part := range strings.Split(value, ",") {
			if part = strings.TrimSpace(part); part != "" {
				protocols = append(protocols, part)
			}
		}
	}
	return protocols
}
