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

	"github.com/QuantumNous/new-api/common"

	"github.com/gin-gonic/gin"
)

// BandwidthLimit 按运维设置里的出入带宽上限限制中继流量：上行限制从客户端读取
// 请求体的速率，下行限制向客户端写响应的速率，两者各自是整机共享的一份额度。
// 总开关关闭或某个方向配置为 0 时该方向不做任何包裹，因此对未开启限速的部署
// 这条中间件只有一次配置读取的开销。
func BandwidthLimit() gin.HandlerFunc {
	return func(c *gin.Context) {
		up, down := common.GetBandwidthLimiters()
		if up != nil && c.Request.Body != nil && c.Request.Body != http.NoBody {
			c.Request.Body = common.NewBandwidthLimitedReader(c.Request.Body, up)
		}
		if down != nil {
			c.Writer = &bandwidthLimitedWriter{ResponseWriter: c.Writer, limiter: down}
		}
		c.Next()
	}
}

// bandwidthLimitedWriter 在 gin 的 ResponseWriter 外面套一层限速：Write 与
// WriteString 都会按计量块切片写出，其余方法（Header、Flush、Hijack 等）直接
// 透传给底层写入器，保证 SSE 与 WebSocket 的行为不变。
type bandwidthLimitedWriter struct {
	gin.ResponseWriter
	limiter *common.BandwidthLimiter
}

// Write 按限速器排队后分块写出响应体。
func (w *bandwidthLimitedWriter) Write(b []byte) (int, error) {
	return w.writeChunks(b)
}

// WriteString 与 Write 同口径，只是避免一次性拷贝整个字符串。
func (w *bandwidthLimitedWriter) WriteString(s string) (int, error) {
	return w.writeChunks([]byte(s))
}

// writeChunks 把一次写入拆成若干计量块，每块写出前先向限速器排队。
func (w *bandwidthLimitedWriter) writeChunks(b []byte) (int, error) {
	written := 0
	for len(b) > 0 {
		n := min(len(b), common.BandwidthChunkBytes)
		w.limiter.Wait(n)
		sent, err := w.ResponseWriter.Write(b[:n])
		written += sent
		if err != nil {
			return written, err
		}
		if sent < n {
			return written, io.ErrShortWrite
		}
		b = b[n:]
	}
	return written, nil
}
