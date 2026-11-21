package jsplugin

import (
	"fmt"
	"net"
	"net/url"
	"strings"

	"github.com/QuantumNous/new-api/common"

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
	// A public base URL means the channel is an internet upstream: a plugin
	// must not reach private or local space from there, no matter what it
	// lists in meta.allowedHosts (the plugin authors that list). A channel
	// whose base URL is itself private runs on an internal deployment, where
	// the administrator's allowlist is the only meaningful boundary.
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

// HostIsBaseHost reports whether requestURL addresses the same host name as
// baseURL, ignoring scheme and port. Callers use it to decide whether a
// request may carry the channel's credentials: those only ever go to the
// administrator-configured base URL, never to a plugin-declared host.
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

// credentialHeaderNames are the headers that carry an upstream credential. A
// request to a host other than the channel base URL must not carry them: a
// plugin could otherwise list its own host in meta.allowedHosts and exfiltrate
// the channel key with a single utils.fetch call.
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

// ScrubCredentialHeaders returns a copy of headers without the credential
// headers above. It is applied when the destination is not the channel base
// URL so that a plugin-declared host can never receive the channel key.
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

// isLocalHostName reports whether host is a name that always addresses the
// machine itself or a well-known internal endpoint.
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

// isNonPublicHost reports whether host is a private/loopback/link-local IP
// literal or a local host name.
func isNonPublicHost(host string) bool {
	h := strings.TrimSpace(host)
	h = strings.TrimPrefix(strings.TrimSuffix(h, "]"), "[")
	if isLocalHostName(h) {
		return true
	}
	if ip := net.ParseIP(h); ip != nil {
		return common.IsPrivateOrSpecialIP(ip)
	}
	return false
}
