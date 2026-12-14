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
package model

import (
	"strings"

	"github.com/QuantumNous/new-api/common"

	"gorm.io/gorm"
)

// GroupRenameStats 记录一次分组改名在各张表上迁移的行数，供管理端展示。
type GroupRenameStats struct {
	Users         int64 `json:"users"`
	Tokens        int64 `json:"tokens"`
	Channels      int64 `json:"channels"`
	Plans         int64 `json:"plans"`
	Subscriptions int64 `json:"subscriptions"`
}

// RenameGroupData 把所有引用旧分组名的数据行改写成新分组名：
// 用户所属分组、令牌分组与聚合密钥的分组快照、渠道分组（同时重建 abilities）、
// 订阅计划与用户订阅上的升降级目标分组。
//
// 调用方必须先确认新名字没有被占用。历史日志、任务与性能指标保留旧名字，
// 它们记录的是当时发生的事实，不参与后续选路与计费。
func RenameGroupData(oldName, newName string) (GroupRenameStats, error) {
	stats := GroupRenameStats{}
	affectedUserIds := make(map[int]struct{})
	affectedTokenUserIds := make(map[int]struct{})

	err := DB.Transaction(func(tx *gorm.DB) error {
		var err error
		if stats.Users, err = renameGroupInUsers(tx, oldName, newName, affectedUserIds); err != nil {
			return err
		}
		if stats.Tokens, err = renameGroupInTokens(tx, oldName, newName, affectedTokenUserIds); err != nil {
			return err
		}
		if stats.Channels, err = renameGroupInChannels(tx, oldName, newName); err != nil {
			return err
		}
		if stats.Plans, err = renameGroupInPlans(tx, oldName, newName); err != nil {
			return err
		}
		return renameGroupInUserSubscriptions(tx, oldName, newName, &stats)
	})
	if err != nil {
		return GroupRenameStats{}, err
	}

	// 缓存里可能还留着旧分组名：用户缓存与令牌缓存失效后由下一次请求重新加载。
	for userId := range affectedUserIds {
		if cacheErr := invalidateUserCache(userId); cacheErr != nil {
			common.SysLog(common.LogText("failed to invalidate user cache for group rename: %s", cacheErr.Error()))
		}
	}
	for userId := range affectedTokenUserIds {
		if cacheErr := InvalidateUserTokensCache(userId); cacheErr != nil {
			common.SysLog(common.LogText("failed to invalidate token cache for group rename: %s", cacheErr.Error()))
		}
	}
	if stats.Channels > 0 {
		BumpSyncTopic(SyncTopicChannels)
		InitChannelCache()
	}
	return stats, nil
}

func renameGroupInUsers(tx *gorm.DB, oldName, newName string, affectedUserIds map[int]struct{}) (int64, error) {
	var users []User
	// group 是保留字，用 map 条件让 GORM 按方言给列名加引号。
	if err := tx.Select("id").Where(map[string]any{"group": oldName}).Find(&users).Error; err != nil {
		return 0, err
	}
	if len(users) == 0 {
		return 0, nil
	}

	ids := make([]int, 0, len(users))
	for _, user := range users {
		ids = append(ids, user.Id)
		affectedUserIds[user.Id] = struct{}{}
	}
	if err := tx.Model(&User{}).Where("id IN ?", ids).Updates(map[string]any{"group": newName}).Error; err != nil {
		return 0, err
	}
	return int64(len(ids)), nil
}

func renameGroupInTokens(tx *gorm.DB, oldName, newName string, affectedUserIds map[int]struct{}) (int64, error) {
	var tokens []Token
	if err := tx.Select("id", "user_id").Where(map[string]any{"group": oldName}).Find(&tokens).Error; err != nil {
		return 0, err
	}

	var count int64
	if len(tokens) > 0 {
		ids := make([]int, 0, len(tokens))
		for _, token := range tokens {
			ids = append(ids, token.Id)
			affectedUserIds[token.UserId] = struct{}{}
		}
		if err := tx.Model(&Token{}).Where("id IN ?", ids).Updates(map[string]any{"group": newName}).Error; err != nil {
			return 0, err
		}
		count = int64(len(ids))
	}

	// 聚合密钥把候选分组快照存在 auto_groups 的 JSON 数组里，只能逐行改写。
	var autoTokens []Token
	if err := tx.Select("id", "user_id", "auto_groups").
		Where("auto_groups LIKE ?", "%"+oldName+"%").
		Find(&autoTokens).Error; err != nil {
		return 0, err
	}
	for i := range autoTokens {
		groups, err := autoTokens[i].GetAutoGroups()
		if err != nil {
			// 快照本身已损坏时跳过，不因一条脏数据阻断整次改名。
			continue
		}
		renamed := false
		for j, group := range groups {
			if group == oldName {
				groups[j] = newName
				renamed = true
			}
		}
		if !renamed {
			continue
		}
		if err := autoTokens[i].SetAutoGroups(groups); err != nil {
			return 0, err
		}
		if err := tx.Model(&Token{}).Where("id = ?", autoTokens[i].Id).
			Updates(map[string]any{"auto_groups": autoTokens[i].AutoGroups}).Error; err != nil {
			return 0, err
		}
		affectedUserIds[autoTokens[i].UserId] = struct{}{}
		count++
	}
	return count, nil
}

func renameGroupInChannels(tx *gorm.DB, oldName, newName string) (int64, error) {
	// 渠道数量很少，整体取出后按逗号分段精确匹配，避免 LIKE 处理保留字与转义。
	var channels []Channel
	if err := tx.Find(&channels).Error; err != nil {
		return 0, err
	}

	var count int64
	for i := range channels {
		groups := strings.Split(channels[i].Group, ",")
		renamed := false
		for j, group := range groups {
			if group == oldName {
				groups[j] = newName
				renamed = true
			}
		}
		if !renamed {
			continue
		}
		channels[i].Group = strings.Join(groups, ",")
		if err := tx.Model(&Channel{}).Where("id = ?", channels[i].Id).
			Updates(map[string]any{"group": channels[i].Group}).Error; err != nil {
			return 0, err
		}
		// abilities 按渠道的整体分组列表重建，顺带清掉旧分组名留下的行。
		if err := channels[i].UpdateAbilities(tx); err != nil {
			return 0, err
		}
		count++
	}
	return count, nil
}

func renameGroupInPlans(tx *gorm.DB, oldName, newName string) (int64, error) {
	var count int64
	for _, column := range []string{"upgrade_group", "downgrade_group"} {
		result := tx.Model(&SubscriptionPlan{}).Where(column+" = ?", oldName).
			Updates(map[string]any{column: newName})
		if result.Error != nil {
			return 0, result.Error
		}
		count += result.RowsAffected
	}
	return count, nil
}

func renameGroupInUserSubscriptions(tx *gorm.DB, oldName, newName string, stats *GroupRenameStats) error {
	var count int64
	for _, column := range []string{"upgrade_group", "prev_user_group", "downgrade_group"} {
		result := tx.Model(&UserSubscription{}).Where(column+" = ?", oldName).
			Updates(map[string]any{column: newName})
		if result.Error != nil {
			return result.Error
		}
		count += result.RowsAffected
	}
	stats.Subscriptions = count
	return nil
}
