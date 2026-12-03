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
package human_check_setting

import (
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/config"
)

// 防护模式：monitor 只统计不拦截，block 直接拒绝。
const (
	ModeMonitor = "monitor"
	ModeBlock   = "block"
)

// 受保护的动作名，与路由中间件和统计口径一一对应。
const (
	ActionLogin         = "login"
	ActionRegister      = "register"
	ActionSendEmail     = "send_email"
	ActionResetPassword = "reset_password"
)

// 难度上下限：前导零的十六进制位数。1 位近似 16 次哈希，6 位近似 100 万次，
// 超出这个区间要么没意义，要么会把正常浏览器的登录卡到几秒。
const (
	MinDifficulty = 2
	MaxDifficulty = 6
)

const (
	MinChallengeTTLSeconds = 30
	MaxChallengeTTLSeconds = 600
)

// HumanCheckSetting 是人机校验的持久化配置。字段刻意保持扁平标量，
// 因为配置注册表只展平顶层字段。
type HumanCheckSetting struct {
	Enabled             bool   `json:"enabled"`
	Mode                string `json:"mode"`
	Difficulty          int    `json:"difficulty"`
	ChallengeTTLSeconds int    `json:"challenge_ttl_seconds"`

	ActionsLogin         bool `json:"actions_login"`
	ActionsRegister      bool `json:"actions_register"`
	ActionsSendEmail     bool `json:"actions_send_email"`
	ActionsResetPassword bool `json:"actions_reset_password"`
}

// 默认开启但只观察：先攒「通过 / 拒绝」数据，确认正常浏览器都能通过再切 block，
// 避免一上线就把自己的登录入口挡死。
var defaultHumanCheckSetting = HumanCheckSetting{
	Enabled:              true,
	Mode:                 ModeMonitor,
	Difficulty:           3,
	ChallengeTTLSeconds:  120,
	ActionsLogin:         true,
	ActionsRegister:      true,
	ActionsSendEmail:     true,
	ActionsResetPassword: true,
}

var humanCheckSetting = defaultHumanCheckSetting

func init() {
	config.GlobalConfig.Register("human_check", &humanCheckSetting)
}

// GetSetting 在选项锁内返回一份拷贝。配置注册表的写入都发生在
// common.OptionMapRWMutex 写锁内，因此读锁内拷贝不会看到写了一半的结构体。
func GetSetting() HumanCheckSetting {
	common.OptionMapRWMutex.RLock()
	defer common.OptionMapRWMutex.RUnlock()
	return humanCheckSetting
}

// Default 返回内置默认值，管理接口在某个键从未落库时使用。
func Default() HumanCheckSetting {
	return defaultHumanCheckSetting
}

// ActionEnabled 报告某个动作是否受保护。
func ActionEnabled(setting HumanCheckSetting, action string) bool {
	switch action {
	case ActionLogin:
		return setting.ActionsLogin
	case ActionRegister:
		return setting.ActionsRegister
	case ActionSendEmail:
		return setting.ActionsSendEmail
	case ActionResetPassword:
		return setting.ActionsResetPassword
	default:
		return false
	}
}
