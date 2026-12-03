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

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/pkg/humancheck"
	"github.com/QuantumNous/new-api/pkg/waf"
	"github.com/QuantumNous/new-api/setting/human_check_setting"
	"github.com/gin-gonic/gin"
)

// HumanCheckTokenHeader 是浏览器提交求解结果的头，格式 <id>.<nonce>。
const HumanCheckTokenHeader = "X-Human-Check"

const (
	// humanChallengeMaxRequests 是单个 IP 每分钟可签发的挑战数。正常用户一次
	// 登录只签一张，留足共享出口（NAT）的余量，同时挡住拿挑战接口刷内存。
	humanChallengeMaxRequests   = 120
	humanChallengeMaxSeconds    = 60
	humanChallengeRateLimitMark = "HC"
)

// HumanCheck 校验人机挑战。monitor 模式只记账不拦截，block 模式拒绝无凭据
// 或凭据无效的请求。它必须排在真正的业务处理之前，否则前端校验就变成装饰。
func HumanCheck(action string) gin.HandlerFunc {
	return func(c *gin.Context) {
		setting := human_check_setting.GetSetting()
		if !setting.Enabled || !human_check_setting.ActionEnabled(setting, action) {
			c.Next()
			return
		}
		ip := waf.ResolveClientIP(c.Request.RemoteAddr, c.Request.Header.Get("X-Real-IP"), c.ClientIP())
		token := c.GetHeader(HumanCheckTokenHeader)
		passed, reason := humancheck.Verify(action, ip, token)
		enforcing := setting.Mode == human_check_setting.ModeBlock
		humancheck.Record(humancheck.Outcome{
			Action:   action,
			Reason:   reason,
			Passed:   passed,
			Observed: !passed && !enforcing,
			IP:       ip,
		})
		if passed || !enforcing {
			c.Next()
			return
		}
		// 具体原因只落统计：返回给客户端的信息越少，越难被用来调参。
		common.ApiErrorStatus(c, http.StatusForbidden, common.NewMessage("Human check failed. Please refresh and try again."))
		c.Abort()
	}
}

// HumanChallengeRateLimit 限制挑战签发频率，避免签发接口被打成免费的熵源。
func HumanChallengeRateLimit() gin.HandlerFunc {
	return rateLimitFactory(humanChallengeMaxRequests, humanChallengeMaxSeconds, humanChallengeRateLimitMark)
}
