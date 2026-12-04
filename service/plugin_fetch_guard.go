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
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
)

// pluginFetchGuard 在请求时重新校验每个由插件驱动的出站目标，
// 拒绝私有、回环、链路本地等非公网地址，
// 除非目标就是渠道自己的 base URL
// （由管理员显式配置）。
//
// 之所以需要这层校验，是因为 meta.allowedHosts 由插件自己编写：
// URL 层校验只能比对主机字符串，插件只要声明 "169.254.169.254"，
// 或声明一个解析到 10.0.0.0/8 的域名，就能蒙混过关。
// 该校验补上了这一缺口，连字符串比较无法看到的
// DNS 解析结果也一并检查。
type pluginFetchGuard struct {
	inner         http.RoundTripper
	allowHostName string
	// internalDeployment 在渠道 base URL 本身就是私有或本地地址时置位：
	// 此时整个网关都在与内网通信，
	// 访问内网目标并不构成越权。
	internalDeployment bool
}

func (g *pluginFetchGuard) RoundTrip(req *http.Request) (*http.Response, error) {
	host := strings.TrimSuffix(strings.ToLower(req.URL.Hostname()), ".")
	if host == "" {
		return nil, fmt.Errorf("plugin fetch URL has no host")
	}
	if !g.internalDeployment && (g.allowHostName == "" || !strings.EqualFold(host, g.allowHostName)) {
		if ip := net.ParseIP(host); ip != nil {
			if common.IsPrivateOrSpecialIP(ip) {
				return nil, g.deny(req, host, ip.String())
			}
		} else {
			addrs, err := net.DefaultResolver.LookupIPAddr(req.Context(), host)
			if err != nil {
				return nil, fmt.Errorf("plugin fetch: resolve %s: %w", host, err)
			}
			for _, addr := range addrs {
				if common.IsPrivateOrSpecialIP(addr.IP) {
					return nil, g.deny(req, host, addr.IP.String())
				}
			}
		}
	}
	return g.inner.RoundTrip(req)
}

func (g *pluginFetchGuard) deny(req *http.Request, host, ip string) error {
	logger.LogWarn(req.Context(), "task_plugin subsystem=fetch event=blocked reason=private_target host=%q ip=%q method=%q",
		host, ip, req.Method)
	return fmt.Errorf("plugin fetch to %s (%s) is not allowed: private or local destinations are blocked", host, ip)
}

// newPluginFetchClient 包装 base：除 baseURL 的主机外，其他主机的请求
// 一旦解析到私有或本地地址就会被拒绝。
func newPluginFetchClient(base *http.Client, baseURL string) *http.Client {
	if base == nil {
		base = http.DefaultClient
	}
	inner := base.Transport
	if inner == nil {
		inner = http.DefaultTransport
	}
	allow := ""
	if parsed, err := url.Parse(strings.TrimSpace(baseURL)); err == nil {
		allow = strings.TrimSuffix(strings.ToLower(parsed.Hostname()), ".")
	}
	client := *base
	client.Transport = &pluginFetchGuard{
		inner:              inner,
		allowHostName:      allow,
		internalDeployment: allow != "" && isNonPublicHostName(allow),
	}
	return &client
}

// isNonPublicHostName 判断 host 是否为本地名称或字面量私有地址，
// 与 pkg/jsplugin 中的 URL 层校验保持一致。
func isNonPublicHostName(host string) bool {
	h := strings.Trim(strings.ToLower(host), "[]")
	switch {
	case h == "" || h == "localhost" || strings.HasSuffix(h, ".localhost"),
		strings.HasSuffix(h, ".local"), strings.HasSuffix(h, ".internal"),
		strings.HasSuffix(h, ".home.arpa"):
		return true
	}
	if ip := net.ParseIP(h); ip != nil {
		return common.IsPrivateOrSpecialIP(ip)
	}
	return false
}
