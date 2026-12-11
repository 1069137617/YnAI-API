package middleware

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/QuantumNous/new-api/common"
	ginGzip "github.com/gin-contrib/gzip"
	"github.com/gin-contrib/static"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type countingFrontendFS struct {
	static.ServeFileSystem
	opens atomic.Int32
}

func (f *countingFrontendFS) Open(name string) (http.File, error) {
	f.opens.Add(1)
	return f.ServeFileSystem.Open(name)
}

func performFrontendRequest(router http.Handler, method, target, acceptEncoding string) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(method, target, nil)
	if acceptEncoding != "" {
		request.Header.Set("Accept-Encoding", acceptEncoding)
	}
	router.ServeHTTP(recorder, request)
	return recorder
}

func TestServeFrontendFilesCompressesEachFileOnce(t *testing.T) {
	gin.SetMode(gin.TestMode)
	frontendDir := t.TempDir()
	script := []byte(strings.Repeat("export const answer = 42;\n", 400))
	image := []byte("\x89PNG\r\n\x1a\nnot-really-an-image")
	require.NoError(t, os.MkdirAll(filepath.Join(frontendDir, "static", "js"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(frontendDir, "static", "js", "app.js"), script, 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(frontendDir, "logo.png"), image, 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(frontendDir, "index.html"), []byte("<html></html>"), 0o644))
	frontendFS := &countingFrontendFS{ServeFileSystem: static.LocalFile(frontendDir, false)}

	router := gin.New()
	router.NoRoute(ServeFrontendFiles(frontendFS), func(c *gin.Context) {
		c.String(http.StatusTeapot, "fallback")
	})

	plain := performFrontendRequest(router, http.MethodGet, "/static/js/app.js", "")
	require.Equal(t, http.StatusOK, plain.Code)
	assert.Empty(t, plain.Header().Get("Content-Encoding"))
	assert.Equal(t, script, plain.Body.Bytes())
	frontendFS.opens.Store(0)

	responses := make([]*httptest.ResponseRecorder, 8)
	var wg sync.WaitGroup
	for i := range responses {
		wg.Go(func() {
			responses[i] = performFrontendRequest(router, http.MethodGet, "/static/js/app.js", "gzip, deflate, br")
		})
	}
	wg.Wait()
	for _, response := range responses {
		require.Equal(t, http.StatusOK, response.Code)
		assert.Equal(t, "gzip", response.Header().Get("Content-Encoding"))
		assert.Equal(t, "Accept-Encoding", response.Header().Get("Vary"))
		assert.Equal(t, plain.Header().Get("Content-Type"), response.Header().Get("Content-Type"))
		assert.Equal(t, strconv.Itoa(response.Body.Len()), response.Header().Get("Content-Length"))
		assert.Equal(t, responses[0].Body.Bytes(), response.Body.Bytes())
	}
	reader, err := gzip.NewReader(bytes.NewReader(responses[0].Body.Bytes()))
	require.NoError(t, err)
	decoded, err := io.ReadAll(reader)
	require.NoError(t, err)
	assert.Equal(t, script, decoded)

	head := performFrontendRequest(router, http.MethodHead, "/static/js/app.js", "gzip")
	assert.Equal(t, http.StatusOK, head.Code)
	assert.Equal(t, "gzip", head.Header().Get("Content-Encoding"))
	assert.Equal(t, strconv.Itoa(responses[0].Body.Len()), head.Header().Get("Content-Length"))
	assert.Empty(t, head.Body.Bytes())
	assert.Equal(t, int32(1), frontendFS.opens.Load(), "the file must be read and compressed once")

	png := performFrontendRequest(router, http.MethodGet, "/logo.png", "gzip")
	assert.Equal(t, http.StatusOK, png.Code)
	assert.Empty(t, png.Header().Get("Content-Encoding"))
	assert.Equal(t, image, png.Body.Bytes())

	index := performFrontendRequest(router, http.MethodGet, "/index.html", "gzip")
	assert.Equal(t, http.StatusMovedPermanently, index.Code)
	assert.Equal(t, "./", index.Header().Get("Location"))

	missing := performFrontendRequest(router, http.MethodGet, "/static/js/missing.js", "gzip")
	assert.Equal(t, http.StatusTeapot, missing.Code)
	assert.Equal(t, "fallback", missing.Body.String())
}

func TestServeFrontendFilesCachesContentHashedFilesForAYear(t *testing.T) {
	gin.SetMode(gin.TestMode)
	frontendDir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(frontendDir, "static", "js"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(frontendDir, "static", "js", "index.eef56a3f89.js"), []byte("export {};\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(frontendDir, "static", "js", "96047.8b7183356c.js.LICENSE.txt"), []byte("license\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(frontendDir, "logo.png"), []byte("\x89PNG\r\n\x1a\n"), 0o644))
	frontendFS := static.LocalFile(frontendDir, false)

	router := gin.New()
	router.NoRoute(
		Cache(),
		ServeFrontendFiles(frontendFS),
		func(c *gin.Context) { c.String(http.StatusTeapot, "fallback") },
	)

	for _, acceptEncoding := range []string{"", "gzip"} {
		hashed := performFrontendRequest(router, http.MethodGet, "/static/js/index.eef56a3f89.js", acceptEncoding)
		assert.Equal(t, http.StatusOK, hashed.Code)
		assert.Equal(t, "public, max-age=31536000, immutable", hashed.Header().Get("Cache-Control"))

		// 分块的 source map / license 文件同样带内容哈希。
		license := performFrontendRequest(router, http.MethodGet, "/static/js/96047.8b7183356c.js.LICENSE.txt", acceptEncoding)
		assert.Equal(t, http.StatusOK, license.Code)
		assert.Equal(t, "public, max-age=31536000, immutable", license.Header().Get("Cache-Control"))

		// 固定文件名的资源换图后必须能尽快生效，不能跟哈希文件同等待遇。
		unhashed := performFrontendRequest(router, http.MethodGet, "/logo.png", acceptEncoding)
		assert.Equal(t, http.StatusOK, unhashed.Code)
		assert.Equal(t, "public, max-age=3600", unhashed.Header().Get("Cache-Control"))
	}
}

func TestServeFrontendIndexPageAnswersConditionalRequests(t *testing.T) {
	gin.SetMode(gin.TestMode)
	page := []byte("<!doctype html><title>dashboard</title>")
	etag := common.ETagFor("web-index", string(page))

	router := gin.New()
	router.NoRoute(func(c *gin.Context) {
		ServeFrontendIndexPage(c, page, etag)
	})

	full := performFrontendRequest(router, http.MethodGet, "/security", "")
	assert.Equal(t, http.StatusOK, full.Code)
	assert.Equal(t, page, full.Body.Bytes())
	assert.Equal(t, "no-cache", full.Header().Get("Cache-Control"))
	assert.Equal(t, etag, full.Header().Get("ETag"))
	// 前置 nginx 若缓存这一条，就会自己回源并吃掉客户端的 If-None-Match。
	assert.Equal(t, "0", full.Header().Get("X-Accel-Expires"))

	conditional := httptest.NewRequest(http.MethodGet, "/security", nil)
	conditional.Header.Set("If-None-Match", etag)
	notModified := httptest.NewRecorder()
	router.ServeHTTP(notModified, conditional)
	assert.Equal(t, http.StatusNotModified, notModified.Code)
	assert.Empty(t, notModified.Body.Bytes())
	assert.Equal(t, "no-cache", notModified.Header().Get("Cache-Control"))

	// 换了构建（ETag 变了）就必须重新下发页面。
	stale := httptest.NewRequest(http.MethodGet, "/security", nil)
	stale.Header.Set("If-None-Match", common.ETagFor("web-index", "previous build"))
	staleRecorder := httptest.NewRecorder()
	router.ServeHTTP(staleRecorder, stale)
	assert.Equal(t, http.StatusOK, staleRecorder.Code)
	assert.Equal(t, page, staleRecorder.Body.Bytes())

	// 非 GET/HEAD 不做协商。
	for _, method := range []string{http.MethodPost, http.MethodPut} {
		request := httptest.NewRequest(method, "/security", nil)
		request.Header.Set("If-None-Match", etag)
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)
		assert.Equal(t, http.StatusOK, recorder.Code)
		assert.Equal(t, page, recorder.Body.Bytes())
	}
}

