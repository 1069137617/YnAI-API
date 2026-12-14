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
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
)

// 分组特殊可用分组配置：外层是用户分组，内层键可以带 "-:" / "+:" 前缀。
const groupSpecialUsableGroupOptionKey = "group_ratio_setting.group_special_usable_group"

// 聚合密钥用的保留分组名，永远不能作为真实分组被改名占用。
const reservedAutoGroupName = "auto"

// 分组名最终会写进 abilities.group（varchar(64)），长度必须按字符数限制。
const maxGroupNameLength = 64

// GroupRenameResult 是一次分组改名的结果：迁移前后的名字与各表迁移行数。
type GroupRenameResult struct {
	OldName string `json:"old_name"`
	NewName string `json:"new_name"`
	model.GroupRenameStats
}

// RenameGroup 把分组从 oldName 改名为 newName。
// 以分组名为键的配置（倍率、可用分组、自动分组、特殊倍率、充值倍率、
// 请求限速）先一起改写，再迁移数据库里的用户、令牌、渠道与订阅引用；
// 数据迁移失败时把配置回滚回去，避免出现「配置改了、数据没迁」的半截状态。
func RenameGroup(oldName, newName string) (*GroupRenameResult, error) {
	oldName = strings.TrimSpace(oldName)
	newName = strings.TrimSpace(newName)
	if err := validateGroupRename(oldName, newName); err != nil {
		return nil, err
	}
	if !ratio_setting.ContainsGroupRatio(oldName) {
		return nil, fmt.Errorf("group %q does not exist in the pricing table", oldName)
	}
	if groupNameInUse(newName) {
		return nil, fmt.Errorf("group %q already exists", newName)
	}

	previous := currentGroupOptionValues()
	renamed, err := renameGroupOptionValues(previous, oldName, newName)
	if err != nil {
		return nil, err
	}
	if err := model.UpdateOptionsBulk(renamed); err != nil {
		return nil, err
	}

	stats, err := model.RenameGroupData(oldName, newName)
	if err != nil {
		if restoreErr := model.UpdateOptionsBulk(previous); restoreErr != nil {
			common.SysLog(common.LogText("failed to roll back group rename options: %s", restoreErr.Error()))
		}
		return nil, err
	}

	model.InvalidatePricingCache()
	ratio_setting.InvalidateExposedDataCache()
	return &GroupRenameResult{OldName: oldName, NewName: newName, GroupRenameStats: stats}, nil
}

func validateGroupRename(oldName, newName string) error {
	if oldName == "" || newName == "" {
		return errors.New("both the old and the new group name are required")
	}
	if oldName == newName {
		return errors.New("the new group name is the same as the old one")
	}
	if strings.Contains(newName, ",") {
		// 渠道分组是逗号拼接的列表，名字里带逗号会把它拆坏。
		return errors.New("the group name cannot contain a comma")
	}
	if newName == reservedAutoGroupName {
		return fmt.Errorf("%q is reserved for aggregate keys", reservedAutoGroupName)
	}
	if len([]rune(newName)) > maxGroupNameLength {
		return fmt.Errorf("the group name cannot exceed %d characters", maxGroupNameLength)
	}
	return nil
}

// currentGroupOptionValues 取出所有以分组名为键的配置项当前 JSON 值。
func currentGroupOptionValues() map[string]string {
	return map[string]string{
		"GroupRatio":                     ratio_setting.GroupRatio2JSONString(),
		"GroupGroupRatio":                ratio_setting.GroupGroupRatio2JSONString(),
		"TopupGroupRatio":                common.TopupGroupRatio2JSONString(),
		"UserUsableGroups":               setting.UserUsableGroups2JSONString(),
		"AutoGroups":                     setting.AutoGroups2JsonString(),
		"ModelRequestRateLimitGroup":     setting.ModelRequestRateLimitGroup2JSONString(),
		groupSpecialUsableGroupOptionKey: ratio_setting.GetGroupRatioSetting().GroupSpecialUsableGroup.MarshalJSONString(),
	}
}

func renameGroupOptionValues(previous map[string]string, oldName, newName string) (map[string]string, error) {
	renamed := make(map[string]string, len(previous))
	for key, value := range previous {
		renamed[key] = value
	}

	var err error
	if renamed["GroupRatio"], err = renameJSONMapKey[float64](renamed["GroupRatio"], oldName, newName); err != nil {
		return nil, err
	}
	if renamed["TopupGroupRatio"], err = renameJSONMapKey[float64](renamed["TopupGroupRatio"], oldName, newName); err != nil {
		return nil, err
	}
	if renamed["UserUsableGroups"], err = renameJSONMapKey[string](renamed["UserUsableGroups"], oldName, newName); err != nil {
		return nil, err
	}
	if renamed["ModelRequestRateLimitGroup"], err = renameJSONMapKey[[2]int](renamed["ModelRequestRateLimitGroup"], oldName, newName); err != nil {
		return nil, err
	}
	if renamed["GroupGroupRatio"], err = renameJSONNestedMapKey[float64](renamed["GroupGroupRatio"], oldName, newName); err != nil {
		return nil, err
	}
	if renamed[groupSpecialUsableGroupOptionKey], err = renameGroupSpecialUsableGroup(
		renamed[groupSpecialUsableGroupOptionKey], oldName, newName); err != nil {
		return nil, err
	}
	if renamed["AutoGroups"], err = renameAutoGroupsJSON(renamed["AutoGroups"], oldName, newName); err != nil {
		return nil, err
	}
	return renamed, nil
}

