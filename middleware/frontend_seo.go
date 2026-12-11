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
package middleware

import (
	"bytes"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

// 前端是纯客户端渲染的单页应用，构建产物里只有一份兜底的标题与描述。若不在
// 服务端按路径改写，搜索引擎拿到的每个 URL 都是同一份 TDK：控制台、模型广场、
// 关于页被当成同一个页面，模型详情这类长尾页更是完全无法收录。这里在返回
// 外壳页之前，按请求路径把 <head> 里的 TDK、canonical、分享卡片与结构化数据
// 整块换掉，顺带给不执行 JS 的爬虫补一段 noscript 正文。
//
// 语言取站点默认（中文）：同一份 URL 只呈现一种语言，避免多语言动态服务造成
// 重复内容；真实用户的界面语言仍由前端 i18n 决定，并在路由切换时覆盖标题。
const (
	// indexPageSEOStartMarker 与 indexPageSEOEndMarker 圈出 index.html 里的
	// 兜底 TDK：两个标记之间的内容会被整块替换，标记本身也一并替换掉。
	indexPageSEOStartMarker = "<!--YNAI_SEO_START-->"
	indexPageSEOEndMarker   = "<!--YNAI_SEO_END-->"
	// indexPageNoscriptMarker 是 <body> 里预留给不执行 JS 的爬虫的正文位置。
	indexPageNoscriptMarker = "<!--YNAI_SEO_NOSCRIPT-->"
)

// seoPageMeta 是一个公开页面的服务端元信息。
type seoPageMeta struct {
	Title       string
	Description string
	Keywords    string
	// NoIndex 标出控制台、登录等不该进索引的页面。
	NoIndex bool
	// Kind 决定用哪套结构化数据：home 用 WebSite + Organization，其余用面包屑。
	Kind string
	// Breadcrumb 是面包屑里除首页以外的层级名称。
	Breadcrumb []string
}

// seoMetaForPath 按路径给出页面元信息。只有站点自己声明过的公开页面才可被
// 收录，其余一律 noindex——单页应用里未知路径最终都会渲染成 404 或登录页，
// 放进索引只是稀释站点权重。
func seoMetaForPath(urlPath, name string) seoPageMeta {
	switch urlPath {
	case "/":
		return seoPageMeta{
			Title:       joinTitle(name, "AI 大模型统一 API 中转站"),
			Description: sitePrefix(name) + "提供 OpenAI、Claude、Gemini、DeepSeek 等主流大模型的统一 API 接入：兼容 OpenAI 与 Anthropic 协议，一个密钥即可调用全部模型，按量计费，价格与用量实时可见。",
			Keywords:    "AI API 中转,大模型 API,DeepSeek API,Claude API,OpenAI 兼容,Anthropic 兼容,API 网关,模型价格,按量计费",
			Kind:        "home",
		}
	case "/pricing":
		return seoPageMeta{
			Title:       joinTitle("模型广场", "全部模型价格与可用渠道", name),
			Description: sitePrefix(name) + "汇总全部可用大模型的实时价格、上下文长度、首字延迟与缓存命中率，按量计费、价格透明，可先看价格再接入。",
			Keywords:    "模型价格,模型广场,大模型 API 价格,DeepSeek 价格,Claude 价格,Token 价格,按量计费",
			Kind:        "pricing",
			Breadcrumb:  []string{"模型广场"},
		}
	case "/rankings":
		return seoPageMeta{
			Title:       joinTitle("模型排行与性能数据", name),
			Description: sitePrefix(name) + "按真实调用量统计的模型排行，含首字延迟、可用率与缓存命中率，帮助判断哪个模型更稳、更快、更省钱。",
			Keywords:    "大模型排行,API 性能,首字延迟,缓存命中率,模型可用率,模型对比",
			Kind:        "rankings",
			Breadcrumb:  []string{"排行榜"},
		}
	case "/about":
		return seoPageMeta{
			Title:       joinTitle("关于我们", name),
			Description: sitePrefix(name) + "是一个自部署的 AI 大模型 API 中转网关，统一 OpenAI 与 Anthropic 协议，提供渠道调度、用量统计、性能监控与请求诊断能力。",
			Keywords:    "关于我们,API 中转网关,自部署网关,大模型接入,OpenAI 协议,Anthropic 协议",
			Kind:        "about",
			Breadcrumb:  []string{"关于"},
		}
	case "/user-agreement":
		return seoPageMeta{
			Title:       joinTitle("用户协议", name),
			Description: sitePrefix(name) + "的用户协议，说明服务范围、账户与充值规则、使用限制以及双方的责任边界。",
			Keywords:    "用户协议,服务条款,使用规则,账户规则",
			Kind:        "legal",
			Breadcrumb:  []string{"用户协议"},
		}
	case "/privacy-policy":
		return seoPageMeta{
			Title:       joinTitle("隐私政策", name),
			Description: sitePrefix(name) + "的隐私政策，说明会收集哪些数据、如何使用与保存，以及用户可以主张的权利。",
			Keywords:    "隐私政策,数据收集,个人信息保护,日志数据",
			Kind:        "legal",
			Breadcrumb:  []string{"隐私政策"},
		}
	}
	if model := strings.TrimPrefix(urlPath, "/pricing/"); model != urlPath {
		if model = sanitizeSEOValue(model); model != "" {
			return seoPageMeta{
				Title:       joinTitle(model, "API 价格与接入方式", name),
				Description: sitePrefix(name) + "上 " + model + " 的实时价格、可用分组与接入方式，兼容 OpenAI 协议，拿到密钥即可直接调用。",
				Keywords:    model + ",API 价格," + model + " 接入,大模型 API,OpenAI 兼容",
				Kind:        "model",
				Breadcrumb:  []string{"模型广场", model},
			}
		}
	}
	return seoPageMeta{
		Title:       joinTitle("控制台", name),
		Description: sitePrefix(name) + "的用户控制台，需要登录后访问。",
		NoIndex:     true,
		Kind:        "app",
	}
}

// normalizeSEOPath 去掉末尾斜杠，让 /pricing 与 /pricing/ 命中同一套元信息。
func normalizeSEOPath(urlPath string) string {
	if urlPath == "" {
		return "/"
	}
	if len(urlPath) > 1 {
		urlPath = strings.TrimSuffix(urlPath, "/")
		if urlPath == "" {
			return "/"
		}
	}
	return urlPath
}

// sanitizeSEOValue 清洗会写进标题的路径片段：去掉控制字符并截断，避免任意
// 路径把超长串塞进 <title>。
func sanitizeSEOValue(raw string) string {
	raw = strings.TrimSpace(raw)
	var b strings.Builder
	for _, r := range raw {
		if r >= 0x20 && r != 0x7f {
			b.WriteRune(r)
		}
	}
	out := b.String()
	if utf8.RuneCountInString(out) > 64 {
		out = string([]rune(out)[:64])
	}
	return out
}

// joinTitle 把非空片段用分隔符拼起来，站点名为空时不会留下孤立的分隔符。
func joinTitle(parts ...string) string {
	kept := make([]string, 0, len(parts))
	for _, part := range parts {
		if part = strings.TrimSpace(part); part != "" {
			kept = append(kept, part)
		}
	}
	return strings.Join(kept, " · ")
}

// sitePrefix 给描述加上站点名前缀；站点名为空时不留多余空格。
func sitePrefix(name string) string {
	if name = strings.TrimSpace(name); name == "" {
		return ""
	}
	return name + " "
}

// seoBaseURL 推断站点对外地址。宝塔的 nginx 终止 TLS 后再明文反代，因此
// 请求本身看不出协议，优先读反代头；都没有时按是否回环地址兜底。
func seoBaseURL(c *gin.Context) string {
	host := c.GetHeader("X-Forwarded-Host")
	if host == "" {
		host = c.Request.Host
	}
	scheme := c.GetHeader("X-Forwarded-Proto")
	if i := strings.IndexByte(scheme, ','); i >= 0 {
		scheme = scheme[:i]
	}
	scheme = strings.TrimSpace(scheme)
	if scheme != "http" && scheme != "https" {
		if c.Request.TLS != nil || !isLoopbackHost(host) {
			scheme = "https"
		} else {
			scheme = "http"
		}
	}
	return scheme + "://" + host
}

// isLoopbackHost 判断主机名是否只在本机可达。
func isLoopbackHost(host string) bool {
	h := host
	if strings.HasPrefix(h, "[") {
		if i := strings.IndexByte(h, ']'); i > 0 {
			h = h[1:i]
		}
	} else if i := strings.LastIndexByte(h, ':'); i >= 0 {
		h = h[:i]
	}
	switch h {
	case "127.0.0.1", "localhost", "::1":
		return true
	}
	return false
}

// absoluteURL 把相对路径拼成规范地址，路径按 URL 规则转义。
func absoluteURL(baseURL, urlPath string) string {
	return baseURL + (&url.URL{Path: urlPath}).EscapedPath()
}

// buildSEOHead 生成 <head> 里那一段 TDK、分享卡片与结构化数据。
func buildSEOHead(meta seoPageMeta, urlPath, baseURL, logo string) string {
	canonical := absoluteURL(baseURL, urlPath)
	if !strings.HasPrefix(logo, "http://") && !strings.HasPrefix(logo, "https://") && logo != "" {
		logo = absoluteURL(baseURL, logo)
	}
	robots := "index, follow, max-image-preview:large"
	if meta.NoIndex {
		robots = "noindex, nofollow"
	}

	var b strings.Builder
	b.WriteString("\n")
	b.WriteString("    <title>" + html.EscapeString(meta.Title) + "</title>\n")
	b.WriteString("    <meta name=\"description\" content=\"" + html.EscapeString(meta.Description) + "\" />\n")
	if meta.Keywords != "" {
		b.WriteString("    <meta name=\"keywords\" content=\"" + html.EscapeString(meta.Keywords) + "\" />\n")
	}
	b.WriteString("    <meta name=\"robots\" content=\"" + robots + "\" />\n")
	if !meta.NoIndex {
		b.WriteString("    <link rel=\"canonical\" href=\"" + html.EscapeString(canonical) + "\" />\n")
	}
	b.WriteString("    <meta property=\"og:type\" content=\"website\" />\n")
	b.WriteString("    <meta property=\"og:site_name\" content=\"" + html.EscapeString(common.SystemName) + "\" />\n")
	b.WriteString("    <meta property=\"og:title\" content=\"" + html.EscapeString(meta.Title) + "\" />\n")
	b.WriteString("    <meta property=\"og:description\" content=\"" + html.EscapeString(meta.Description) + "\" />\n")
	if !meta.NoIndex {
		b.WriteString("    <meta property=\"og:url\" content=\"" + html.EscapeString(canonical) + "\" />\n")
	}
	// og:image 只认位图：多数社交平台不渲染 SVG，给 SVG 反而会退化成无图卡片。
	ogImage := ""
	if logo != "" && isRasterImageURL(logo) {
		ogImage = logo
	}
	if ogImage != "" {
		b.WriteString("    <meta property=\"og:image\" content=\"" + html.EscapeString(ogImage) + "\" />\n")
		b.WriteString("    <meta name=\"twitter:card\" content=\"summary_large_image\" />\n")
	} else {
		b.WriteString("    <meta name=\"twitter:card\" content=\"summary\" />\n")
	}
	b.WriteString("    <meta name=\"twitter:title\" content=\"" + html.EscapeString(meta.Title) + "\" />\n")
	b.WriteString("    <meta name=\"twitter:description\" content=\"" + html.EscapeString(meta.Description) + "\" />\n")
	if linkedData := buildSEOLinkedData(meta, urlPath, baseURL, logo); linkedData != "" {
		b.WriteString("    <script type=\"application/ld+json\">" + linkedData + "</script>\n")
	}
	return b.String()
}

// buildSEOLinkedData 生成 JSON-LD。common.Marshal 会把 < > & 转成 \u003c 形式，
// 直接嵌进 <script> 里不会截断标签。
func buildSEOLinkedData(meta seoPageMeta, urlPath, baseURL, logo string) string {
	if meta.NoIndex {
		return ""
	}
	canonical := absoluteURL(baseURL, urlPath)
	organizationID := absoluteURL(baseURL, "/") + "#organization"
	name := common.SystemName

	var graph []map[string]any
	if meta.Kind == "home" {
		organization := map[string]any{
			"@type": "Organization",
			"@id":   organizationID,
			"name":  name,
			"url":   absoluteURL(baseURL, "/"),
		}
		if logo != "" {
			organization["logo"] = logo
		}
		graph = append(graph, organization)
		website := map[string]any{
			"@type":       "WebSite",
			"@id":         absoluteURL(baseURL, "/") + "#website",
			"url":         absoluteURL(baseURL, "/"),
			"name":        name,
			"description": meta.Description,
			"inLanguage":  "zh-CN",
			"publisher":   map[string]any{"@id": organizationID},
		}
		graph = append(graph, website)
	}
	if len(meta.Breadcrumb) > 0 {
		items := make([]map[string]any, 0, len(meta.Breadcrumb)+1)
		home := absoluteURL(baseURL, "/")
		items = append(items, map[string]any{
			"@type":    "ListItem",
			"position": 1,
			"name":     "首页",
			"item":     home,
		})
		for i, label := range meta.Breadcrumb {
			// 面包屑的中间层没有独立页面时只给名称，不给链接。
			entry := map[string]any{
				"@type":    "ListItem",
				"position": i + 2,
				"name":     label,
			}
			if i == len(meta.Breadcrumb)-1 {
				entry["item"] = canonical
			}
			items = append(items, entry)
		}
		graph = append(graph, map[string]any{
			"@type":           "BreadcrumbList",
			"@id":             canonical + "#breadcrumb",
			"itemListElement": items,
		})
	}
	if len(graph) == 0 {
		return ""
	}
	payload, err := common.Marshal(map[string]any{
		"@context": "https://schema.org",
		"@graph":   graph,
	})
	if err != nil {
		return ""
	}
	return string(payload)
}

// buildSEONoscript 给不执行 JS 的爬虫准备一段可读正文与站内导航。
func buildSEONoscript(meta seoPageMeta, urlPath, baseURL string) string {
	if meta.NoIndex {
		return ""
	}
	var b strings.Builder
	b.WriteString("<noscript>\n")
	b.WriteString("      <div style=\"max-width:44rem;margin:3rem auto;padding:0 1.25rem;line-height:1.7\">\n")
	b.WriteString("        <h1>" + html.EscapeString(meta.Title) + "</h1>\n")
	b.WriteString("        <p>" + html.EscapeString(meta.Description) + "</p>\n")
	b.WriteString("        <ul>\n")
	for _, link := range []struct{ label, path string }{
		{"首页", "/"},
		{"模型广场", "/pricing"},
		{"排行榜", "/rankings"},
		{"关于", "/about"},
		{"用户协议", "/user-agreement"},
		{"隐私政策", "/privacy-policy"},
	} {
		if link.path == urlPath {
			continue
		}
		b.WriteString("          <li><a href=\"" + html.EscapeString(absoluteURL(baseURL, link.path)) + "\">" + link.label + "</a></li>\n")
	}
	b.WriteString("        </ul>\n")
	b.WriteString("        <p>启用 JavaScript 后可获得完整交互体验。</p>\n")
	b.WriteString("      </div>\n")
	b.WriteString("    </noscript>")
	return b.String()
}

// applyIndexSEO 把页面里圈出的兜底 TDK 换成按路径算好的那一份，并填充
// noscript 正文。页面里没有标记时返回 false，调用方保持原样。
func applyIndexSEO(page []byte, meta seoPageMeta, urlPath, baseURL, logo string) ([]byte, bool) {
	start := bytes.Index(page, []byte(indexPageSEOStartMarker))
	end := bytes.Index(page, []byte(indexPageSEOEndMarker))
	if start < 0 || end <= start {
		return page, false
	}
	end += len(indexPageSEOEndMarker)
	head := buildSEOHead(meta, urlPath, baseURL, logo)
	out := make([]byte, 0, len(page)+len(head))
	out = append(out, page[:start]...)
	out = append(out, head...)
	out = append(out, page[end:]...)
	if bytes.Contains(out, []byte(indexPageNoscriptMarker)) {
		noscript := buildSEONoscript(meta, urlPath, baseURL)
		out = bytes.Replace(out, []byte(indexPageNoscriptMarker), []byte(noscript), 1)
	}
	return out, true
}

// injectIndexSEO 在品牌注入之后再按路径改写 TDK。注入结果与路径、站点名、
// 对外地址绑定，ETag 随之变化——浏览器按 URL 分别缓存，互不影响。
func injectIndexSEO(c *gin.Context, indexPage []byte, etag string) ([]byte, string) {
	urlPath := normalizeSEOPath(c.Request.URL.Path)
	baseURL := seoBaseURL(c)
	meta := seoMetaForPath(urlPath, common.SystemName)
	page, ok := applyIndexSEO(indexPage, meta, urlPath, baseURL, common.Logo)
	if !ok {
		return indexPage, etag
	}
	seoETag := common.ETagFor("web-index-seo", fmt.Sprintf("%s\x00%s\x00%s", etag, urlPath, baseURL))
	return page, seoETag
}

// isRasterImageURL 判断图片地址是不是位图（去掉查询串后按扩展名判断）。
func isRasterImageURL(rawURL string) bool {
	lower := strings.ToLower(rawURL)
	if i := strings.IndexAny(lower, "?#"); i >= 0 {
		lower = lower[:i]
	}
	switch {
	case strings.HasSuffix(lower, ".png"),
		strings.HasSuffix(lower, ".jpg"),
		strings.HasSuffix(lower, ".jpeg"),
		strings.HasSuffix(lower, ".webp"),
		strings.HasSuffix(lower, ".gif"):
		return true
	}
	return false
}

// seoSitemapEntry 是 sitemap 里一个固定公开页面及其权重。
type seoSitemapEntry struct {
	Path     string
	Priority string
}

// seoSitemapStaticPaths 与 seoMetaForPath 里可收录的路径保持一致。
var seoSitemapStaticPaths = []seoSitemapEntry{
	{"/", "1.0"},
	{"/pricing", "0.9"},
	{"/rankings", "0.7"},
	{"/about", "0.6"},
	{"/user-agreement", "0.3"},
	{"/privacy-policy", "0.3"},
}

// seoRobotsDisallow 是控制台与网关接口的路径前缀：它们要么要求登录，要么
// 只返回 JSON，抓取只会浪费爬虫预算。
var seoRobotsDisallow = []string{
	"/api/",
	"/v1/",
	"/v1beta/",
	"/mj/",
	"/pg/",
	"/assets/",
	"/dashboard",
	"/keys",
	"/usage-logs",
	"/wallet",
	"/profile",
	"/subscriptions",
	"/playground",
	"/request-processing",
	"/system-settings",
	"/system-info",
	"/users",
	"/channels",
	"/waf",
	"/setup",
	"/sign-in",
	"/sign-up",
	"/oauth",
	"/forgot-password",
	"/reset",
	"/user/reset",
}

// ServeSEORobotsTxt 告诉爬虫哪些路径不必抓，并给出本站 sitemap 的绝对地址。
func ServeSEORobotsTxt(c *gin.Context) {
	var b strings.Builder
	b.WriteString("User-agent: *\n")
	b.WriteString("Allow: /\n")
	b.WriteString("\n")
	b.WriteString("# 控制台与网关接口不对搜索引擎开放\n")
	for _, prefix := range seoRobotsDisallow {
		b.WriteString("Disallow: " + prefix + "\n")
	}
	b.WriteString("\n")
	b.WriteString("Sitemap: " + absoluteURL(seoBaseURL(c), "/sitemap.xml") + "\n")
	c.Header("Cache-Control", "public, max-age=3600")
	c.Data(http.StatusOK, "text/plain; charset=utf-8", []byte(b.String()))
}

// ServeSEOSitemapXML 列出公开页面：固定页面给高权重，模型详情页按模型数量
// 动态生成，是长尾搜索的主要入口。
func ServeSEOSitemapXML(c *gin.Context) {
	c.Header("Cache-Control", "public, max-age=600")
	c.Data(http.StatusOK, "application/xml; charset=utf-8", []byte(cachedSEOSitemap(seoBaseURL(c))))
}

// seoSitemapCache 缓存上一份站点地图：这个路径不在 WAF 与限速覆盖范围内，
// 没有缓存时每来一个抓取请求都要重拼一次全量 XML。
var seoSitemapCache struct {
	sync.Mutex
	baseURL string
	builtAt time.Time
	body    string
}

func cachedSEOSitemap(baseURL string) string {
	seoSitemapCache.Lock()
	defer seoSitemapCache.Unlock()
	if seoSitemapCache.body != "" && seoSitemapCache.baseURL == baseURL &&
		time.Since(seoSitemapCache.builtAt) < 5*time.Minute {
		return seoSitemapCache.body
	}
	names := make([]string, 0, 64)
	for _, pricing := range model.GetPricing() {
		if name := strings.TrimSpace(pricing.ModelName); name != "" {
			names = append(names, name)
		}
	}
	seoSitemapCache.baseURL = baseURL
	seoSitemapCache.builtAt = time.Now()
	seoSitemapCache.body = buildSEOSitemap(baseURL, names)
	return seoSitemapCache.body
}

// buildSEOSitemap 拼出完整的 urlset；单独成函数是为了不依赖数据库就能断言。
func buildSEOSitemap(baseURL string, modelNames []string) string {
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n")
	b.WriteString("<urlset xmlns=\"http://www.sitemaps.org/schemas/sitemap/0.9\">\n")
	writeEntry := func(path, priority, changeFreq string) {
		b.WriteString("  <url><loc>" + html.EscapeString(absoluteURL(baseURL, path)) + "</loc>")
		if changeFreq != "" {
			b.WriteString("<changefreq>" + changeFreq + "</changefreq>")
		}
		b.WriteString("<priority>" + priority + "</priority></url>\n")
	}
	for _, entry := range seoSitemapStaticPaths {
		writeEntry(entry.Path, entry.Priority, "")
	}
	for _, name := range modelNames {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		writeEntry("/pricing/"+name, "0.6", "weekly")
	}
	b.WriteString("</urlset>\n")
	return b.String()
}
