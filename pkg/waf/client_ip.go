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
	"net"
	"net/netip"
	"strings"
)

// ResolveClientIP 决定 WAF 以哪个地址作为客户端 IP。
//
// 生产是 nginx 反代到容器：对端是回环/内网地址，此时读 nginx 写入的
// X-Real-IP（nginx 用 $remote_addr 覆盖，客户端伪造无效）。如果对端是公网
// 地址，说明有人直连源站，此时一律用 TCP 对端地址，忽略任何客户端可伪造的
// 转发头，避免绕过 IP 黑名单或伪造白名单。
func ResolveClientIP(remoteAddr, xRealIP, ginClientIP string) string {
	peer, ok := parseRemoteAddr(remoteAddr)
	if !ok {
		return ginClientIP
	}
	if peer.IsLoopback() || peer.IsPrivate() || peer.IsLinkLocalUnicast() {
		if addr, ok := parseIP(xRealIP); ok {
			return addr.String()
		}
		return ginClientIP
	}
	return peer.String()
}

func parseRemoteAddr(remoteAddr string) (netip.Addr, bool) {
	remoteAddr = strings.TrimSpace(remoteAddr)
	if remoteAddr == "" {
		return netip.Addr{}, false
	}
	if host, _, err := net.SplitHostPort(remoteAddr); err == nil {
		return parseIP(host)
	}
	return parseIP(strings.Trim(remoteAddr, "[]"))
}
