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
package waf

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/netip"
	"regexp"
	"strings"

	"github.com/QuantumNous/new-api/common"
)

const (
	ConditionFieldPath   = "path"
	ConditionFieldQuery  = "query"
	ConditionFieldUA     = "ua"
	ConditionFieldHeader = "header"
	ConditionFieldBody   = "body"
	ConditionFieldIP     = "ip"

	OperatorContains = "contains"
	OperatorPrefix   = "prefix"
	OperatorSuffix   = "suffix"
	OperatorEquals   = "equals"
	OperatorRegex    = "regex"
	OperatorCIDR     = "cidr"

	maxCustomRules       = 200
	maxCustomConditions  = 3
	maxConditionValueLen = 512
	maxCustomNameLen     = 64
	maxHeaderNameLen     = 128
)

// Condition 是运营自定义规则中的一个判断条件。字符串操作符不区分大小写，
// 正则则保留作者自己写的标志。
type Condition struct {
	Field      string `json:"field"`
	Operator   string `json:"operator"`
	Value      string `json:"value"`
	HeaderName string `json:"header_name,omitempty"`
}

// CustomRule 是由 1~3 个条件组成的自定义拦截/观察规则。
type CustomRule struct {
	Id         string      `json:"id"`
	Name       string      `json:"name"`
	Enabled    bool        `json:"enabled"`
	Action     string      `json:"action"`
	Match      string      `json:"match"`
	Methods    []string    `json:"methods,omitempty"`
	Conditions []Condition `json:"conditions"`
}

type compiledCondition struct {
	condition Condition
	regex     *regexp.Regexp
	prefix    netip.Prefix
}

type compiledRule struct {
	rule       CustomRule
	methods    map[string]struct{}
	conditions []compiledCondition
	hasBody    bool
}

func customRuleID(id string) string {
	return "custom:" + id
}

var allowedConditionFields = map[string]struct{}{
	ConditionFieldPath:   {},
	ConditionFieldQuery:  {},
	ConditionFieldUA:     {},
	ConditionFieldHeader: {},
	ConditionFieldBody:   {},
	ConditionFieldIP:     {},
}

var allowedOperators = map[string]struct{}{
	OperatorContains: {},
	OperatorPrefix:   {},
	OperatorSuffix:   {},
	OperatorEquals:   {},
	OperatorRegex:    {},
	OperatorCIDR:     {},
}

var allowedMethods = map[string]struct{}{
	http.MethodGet:     {},
	http.MethodPost:    {},
	http.MethodPut:     {},
	http.MethodPatch:   {},
	http.MethodDelete:  {},
	http.MethodHead:    {},
	http.MethodOptions: {},
}

// NormalizeCustomRules 去除各字段空白、补默认 action/match/methods，并在
// id 缺失或重复时生成一个稳定的随机 id。
func NormalizeCustomRules(rules []CustomRule) []CustomRule {
	out := make([]CustomRule, 0, len(rules))
	seen := make(map[string]struct{}, len(rules))
	for _, rule := range rules {
		normalized := CustomRule{
			Id:         strings.TrimSpace(rule.Id),
			Name:       strings.TrimSpace(rule.Name),
			Enabled:    rule.Enabled,
			Action:     strings.ToLower(strings.TrimSpace(rule.Action)),
			Match:      strings.ToLower(strings.TrimSpace(rule.Match)),
			Methods:    make([]string, 0, len(rule.Methods)),
			Conditions: make([]Condition, 0, len(rule.Conditions)),
		}
		if normalized.Action == "" {
			normalized.Action = ActionBlock
		}
		if normalized.Match == "" {
			normalized.Match = "any"
		}
		if normalized.Id == "" || !validRuleID(normalized.Id) {
			normalized.Id = newCustomRuleID()
		}
		for {
			if _, exists := seen[normalized.Id]; !exists {
				break
			}
			normalized.Id = newCustomRuleID()
		}
		seen[normalized.Id] = struct{}{}
		for _, method := range rule.Methods {
			method = strings.ToUpper(strings.TrimSpace(method))
			if method != "" {
				normalized.Methods = append(normalized.Methods, method)
			}
		}
		for _, condition := range rule.Conditions {
			normalized.Conditions = append(normalized.Conditions, Condition{
				Field:      strings.ToLower(strings.TrimSpace(condition.Field)),
				Operator:   strings.ToLower(strings.TrimSpace(condition.Operator)),
				Value:      strings.TrimSpace(condition.Value),
				HeaderName: http.CanonicalHeaderKey(strings.TrimSpace(condition.HeaderName)),
			})
		}
		out = append(out, normalized)
	}
	return out
}

