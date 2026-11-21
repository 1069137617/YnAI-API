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

// pluginFetchGuard re-checks every plugin-driven outbound destination at
// request time and refuses private, loopback, link-local or otherwise
// non-public addresses unless the destination is the channel's own base URL
// (which an administrator configured explicitly).
//
// It exists because meta.allowedHosts is authored by the plugin itself: URL
// level checks can only compare host strings, so a plugin that declares
// "169.254.169.254" or a name that resolves into 10.0.0.0/8 would otherwise
// pass. The guard closes that gap, including the DNS answer, which the string
// comparison cannot see.
type pluginFetchGuard struct {
	inner         http.RoundTripper
	allowHostName string
	// internalDeployment is set when the channel's base URL is itself a
	// private or local address: the whole gateway talks to an internal
	// network, so internal targets are not an escalation there.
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

// newPluginFetchClient wraps base so that every request to a host other than
// baseURL's host is refused when it resolves into private or local space.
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

// isNonPublicHostName reports whether host is a local name or a literal
// private address, matching the URL level check in pkg/jsplugin.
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
