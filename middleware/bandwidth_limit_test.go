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
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 限速器按字节排队：额度用完后，下一块要等它自己的传输时间。
func TestBandwidthLimiterReserveQueuesExcessBytes(t *testing.T) {
	limiter := common.NewBandwidthLimiter(8000)
	require.NotNil(t, limiter)

	require.Zero(t, limiter.Reserve(common.BandwidthChunkBytes))
	wait := limiter.Reserve(common.BandwidthChunkBytes)

	// 32768 字节 / 8000 B/s ≈ 4.1s，这里只断言量级，避免依赖实际睡眠。
	assert.Greater(t, wait, 3*time.Second)
	assert.Less(t, wait, 5*time.Second)
}

// 总开关关闭时不包裹任何读写；开启后按 Mbps 换算，某个方向为 0 表示该方向不限速。
func TestBandwidthLimitersFollowConfig(t *testing.T) {
	t.Cleanup(func() {
		common.SetBandwidthLimitConfig(common.BandwidthLimitConfig{})
	})

	common.SetBandwidthLimitConfig(common.BandwidthLimitConfig{
		Enabled:  false,
		UpMbps:   8,
		DownMbps: 8,
	})
	up, down := common.GetBandwidthLimiters()
	assert.Nil(t, up)
	assert.Nil(t, down)

	common.SetBandwidthLimitConfig(common.BandwidthLimitConfig{
		Enabled:  true,
		UpMbps:   8,
		DownMbps: 0,
	})
	up, down = common.GetBandwidthLimiters()
	require.NotNil(t, up)
	assert.InDelta(t, 1e6, up.Rate(), 1)
	assert.Nil(t, down)
}

// 开启限速后，请求体与响应体都必须原样透传：限速只影响节奏，不能改内容。
func TestBandwidthLimitMiddlewareKeepsPayloadIntact(t *testing.T) {
	t.Cleanup(func() {
		common.SetBandwidthLimitConfig(common.BandwidthLimitConfig{})
	})
	// 速率开到很高，只验证包裹层的正确性，不引入真实等待。
	common.SetBandwidthLimitConfig(common.BandwidthLimitConfig{
		Enabled:  true,
		UpMbps:   800000,
		DownMbps: 800000,
	})

	responseBody := strings.Repeat("a", 100_000)
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(BandwidthLimit())
	engine.POST("/v1/chat/completions", func(c *gin.Context) {
		body, err := io.ReadAll(c.Request.Body)
		require.NoError(t, err)
		c.String(http.StatusOK, string(body)+strings.ToUpper(responseBody))
	})

	request := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader("hello "))
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)
	assert.Equal(t, "hello "+strings.ToUpper(responseBody), recorder.Body.String())
}
