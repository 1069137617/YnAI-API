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
package controller

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/humancheck"
	"github.com/QuantumNous/new-api/pkg/waf"
	"github.com/QuantumNous/new-api/setting/human_check_setting"
	"github.com/gin-gonic/gin"
)

const (
	humanCheckOptionPrefix = "human_check."
	humanCheckStatsHours   = 24
)

// humanCheckAdminRequest 是全量替换式的保存请求，所有字段必须显式给出，
// 免得漏传一个键就把某项配置静默改成零值。
type humanCheckAdminRequest struct {
	Enabled             *bool   `json:"enabled"`
	Mode                *string `json:"mode"`
	Difficulty          *int    `json:"difficulty"`
	ChallengeTTLSeconds *int    `json:"challenge_ttl_seconds"`
	Actions             *struct {
		Login         *bool `json:"login"`
		Register      *bool `json:"register"`
		SendEmail     *bool `json:"send_email"`
		ResetPassword *bool `json:"reset_password"`
	} `json:"actions"`
}

// GetHumanChallenge 为浏览器签发一次性挑战。模块关闭或该动作未启用时返回
// data=null，前端据此跳过求解，不必自己判断开关状态。
func GetHumanChallenge(c *gin.Context) {
	setting := human_check_setting.GetSetting()
	action := strings.TrimSpace(c.Query("action"))
	if !setting.Enabled || !human_check_setting.ActionEnabled(setting, action) {
		common.ApiSuccess(c, nil)
		return
	}
	ip := waf.ResolveClientIP(c.Request.RemoteAddr, c.Request.Header.Get("X-Real-IP"), c.ClientIP())
	// 选项可能被直接改库写坏，这里兜底到默认值，错误配置不能让登录入口瘫掉。
	difficulty := min(max(setting.Difficulty, human_check_setting.MinDifficulty), human_check_setting.MaxDifficulty)
	ttl := time.Duration(setting.ChallengeTTLSeconds) * time.Second
	if ttl < human_check_setting.MinChallengeTTLSeconds*time.Second || ttl > human_check_setting.MaxChallengeTTLSeconds*time.Second {
		ttl = 120 * time.Second
	}
	challenge, err := humancheck.Issue(action, ip, difficulty, ttl)
	if err != nil {
		common.SysError(common.LogText("failed to issue human check challenge: %s", err.Error()))
		common.ApiErrorStatus(c, http.StatusTooManyRequests, common.NewMessage("Too many requests"))
		return
	}
	common.ApiSuccess(c, challenge)
}

// GetHumanCheckAdmin 返回人机校验配置与最近 24 小时的通过 / 拒绝统计。
func GetHumanCheckAdmin(c *gin.Context) {
	common.ApiSuccess(c, buildHumanCheckPayload())
}

// UpdateHumanCheckAdmin 校验并保存完整配置，然后回读最新的统计。
func UpdateHumanCheckAdmin(c *gin.Context) {
	var request humanCheckAdminRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "invalid request body: " + err.Error()})
		return
	}
	values, err := buildHumanCheckOptionValues(request)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
		return
	}
	if err := model.UpdateOptionsBulk(values); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
		return
	}
	GetHumanCheckAdmin(c)
}

func buildHumanCheckPayload() gin.H {
	setting := human_check_setting.GetSetting()
	return gin.H{
		"enabled":               setting.Enabled,
		"mode":                  setting.Mode,
		"difficulty":            setting.Difficulty,
		"challenge_ttl_seconds": setting.ChallengeTTLSeconds,
		"actions": gin.H{
			"login":          setting.ActionsLogin,
			"register":       setting.ActionsRegister,
			"send_email":     setting.ActionsSendEmail,
			"reset_password": setting.ActionsResetPassword,
		},
		"stats": humancheck.Snapshot(humanCheckStatsHours),
	}
}

func buildHumanCheckOptionValues(request humanCheckAdminRequest) (map[string]string, error) {
	if request.Enabled == nil || request.Mode == nil || request.Difficulty == nil ||
		request.ChallengeTTLSeconds == nil || request.Actions == nil {
		return nil, errors.New("enabled, mode, difficulty, challenge_ttl_seconds and actions are all required")
	}
	actions := request.Actions
	if actions.Login == nil || actions.Register == nil || actions.SendEmail == nil || actions.ResetPassword == nil {
		return nil, errors.New("every action switch must be present")
	}
	if *request.Mode != human_check_setting.ModeMonitor && *request.Mode != human_check_setting.ModeBlock {
		return nil, errors.New("mode must be monitor or block")
	}
	if *request.Difficulty < human_check_setting.MinDifficulty || *request.Difficulty > human_check_setting.MaxDifficulty {
		return nil, errors.New("difficulty must be between 2 and 6")
	}
	if *request.ChallengeTTLSeconds < human_check_setting.MinChallengeTTLSeconds ||
		*request.ChallengeTTLSeconds > human_check_setting.MaxChallengeTTLSeconds {
		return nil, errors.New("challenge validity must be between 30 and 600 seconds")
	}
	return map[string]string{
		humanCheckOptionPrefix + "enabled":                strconv.FormatBool(*request.Enabled),
		humanCheckOptionPrefix + "mode":                   *request.Mode,
		humanCheckOptionPrefix + "difficulty":             strconv.Itoa(*request.Difficulty),
		humanCheckOptionPrefix + "challenge_ttl_seconds":  strconv.Itoa(*request.ChallengeTTLSeconds),
		humanCheckOptionPrefix + "actions_login":          strconv.FormatBool(*actions.Login),
		humanCheckOptionPrefix + "actions_register":       strconv.FormatBool(*actions.Register),
		humanCheckOptionPrefix + "actions_send_email":     strconv.FormatBool(*actions.SendEmail),
		humanCheckOptionPrefix + "actions_reset_password": strconv.FormatBool(*actions.ResetPassword),
	}, nil
}
