package middleware

import (
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"mime"
	"net/http"
	"path"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/QuantumNous/new-api/common"
	ginGzip "github.com/gin-contrib/gzip"
	"github.com/gin-contrib/static"
	"github.com/gin-gonic/gin"
)

// 构建产物把内容哈希写进了文件名（index.eef56a3f89.js、
// 96047.8b7183356c.js.LICENSE.txt），同一个 URL 的字节永远不变，可以长期缓存
// 且不必再回源校验。其余文件（favicon、logo、支付图标）名字是固定的，换图后
// 必须尽快让浏览器换掉，只能短缓存——它们也没有 ETag 可以协商。
var contentHashedName = regexp.MustCompile(`\.[0-9a-f]{8,}\.`)

const (
	// 一年 + immutable：浏览器连 If-None-Match 都不发。
	hashedAssetCacheControl = "public, max-age=31536000, immutable"
	// 固定文件名给一小时，够压掉导航重复下载，又能让换图当天生效。
	unhashedAssetCacheControl = "public, max-age=3600"
)

func staticCacheControl(urlPath string) string {
	if contentHashedName.MatchString(path.Base(urlPath)) {
		return hashedAssetCacheControl
	}
	return unhashedAssetCacheControl
}

// precompressedFile is the gzip encoding of one frontend build file.
type precompressedFile struct {
	once        sync.Once
	body        []byte
	contentType string
	err         error
}

// ServeFrontendFiles serves files from the embedded frontend build. The build
// never changes while the process runs, so each file is gzip-compressed once
// and the bytes are reused, instead of recompressing multi-megabyte chunks on
// every request. The cache holds at most one entry per build file. Clients
// without gzip, the image types the gzip middleware skips, directories, and
// the index.html redirect keep using http.FileServer.
func ServeFrontendFiles(frontendFS static.ServeFileSystem) gin.HandlerFunc {
	fileServer := http.FileServer(frontendFS)
	var cache sync.Map // URL path -> *precompressedFile
	return func(c *gin.Context) {
		urlPath := c.Request.URL.Path
		if !frontendFS.Exists("/", urlPath) {
			return
		}
		c.Abort()
		c.Header("Cache-Control", staticCacheControl(urlPath))
		if !strings.Contains(c.GetHeader("Accept-Encoding"), "gzip") ||
			ginGzip.DefaultExcludedExtentions.Contains(path.Ext(urlPath)) ||
			strings.HasSuffix(urlPath, "/index.html") {
			fileServer.ServeHTTP(c.Writer, c.Request)
			return
		}

		value, ok := cache.Load(urlPath)
		if !ok {
			value, _ = cache.LoadOrStore(urlPath, &precompressedFile{})
		}
		file := value.(*precompressedFile)
		file.once.Do(func() {
			f, err := frontendFS.Open(urlPath)
			if err != nil {
				file.err = err
				return
			}
			defer f.Close()
			info, err := f.Stat()
			if err != nil {
				file.err = err
				return
			}
			if info.IsDir() {
				file.err = errors.New("directory")
				return
			}
			raw, err := io.ReadAll(f)
			if err != nil {
				file.err = err
				return
			}
			var compressed bytes.Buffer
			writer := gzip.NewWriter(&compressed)
			if _, err := writer.Write(raw); err != nil {
				file.err = err
				return
			}
			if err := writer.Close(); err != nil {
				file.err = err
				return
			}
			// Match http.FileServer: extension first, then content sniffing.
			file.contentType = mime.TypeByExtension(path.Ext(urlPath))
			if file.contentType == "" {
				file.contentType = http.DetectContentType(raw)
			}
			file.body = bytes.Clone(compressed.Bytes())
		})
		if file.err != nil {
			fileServer.ServeHTTP(c.Writer, c.Request)
			return
		}

		// Range requests get the whole body; a server may ignore Range.
		header := c.Writer.Header()
		header.Set("Content-Encoding", "gzip")
		header.Set("Vary", "Accept-Encoding")
		header.Set("Content-Type", file.contentType)
		header.Set("Content-Length", strconv.Itoa(len(file.body)))
		c.Writer.WriteHeader(http.StatusOK)
		if c.Request.Method != http.MethodHead {
			_, _ = c.Writer.Write(file.body)
		}
	}
}