func validRuleID(id string) bool {
	if len(id) == 0 || len(id) > 64 {
		return false
	}
	for _, char := range id {
		switch {
		case char >= 'a' && char <= 'z':
		case char >= 'A' && char <= 'Z':
		case char >= '0' && char <= '9':
		case char == '_' || char == '-':
		default:
			return false
		}
	}
	return true
}

func newCustomRuleID() string {
	buf := make([]byte, 6)
	if _, err := rand.Read(buf); err != nil {
		return "cr_" + common.GetRandomString(12)
	}
	return "cr_" + hex.EncodeToString(buf)
}

// ValidateCustomRules 拒绝运行时会静默丢弃的规则，让运营在保存时就知道写错
// 了，而不是等攻击漏过之后才发现。
func ValidateCustomRules(rules []CustomRule) error {
	if len(rules) > maxCustomRules {
		return fmt.Errorf("at most %d custom rules are allowed", maxCustomRules)
	}
	for index, rule := range rules {
		label := rule.Name
		if label == "" {
			label = fmt.Sprintf("#%d", index+1)
		}
		if strings.TrimSpace(rule.Name) == "" || len(rule.Name) > maxCustomNameLen {
			return fmt.Errorf("custom rule %s needs a name of at most %d characters", label, maxCustomNameLen)
		}
		if rule.Action != ActionBlock && rule.Action != ActionMonitor {
			return fmt.Errorf("custom rule %s has an invalid action", label)
		}
		if rule.Match != "any" && rule.Match != "all" {
			return fmt.Errorf("custom rule %s must match any or all conditions", label)
		}
		for _, method := range rule.Methods {
			if _, ok := allowedMethods[method]; !ok {
				return fmt.Errorf("custom rule %s uses unsupported method %s", label, method)
			}
		}
		if len(rule.Conditions) == 0 || len(rule.Conditions) > maxCustomConditions {
			return fmt.Errorf("custom rule %s needs between 1 and %d conditions", label, maxCustomConditions)
		}
		for _, condition := range rule.Conditions {
			if _, ok := allowedConditionFields[condition.Field]; !ok {
				return fmt.Errorf("custom rule %s uses unsupported field %s", label, condition.Field)
			}
			if _, ok := allowedOperators[condition.Operator]; !ok {
				return fmt.Errorf("custom rule %s uses unsupported operator %s", label, condition.Operator)
			}
			if condition.Value == "" || len(condition.Value) > maxConditionValueLen {
				return fmt.Errorf("custom rule %s needs a condition value of at most %d characters", label, maxConditionValueLen)
			}
			if condition.Field == ConditionFieldHeader && (condition.HeaderName == "" || len(condition.HeaderName) > maxHeaderNameLen) {
				return fmt.Errorf("custom rule %s needs a header name", label)
			}
			if condition.Operator == OperatorCIDR && condition.Field != ConditionFieldIP {
				return fmt.Errorf("custom rule %s can only use cidr on the ip field", label)
			}
			if condition.Operator == OperatorCIDR {
				if _, err := netip.ParsePrefix(condition.Value); err != nil {
					return fmt.Errorf("custom rule %s has an invalid cidr %s", label, condition.Value)
				}
			}
			if condition.Operator == OperatorRegex {
				if _, err := regexp.Compile(condition.Value); err != nil {
					return fmt.Errorf("custom rule %s has an invalid regular expression", label)
				}
			}
		}
	}
	return nil
}

