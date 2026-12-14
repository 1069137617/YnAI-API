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
package service

import (
	"fmt"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupRenameGroupTest(t *testing.T) *gorm.DB {
	t.Helper()

	originalDB := model.DB
	originalMemoryCacheEnabled := common.MemoryCacheEnabled
	originalOptionMap := common.OptionMap
	originalOptions := currentGroupOptionValues()

	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", strings.ReplaceAll(t.Name(), "/", "_"))
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&model.User{},
		&model.Token{},
		&model.Channel{},
		&model.Ability{},
		&model.SubscriptionPlan{},
		&model.UserSubscription{},
		&model.Option{},
		&model.SystemTask{},
	))
	model.DB = db
	common.MemoryCacheEnabled = true
	common.OptionMap = make(map[string]string)

	require.NoError(t, model.UpdateOptionsBulk(map[string]string{
		"GroupRatio":                     `{"default":1,"vip":2,"legacy":0.8}`,
		"TopupGroupRatio":                `{"default":1,"legacy":1.5}`,
		"UserUsableGroups":               `{"default":"Default group","legacy":"Legacy group"}`,
		"AutoGroups":                     `["legacy","default"]`,
		"GroupGroupRatio":                `{"vip":{"legacy":0.5}}`,
		"ModelRequestRateLimitGroup":     `{"legacy":[100,90]}`,
		groupSpecialUsableGroupOptionKey: `{"vip":{"+:legacy":"Bonus"}}`,
	}))

	t.Cleanup(func() {
		require.NoError(t, model.UpdateOptionsBulk(originalOptions))
		model.DB = originalDB
		common.MemoryCacheEnabled = originalMemoryCacheEnabled
		common.OptionMap = originalOptionMap
		sqlDB, dbErr := db.DB()
		if dbErr == nil {
			require.NoError(t, sqlDB.Close())
		}
	})
	return db
}

