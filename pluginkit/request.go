package pluginkit

import (
	"fmt"
	"net"
	"net/url"
	"strings"

	"golang.org/x/net/http/httpguts"
)

// ValidateRequestURL prevents plugins from directing a channel credential to
// hosts other than the configured base URL or an administrator-approved host.
func ValidateRequestURL(requestURL, baseURL string, allowedHosts []string) error {
	request, err := url.Parse(requestURL)
	if err != nil || request.Scheme == "" || request.Host == "" {
		return fmt.Errorf("plugin request URL must be absolute")
	}
	base, err := url.Parse(baseURL)
	if err != nil || base.Host == "" {
		return fmt.Errorf("channel base URL is invalid")
	}
	if canonicalHost(request) == canonicalHost(base) {
		return nil
	}
	// base URL 为公网地址，说明渠道对接的是互联网上游：插件不得从那里
	// 访问私有或本地地址空间，无论它在 meta.allowedHosts 里声明了什么
	// （该列表由插件自己编写）。base URL 本身为私有地址的渠道属于内网
	// 部署，此时只有管理员配置的允许列表
	// 才是真正有意义的边界。
	if !isNonPublicHost(base.Hostname()) && isNonPublicHost(request.Hostname()) {
		return fmt.Errorf("plugin request host %q resolves to a private or local address and is not allowed", request.Host)
	}
	if hostAllowed(request, allowedHosts) {
		return nil
	}
	return fmt.Errorf("plugin request host %q is not allowed", request.Host)
}

// ValidateServiceURL checks a utils.fetch URL of a hook that runs without a
// channel: its host must be one of hosts, each `host` or `host:port`.
func ValidateServiceURL(requestURL string, hosts []string) error {
	request, err := url.Parse(requestURL)
	if err != nil || request.Scheme == "" || request.Host == "" {
		return fmt.Errorf("plugin request URL must be absolute")
	}
	if isNonPublicHost(request.Hostname()) {
		return fmt.Errorf("plugin request host %q resolves to a private or local address and is not allowed", request.Host)
	}
	if hostAllowed(request, hosts) {
		return nil
	}
	return fmt.Errorf("plugin request host %q is not allowed", request.Host)
}

func hostAllowed(request *url.URL, allowedHosts []string) bool {
	requestHost := canonicalHost(request)
	for _, allowed := range allowedHosts {
		// Parse with the request scheme so "host:443" matches an https request
		// the same way an explicit default port on the request URL does.
		allowedURL, parseErr := url.Parse(request.Scheme + "://" + strings.TrimSpace(allowed))
		if parseErr == nil && requestHost == canonicalHost(allowedURL) {
			return true
		}
	}
	return false
}

// ValidateRequestHeaders rejects plugin-chosen headers that the host
// transport owns or that change how a request is framed or proxied, and
// bounds their number and size.
func ValidateRequestHeaders(headers map[string]string) error {
	if len(headers) > 64 {
		return fmt.Errorf("at most 64 request headers are allowed")
	}
	for name, value := range headers {
		name = strings.TrimSpace(name)
		if !httpguts.ValidHeaderFieldName(name) {
			return fmt.Errorf("request header name %q is invalid", name)
		}
		if !httpguts.ValidHeaderFieldValue(value) || len(value) > 8192 {
			return fmt.Errorf("request header %q has an invalid or oversized value", name)
		}
		switch strings.ToLower(name) {
		case "host", "content-length", "accept-encoding", "connection", "proxy-connection", "keep-alive",
			"proxy-authorization", "te", "trailer", "transfer-encoding", "upgrade":
			return fmt.Errorf("request header %q is not allowed", name)
		}
	}
	return nil
}

func canonicalHost(value *url.URL) string {
	host := strings.ToLower(value.Hostname())
	port := value.Port()
	if port == "" || port == "80" && value.Scheme == "http" || port == "443" && value.Scheme == "https" {
		return host
	}
	return net.JoinHostPort(host, port)
}

// HostIsBaseHost 判断 requestURL 与 baseURL 是否指向同一主机名
// （忽略协议和端口）。调用方据此决定请求能否携带渠道凭据：
// 凭据只会发往管理员配置的 base URL，
// 绝不会发给插件声明的主机。
func HostIsBaseHost(requestURL, baseURL string) bool {
	request, err := url.Parse(strings.TrimSpace(requestURL))
	if err != nil || request.Hostname() == "" {
		return false
	}
	base, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil || base.Hostname() == "" {
		return false
	}
	return strings.EqualFold(request.Hostname(), base.Hostname())
}

// credentialHeaderNames 列出会携带上游凭据的请求头。发往渠道 base URL
// 以外主机的请求不得携带这些头：否则插件只要在 meta.allowedHosts 里
// 写上自己的主机，就能用一次 utils.fetch 调用
// 把渠道密钥外传出去。
var credentialHeaderNames = map[string]struct{}{
	"authorization":       {},
	"proxy-authorization": {},
	"x-api-key":           {},
	"api-key":             {},
	"apikey":              {},
	"x-goog-api-key":      {},
	"openai-api-key":      {},
	"x-auth-token":        {},
	"xi-api-key":          {},
	"x-rapidapi-key":      {},
	"x-rapidapi-host":     {},
	"cookie":              {},
	"anthropic-api-key":   {},
	"azure-api-key":       {},
	"x-upstream-api-key":  {},
	"x-provider-api-key":  {},
}

// ScrubCredentialHeaders 返回一份去掉上述凭据头的 headers 副本。
// 当目标不是渠道 base URL 时会调用它，
// 确保插件声明的主机永远拿不到渠道密钥。
func ScrubCredentialHeaders(headers map[string]string) map[string]string {
	if len(headers) == 0 {
		return headers
	}
	kept := make(map[string]string, len(headers))
	for name, value := range headers {
		if _, credential := credentialHeaderNames[strings.ToLower(strings.TrimSpace(name))]; credential {
			continue
		}
		kept[name] = value
	}
	if len(kept) == 0 {
		return nil
	}
	return kept
}

// isLocalHostName 判断 host 是否为始终指向本机
// 或知名内网端点的名称。
func isLocalHostName(host string) bool {
	h := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
	switch {
	case h == "" || h == "localhost" || h == "metadata" || h == "metadata.google.internal":
		return true
	case strings.HasSuffix(h, ".localhost"), strings.HasSuffix(h, ".local"),
		strings.HasSuffix(h, ".internal"), strings.HasSuffix(h, ".home.arpa"):
		return true
	}
	return false
}

// isNonPublicHost 判断 host 是否为私有/回环/链路本地 IP 字面量
// 或本地主机名。
func isNonPublicHost(host string) bool {
	h := strings.TrimSpace(host)
	h = strings.TrimPrefix(strings.TrimSuffix(h, "]"), "[")
	if isLocalHostName(h) {
		return true
	}
	if ip := net.ParseIP(h); ip != nil {
		return isPrivateOrSpecialIP(ip)
	}
	return false
}
