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