// indexPageBrandMarker 是 web/index.html 在 <head> 里留的占位注释。首页返回
// 前会把它换成一段同步脚本，页面一解析就能拿到真实的站点名与 logo；否则前端
// 要等 /api/status 回来才替换，先画出来的默认站点名和默认 logo 会闪一下。
const indexPageBrandMarker = "<!--YNAI_BRAND_BOOT-->"

// injectedIndexPage 是「构建产物 + 某个品牌」的一次注入结果，附带按注入内容
// 算出的弱 ETag。品牌只在后台改系统设置时变化，条目数极少。
type injectedIndexPage struct {
	page []byte
	etag string
}

var injectedIndexPages sync.Map

// injectIndexBrand 把品牌快照注入首页，并复用同一品牌键的注入结果。
// 页面里没有占位注释（测试里的假页面）或品牌为空时原样返回。
func injectIndexBrand(indexPage []byte, etag string) ([]byte, string) {
	name, logo := common.SystemName, common.Logo
	if (name == "" && logo == "") ||
		!bytes.Contains(indexPage, []byte(indexPageBrandMarker)) {
		return indexPage, etag
	}
	key := etag + "\x00" + name + "\x00" + logo
	if value, ok := injectedIndexPages.Load(key); ok {
		entry := value.(*injectedIndexPage)
		return entry.page, entry.etag
	}
	// common.Marshal 会把 < > & 转义成 \u003c 形式，写进 <script> 里是安全的。
	payload, err := common.Marshal(struct {
		SystemName string `json:"systemName"`
		Logo       string `json:"logo"`
	}{SystemName: name, Logo: logo})
	if err != nil {
		return indexPage, etag
	}
	script := append([]byte("<script>window.__YNAI_BRAND__="), payload...)
	script = append(script, []byte(";</script>")...)
	entry := &injectedIndexPage{
		page: bytes.Replace(indexPage, []byte(indexPageBrandMarker), script, 1),
		etag: common.ETagFor("web-index-brand", key),
	}
	value, _ := injectedIndexPages.LoadOrStore(key, entry)
	injected := value.(*injectedIndexPage)
	return injected.page, injected.etag
}

// ServeFrontendIndexPage 为客户端路由提供控制台外壳页。该页面是一份
// 构建产物：进程生命周期内内容不变，每次部署后才会变化。
// no-cache 让浏览器在每次导航时都重新校验，
// 由内容派生的弱 ETag 则让这些校验返回空的 304，
// 而不必重新下发整个文档。
func ServeFrontendIndexPage(c *gin.Context, indexPage []byte, etag string) {
	indexPage, etag = injectIndexBrand(indexPage, etag)
	// 品牌注入之后再按路径改写 TDK，两步都只替换各自圈定的占位，互不吞并。
	indexPage, etag = injectIndexSEO(c, indexPage, etag)
	header := c.Writer.Header()
	header.Set("Cache-Control", "no-cache")
	header.Set("ETag", etag)
	// 宝塔的 nginx 在 http{} 里 include 了带 proxy_cache 的 proxy.conf，等于全站
	// 反代都开了缓存：它会把客户端的 If-None-Match 剥掉自己回源，浏览器就永远
	// 收不到 304。X-Accel-Expires: 0 让 nginx 不缓存这一条响应，条件请求原样
	// 透传给本进程。（nginx 会消费掉这个头，不会下发到浏览器。）
	header.Set("X-Accel-Expires", "0")
	if (c.Request.Method == http.MethodGet || c.Request.Method == http.MethodHead) &&
		common.ETagMatches(c.GetHeader("If-None-Match"), etag) {
		// 304 响应没有响应体。gzip 中间件仍会为所表示的实体声明
		// Content-Encoding，这正是 RFC 9110 对 304 的要求，
		// 因此这些响应头保持原样。
		c.Status(http.StatusNotModified)
		return
	}
	c.Data(http.StatusOK, "text/html; charset=utf-8", indexPage)
}
