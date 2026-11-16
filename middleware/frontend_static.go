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

// ServeFrontendIndexPage serves the dashboard shell for client-side routes. The
// page is a single build artifact: identical for the whole process lifetime and
// different after every deploy. no-cache makes browsers revalidate on every
// navigation, and the content-derived weak ETag turns those revalidations into
// an empty 304 instead of re-sending the document.
func ServeFrontendIndexPage(c *gin.Context, indexPage []byte, etag string) {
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
		// A 304 carries no body. The gzip middleware still announces
		// Content-Encoding for the representation, which is what RFC 9110
		// asks of a 304, so the headers stay as they are.
		c.Status(http.StatusNotModified)
		return
	}
	c.Data(http.StatusOK, "text/html; charset=utf-8", indexPage)
}