// ValidateIPList 解析并规范化地址/CIDR，返回规范形式，保证落库配置和运行时
// 使用同一份值。
func ValidateIPList(values []string) ([]string, error) {
	if len(values) > 5000 {
		return nil, fmt.Errorf("at most 5000 addresses are allowed per list")
	}
	out := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if prefix, err := netip.ParsePrefix(value); err == nil {
			canonical := prefix.Masked().String()
			if _, ok := seen[canonical]; !ok {
				seen[canonical] = struct{}{}
				out = append(out, canonical)
			}
			continue
		}
		addr, err := netip.ParseAddr(value)
		if err != nil {
			return nil, fmt.Errorf("invalid address or CIDR: %s", value)
		}
		canonical := addr.Unmap().String()
		if _, ok := seen[canonical]; !ok {
			seen[canonical] = struct{}{}
			out = append(out, canonical)
		}
	}
	return out, nil
}

func compileCustomRule(rule CustomRule) (compiledRule, bool) {
	compiled := compiledRule{rule: rule, methods: make(map[string]struct{}, len(rule.Methods))}
	for _, method := range rule.Methods {
		compiled.methods[strings.ToUpper(strings.TrimSpace(method))] = struct{}{}
	}
	for _, condition := range rule.Conditions {
		item := compiledCondition{condition: condition}
		switch condition.Operator {
		case OperatorRegex:
			re, err := regexp.Compile(condition.Value)
			if err != nil {
				return compiledRule{}, false
			}
			item.regex = re
		case OperatorCIDR:
			prefix, err := netip.ParsePrefix(condition.Value)
			if err != nil {
				return compiledRule{}, false
			}
			item.prefix = prefix.Masked()
		}
		if condition.Field == ConditionFieldBody {
			compiled.hasBody = true
		}
		compiled.conditions = append(compiled.conditions, item)
	}
	if len(compiled.conditions) == 0 {
		return compiledRule{}, false
	}
	return compiled, true
}

func (r compiledRule) matchesMethod(method string) bool {
	if len(r.methods) == 0 {
		return true
	}
	_, ok := r.methods[strings.ToUpper(method)]
	return ok
}

// match 返回命中的文本、命中的字段以及是否命中。match=all 要求所有条件都
// 命中；match=any 则第一个命中即返回。
func (r compiledRule) match(req *http.Request, view requestView, body []byte) (string, string, bool) {
	if !r.rule.Enabled || len(r.conditions) == 0 {
		return "", "", false
	}
	requireAll := r.rule.Match == "all"
	firstMatched, firstField := "", ""
	for _, condition := range r.conditions {
		matched, ok := condition.matches(req, view, body)
		if ok {
			if firstMatched == "" {
				firstMatched, firstField = matched, condition.condition.Field
			}
			if !requireAll {
				return matched, condition.condition.Field, true
			}
			continue
		}
		if requireAll {
			return "", "", false
		}
	}
	if requireAll {
		return firstMatched, firstField, true
	}
	return "", "", false
}

func (c compiledCondition) matches(req *http.Request, view requestView, body []byte) (string, bool) {
	field := c.condition.Field
	value := ""
	switch field {
	case ConditionFieldPath:
		value = view.path
	case ConditionFieldQuery:
		value = view.query
	case ConditionFieldUA:
		value = view.ua
	case ConditionFieldHeader:
		value = strings.Join(req.Header.Values(c.condition.HeaderName), " ")
	case ConditionFieldBody:
		if body == nil {
			return "", false
		}
		value = string(body)
	case ConditionFieldIP:
		if !view.ip.IsValid() {
			return "", false
		}
		value = view.ip.String()
	default:
		return "", false
	}
	switch c.condition.Operator {
	case OperatorCIDR:
		if !view.ip.IsValid() {
			return "", false
		}
		if c.prefix.Contains(view.ip) {
			return value, true
		}
	case OperatorRegex:
		if c.regex != nil {
			if matched := c.regex.FindString(value); matched != "" {
				return matched, true
			}
		}
	case OperatorContains:
		if strings.Contains(strings.ToLower(value), strings.ToLower(c.condition.Value)) {
			return c.condition.Value, true
		}
	case OperatorPrefix:
		if strings.HasPrefix(strings.ToLower(value), strings.ToLower(c.condition.Value)) {
			return c.condition.Value, true
		}
	case OperatorSuffix:
		if strings.HasSuffix(strings.ToLower(value), strings.ToLower(c.condition.Value)) {
			return c.condition.Value, true
		}
	case OperatorEquals:
		if strings.EqualFold(value, c.condition.Value) {
			return c.condition.Value, true
		}
	}
	return "", false
}