// 304 会经过 gzip 中间件，真实 net/http 服务器不会给它任何正文，只有表示头的
// Content-Encoding 会照常出现——这里用真实服务器而不是 recorder 来验证，因为
// recorder 会收下 gzip 关闭时写出的 10 字节空流。
func TestServeFrontendIndexPageNotModifiedSurvivesGzipMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)
	page := []byte("<!doctype html><title>dashboard</title>")
	etag := common.ETagFor("web-index", string(page))

	router := gin.New()
	router.NoRoute(
		ginGzip.Gzip(ginGzip.DefaultCompression),
		func(c *gin.Context) { ServeFrontendIndexPage(c, page, etag) },
	)
	server := httptest.NewServer(router)
	defer server.Close()

	request, err := http.NewRequest(http.MethodGet, server.URL+"/security", nil)
	require.NoError(t, err)
	request.Header.Set("Accept-Encoding", "gzip")
	request.Header.Set("If-None-Match", etag)
	response, err := server.Client().Do(request)
	require.NoError(t, err)
	defer response.Body.Close()

	body, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	assert.Equal(t, http.StatusNotModified, response.StatusCode)
	assert.Empty(t, body)
	assert.Empty(t, response.Header.Get("Content-Length"))
	assert.Equal(t, "no-cache", response.Header.Get("Cache-Control"))
	assert.Equal(t, etag, response.Header.Get("ETag"))
	assert.Equal(t, "Accept-Encoding", response.Header.Get("Vary"))
}