func TestRenameGroupMigratesReferencesAndSettings(t *testing.T) {
	db := setupRenameGroupTest(t)

	require.NoError(t, db.Create(&model.User{Id: 1, Username: "legacy-user", Group: "legacy", AffCode: "aff-legacy"}).Error)
	require.NoError(t, db.Create(&model.User{Id: 2, Username: "default-user", Group: "default", AffCode: "aff-default"}).Error)
	require.NoError(t, db.Create(&model.Token{
		Id: 1, UserId: 1, Key: "sk-legacy", Group: "legacy", AutoGroups: `["legacy","default"]`,
	}).Error)
	require.NoError(t, db.Create(&model.Token{
		Id: 2, UserId: 2, Key: "sk-default", Group: "default",
	}).Error)
	weight := uint(100)
	require.NoError(t, db.Create(&model.Channel{
		Id: 7, Name: "channel", Key: "key", Models: "gpt-4o", Group: "default,legacy", Weight: &weight,
	}).Error)
	require.NoError(t, db.Create(&model.SubscriptionPlan{
		Id: 3, Title: "plan", UpgradeGroup: "legacy", DowngradeGroup: "legacy",
	}).Error)
	require.NoError(t, db.Create(&model.UserSubscription{
		Id: 4, UserId: 1, PlanId: 3, Status: "active",
		UpgradeGroup: "legacy", PrevUserGroup: "legacy", DowngradeGroup: "legacy",
	}).Error)

	result, err := RenameGroup("  legacy  ", "legacy-plus")
	require.NoError(t, err)
	assert.Equal(t, "legacy-plus", result.NewName)
	assert.Equal(t, int64(1), result.Users)
	assert.Equal(t, int64(2), result.Tokens)
	assert.Equal(t, int64(1), result.Channels)
	assert.Equal(t, int64(2), result.Plans)
	assert.Equal(t, int64(3), result.Subscriptions)

	// 用户与令牌：只有绑定旧分组的行被迁移，其余保持原样。
	var legacyUser model.User
	require.NoError(t, db.First(&legacyUser, 1).Error)
	assert.Equal(t, "legacy-plus", legacyUser.Group)
	var defaultUser model.User
	require.NoError(t, db.First(&defaultUser, 2).Error)
	assert.Equal(t, "default", defaultUser.Group)

	var legacyToken model.Token
	require.NoError(t, db.First(&legacyToken, 1).Error)
	assert.Equal(t, "legacy-plus", legacyToken.Group)
	autoGroups, err := legacyToken.GetAutoGroups()
	require.NoError(t, err)
	assert.Equal(t, []string{"legacy-plus", "default"}, autoGroups)
	var defaultToken model.Token
	require.NoError(t, db.First(&defaultToken, 2).Error)
	assert.Equal(t, "default", defaultToken.Group)

	// 渠道分组与 abilities 一起改写。
	var channel model.Channel
	require.NoError(t, db.First(&channel, 7).Error)
	assert.Equal(t, "default,legacy-plus", channel.Group)
	var abilities []model.Ability
	require.NoError(t, db.Where("channel_id = ?", 7).Find(&abilities).Error)
	groups := make([]string, 0, len(abilities))
	for _, ability := range abilities {
		groups = append(groups, ability.Group+"|"+ability.Model)
	}
	assert.ElementsMatch(t, []string{"default|gpt-4o", "legacy-plus|gpt-4o"}, groups)

	// 订阅计划与用户订阅上的分组引用。
	var plan model.SubscriptionPlan
	require.NoError(t, db.First(&plan, 3).Error)
	assert.Equal(t, "legacy-plus", plan.UpgradeGroup)
	assert.Equal(t, "legacy-plus", plan.DowngradeGroup)
	var subscription model.UserSubscription
	require.NoError(t, db.First(&subscription, 4).Error)
	assert.Equal(t, "legacy-plus", subscription.UpgradeGroup)
	assert.Equal(t, "legacy-plus", subscription.PrevUserGroup)
	assert.Equal(t, "legacy-plus", subscription.DowngradeGroup)

	// 以分组名为键的配置也一起改名，旧名字不再存在。
	assert.True(t, ratio_setting.ContainsGroupRatio("legacy-plus"))
	assert.False(t, ratio_setting.ContainsGroupRatio("legacy"))
	assert.Equal(t, "Legacy group", setting.GetUsableGroupDescription("legacy-plus"))
	assert.ElementsMatch(t, []string{"legacy-plus", "default"}, setting.GetAutoGroups())
	assert.Equal(t, 1.5, common.GetTopupGroupRatio("legacy-plus"))
	groupRatio, ok := ratio_setting.GetGroupGroupRatio("vip", "legacy-plus")
	assert.True(t, ok)
	assert.Equal(t, 0.5, groupRatio)
	specialGroups := ratio_setting.GetGroupRatioSetting().GroupSpecialUsableGroup.ReadAll()
	assert.Equal(t, "Bonus", specialGroups["vip"]["+:legacy-plus"])
	rateLimits := setting.GetModelRequestRateLimitGroupCopy()
	assert.Equal(t, [2]int{100, 90}, rateLimits["legacy-plus"])
}

func TestRenameGroupRejectsInvalidTargets(t *testing.T) {
	setupRenameGroupTest(t)
	require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(
		`{"default":"Default group","legacy":"Legacy group","taken":"Taken"}`,
	))

	cases := []struct {
		name       string
		oldName    string
		newName    string
		wantErrMsg string
	}{
		{"empty old name", "", "renamed", "required"},
		{"empty new name", "legacy", "  ", "required"},
		{"same name", "legacy", "legacy", "same as the old one"},
		{"unknown source group", "missing", "renamed", "does not exist"},
		{"pricing table collision", "legacy", "default", "already exists"},
		{"usable group collision", "legacy", "taken", "already exists"},
		{"comma in name", "legacy", "a,b", "comma"},
		{"reserved auto group", "legacy", "auto", "reserved"},
		{"too long name", "legacy", strings.Repeat("分", maxGroupNameLength+1), "cannot exceed"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := RenameGroup(testCase.oldName, testCase.newName)
			require.Error(t, err)
			assert.Contains(t, err.Error(), testCase.wantErrMsg)
		})
	}

	// 校验失败不能改动任何配置。
	assert.True(t, ratio_setting.ContainsGroupRatio("legacy"))
	assert.Equal(t, "Legacy group", setting.GetUsableGroupDescription("legacy"))
	rateLimits := setting.GetModelRequestRateLimitGroupCopy()
	assert.Equal(t, [2]int{100, 90}, rateLimits["legacy"])
}