// renameJSONMapKey 改写 map[分组名]V 这类配置的键；没有旧键时原样返回。
func renameJSONMapKey[V any](rawJSON, oldName, newName string) (string, error) {
	values := make(map[string]V)
	if err := common.UnmarshalJsonStr(rawJSON, &values); err != nil {
		return "", err
	}
	if _, ok := values[oldName]; !ok {
		return rawJSON, nil
	}
	values[newName] = values[oldName]
	delete(values, oldName)
	jsonBytes, err := common.Marshal(values)
	if err != nil {
		return "", err
	}
	return string(jsonBytes), nil
}

// renameJSONNestedMapKey 改写 map[分组名]map[分组名]V 这类配置的外层与内层键。
func renameJSONNestedMapKey[V any](rawJSON, oldName, newName string) (string, error) {
	values := make(map[string]map[string]V)
	if err := common.UnmarshalJsonStr(rawJSON, &values); err != nil {
		return "", err
	}

	renamed := make(map[string]map[string]V, len(values))
	changed := false
	for outer, inner := range values {
		renamedInner := make(map[string]V, len(inner))
		for key, value := range inner {
			if key == oldName {
				renamedInner[newName] = value
				changed = true
				continue
			}
			renamedInner[key] = value
		}
		if outer == oldName {
			renamed[newName] = renamedInner
			changed = true
			continue
		}
		renamed[outer] = renamedInner
	}
	if !changed {
		return rawJSON, nil
	}
	jsonBytes, err := common.Marshal(renamed)
	if err != nil {
		return "", err
	}
	return string(jsonBytes), nil
}

// renameGroupSpecialUsableGroup 改写「分组特殊可用分组」配置：
// 外层键是用户分组，内层键是 "-:分组" / "+:分组" / "分组"。
func renameGroupSpecialUsableGroup(rawJSON, oldName, newName string) (string, error) {
	values := make(map[string]map[string]string)
	if err := common.UnmarshalJsonStr(rawJSON, &values); err != nil {
		return "", err
	}

	renamed := make(map[string]map[string]string, len(values))
	changed := false
	for outer, inner := range values {
		renamedInner := make(map[string]string, len(inner))
		for key, value := range inner {
			renamedKey := renameSpecialUsableGroupKey(key, oldName, newName)
			if renamedKey != key {
				changed = true
			}
			renamedInner[renamedKey] = value
		}
		if outer == oldName {
			renamed[newName] = renamedInner
			changed = true
			continue
		}
		renamed[outer] = renamedInner
	}
	if !changed {
		return rawJSON, nil
	}
	jsonBytes, err := common.Marshal(renamed)
	if err != nil {
		return "", err
	}
	return string(jsonBytes), nil
}

func renameSpecialUsableGroupKey(key, oldName, newName string) string {
	if specialUsableGroupTarget(key) != oldName {
		return key
	}
	for _, prefix := range []string{"-:", "+:"} {
		if strings.HasPrefix(key, prefix) {
			return prefix + newName
		}
	}
	return newName
}

// specialUsableGroupTarget 去掉 "-:" / "+:" 前缀，得到内层键实际指向的分组名。
func specialUsableGroupTarget(key string) string {
	for _, prefix := range []string{"-:", "+:"} {
		if after, ok := strings.CutPrefix(key, prefix); ok {
			return after
		}
	}
	return key
}

// renameAutoGroupsJSON 改写自动分组列表，同时去重（改名后可能与已有名字重复）。
func renameAutoGroupsJSON(rawJSON, oldName, newName string) (string, error) {
	var groups []string
	if err := common.UnmarshalJsonStr(rawJSON, &groups); err != nil {
		return "", err
	}

	changed := false
	renamed := make([]string, 0, len(groups))
	for _, group := range groups {
		if group == oldName {
			group = newName
			changed = true
		}
		if slices.Contains(renamed, group) {
			continue
		}
		renamed = append(renamed, group)
	}
	if !changed {
		return rawJSON, nil
	}
	jsonBytes, err := common.Marshal(renamed)
	if err != nil {
		return "", err
	}
	return string(jsonBytes), nil
}

// groupNameInUse 判断新名字是否已经被任意以分组名为键的配置占用。
func groupNameInUse(name string) bool {
	if ratio_setting.ContainsGroupRatio(name) {
		return true
	}
	if _, ok := setting.GetUserUsableGroupsCopy()[name]; ok {
		return true
	}
	if slices.Contains(setting.GetAutoGroups(), name) {
		return true
	}
	if _, ok := common.GetTopupGroupRatioCopy()[name]; ok {
		return true
	}
	if _, ok := setting.GetModelRequestRateLimitGroupCopy()[name]; ok {
		return true
	}

	groupRatioSetting := ratio_setting.GetGroupRatioSetting()
	for userGroup, inner := range groupRatioSetting.GroupGroupRatio.ReadAll() {
		if userGroup == name {
			return true
		}
		if _, ok := inner[name]; ok {
			return true
		}
	}
	for userGroup, inner := range groupRatioSetting.GroupSpecialUsableGroup.ReadAll() {
		if userGroup == name {
			return true
		}
		for key := range inner {
			if specialUsableGroupTarget(key) == name {
				return true
			}
		}
	}
	return false
}
