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
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

func TestDashboardWebSocketAuthMovesTokenFromSubprotocol(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.GET("/ws", DashboardWebSocketAuth(), func(c *gin.Context) {
		c.String(200, c.GetHeader("Authorization"))
	})

	request := httptest.NewRequest("GET", "/ws", nil)
	request.Header.Set("Sec-WebSocket-Protocol", "graphql-ws, "+DashboardWebSocketTokenProtocolPrefix+"header.payload.signature")
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, request)

	assert.Equal(t, "Bearer header.payload.signature", recorder.Body.String())
}

func TestDashboardWebSocketAuthKeepsExistingHeader(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.GET("/ws", DashboardWebSocketAuth(), func(c *gin.Context) {
		c.String(200, c.GetHeader("Authorization"))
	})

	request := httptest.NewRequest("GET", "/ws", nil)
	request.Header.Set("Authorization", "Bearer explicit")
	request.Header.Set("Sec-WebSocket-Protocol", DashboardWebSocketTokenProtocolPrefix+"from-protocol")
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, request)

	assert.Equal(t, "Bearer explicit", recorder.Body.String())
}

func TestDashboardWebSocketAuthIgnoresUnknownSubprotocols(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.GET("/ws", DashboardWebSocketAuth(), func(c *gin.Context) {
		c.String(200, c.GetHeader("Authorization"))
	})

	request := httptest.NewRequest("GET", "/ws", nil)
	request.Header.Set("Sec-WebSocket-Protocol", "realtime, responses")
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, request)

	assert.Empty(t, recorder.Body.String())
}