// 首页在返回前把服务端品牌注入 <head>，浏览器一解析就有真实站点名和 logo，
// 不用等 /api/status 回来再把默认品牌替换掉。
func TestServeFrontendIndexPageInjectsBrand(t *testing.T) {
	previousName, previousLogo := common.SystemName, common.Logo
	t.Cleanup(func() {
		common.SystemName, common.Logo = previousName, previousLogo
	})
	common.SystemName, common.Logo = "Test Gateway", "https://cdn.example/logo.svg"

	gin.SetMode(gin.TestMode)
	page := []byte("<html><head><title>New API</title>" + indexPageBrandMarker + "</head></html>")
	baseETag := common.ETagFor("web-index-test", string(page))
	router := gin.New()
	router.GET("/", func(c *gin.Context) { ServeFrontendIndexPage(c, page, baseETag) })

	recorder := performFrontendRequest(router, http.MethodGet, "/", "")
	require.Equal(t, http.StatusOK, recorder.Code)
	body := recorder.Body.String()
	assert.NotContains(t, body, indexPageBrandMarker, "占位注释要被换掉")
	assert.Contains(t, body, `<script>window.__YNAI_BRAND__={"systemName":"Test Gateway","logo":"https://cdn.example/logo.svg"};</script>`)

	etag := recorder.Header().Get("ETag")
	require.NotEmpty(t, etag)
	assert.NotEqual(t, baseETag, etag, "注入内容变了，ETag 必须跟着变")

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set("If-None-Match", etag)
	conditional := httptest.NewRecorder()
	router.ServeHTTP(conditional, request)
	assert.Equal(t, http.StatusNotModified, conditional.Code)
	assert.Empty(t, conditional.Body.Bytes())
}

// 页面里没有占位注释（例如测试替身）时保持原样，不能凭空改内容或 ETag。
func TestServeFrontendIndexPageWithoutMarkerKeepsBytes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	page := []byte("dashboard")
	baseETag := common.ETagFor("web-index-test", string(page))
	router := gin.New()
	router.GET("/", func(c *gin.Context) { ServeFrontendIndexPage(c, page, baseETag) })

	recorder := performFrontendRequest(router, http.MethodGet, "/", "")
	require.Equal(t, http.StatusOK, recorder.Code)
	assert.Equal(t, "dashboard", recorder.Body.String())
	assert.Equal(t, baseETag, recorder.Header().Get("ETag"))
}
