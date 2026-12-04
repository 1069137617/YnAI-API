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
package router

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 仪表盘页面每次导航都要回源校验，但内容没变时只回 304，别再重发整份 HTML。
func TestWebIndexRevalidatesWithWeakETag(t *testing.T) {
	gin.SetMode(gin.TestMode)
	outer := gin.New()
	SetWebRouter(outer, WebAssets{IndexPage: []byte("dashboard")}, func(c *gin.Context) { c.Next() })

	page := performPluginRequest(outer, http.MethodGet, "/security")
	require.Equal(t, http.StatusOK, page.Code)
	assert.Equal(t, "dashboard", page.Body.String())
	assert.Equal(t, "no-cache", page.Header().Get("Cache-Control"))
	etag := page.Header().Get("ETag")
	require.NotEmpty(t, etag)

	request := httptest.NewRequest(http.MethodGet, "/security", nil)
	request.Header.Set("If-None-Match", etag)
	recorder := httptest.NewRecorder()
	outer.ServeHTTP(recorder, request)
	assert.Equal(t, http.StatusNotModified, recorder.Code)
	assert.Empty(t, recorder.Body.Bytes())
	assert.Equal(t, etag, recorder.Header().Get("ETag"))

	// 404 的 API 路径不该被当成页面协商，也不该被缓存。
	missingAPI := httptest.NewRequest(http.MethodGet, "/api/missing", nil)
	missingAPI.Header.Set("If-None-Match", etag)
	apiRecorder := httptest.NewRecorder()
	outer.ServeHTTP(apiRecorder, missingAPI)
	assert.Equal(t, http.StatusNotFound, apiRecorder.Code)
	assert.Empty(t, apiRecorder.Header().Get("ETag"))
	assert.Contains(t, apiRecorder.Header().Get("Cache-Control"), "no-store")
}
