package proxy

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/enterprise/api-gateway/internal/observability"
	"github.com/gorilla/websocket"
	"go.uber.org/zap"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin: func(r *http.Request) bool {
		// TODO: Implement proper origin checking in production
		return true
	},
}

// WebSocketProxy proxies WebSocket connections to backend WebSocket server
type WebSocketProxy struct {
	targetURL string
	logger    *zap.Logger
}

// NewWebSocketProxy creates a new WebSocket proxy
func NewWebSocketProxy(targetURL string, logger *zap.Logger) *WebSocketProxy {
	return &WebSocketProxy{
		targetURL: targetURL,
		logger:    logger,
	}
}

// ProxyWebSocket upgrades the connection and proxies to the backend
func (p *WebSocketProxy) ProxyWebSocket(w http.ResponseWriter, r *http.Request) {
	// Upgrade client connection
	clientConn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		p.logger.Error("failed to upgrade client connection",
			zap.Error(err),
		)
		return
	}
	defer clientConn.Close()

	// Convert http/https to ws/wss for backend URL
	backendURL := p.targetURL + r.URL.Path
	if strings.HasPrefix(backendURL, "http://") {
		backendURL = strings.Replace(backendURL, "http://", "ws://", 1)
	} else if strings.HasPrefix(backendURL, "https://") {
		backendURL = strings.Replace(backendURL, "https://", "wss://", 1)
	}

	// Add query parameters
	if r.URL.RawQuery != "" {
		backendURL += "?" + r.URL.RawQuery
	}

	// Connect to backend WebSocket server
	header := http.Header{}
	for key, values := range r.Header {
		// Forward relevant headers
		if key != "Upgrade" && key != "Connection" && key != "Sec-Websocket-Key" &&
			key != "Sec-Websocket-Version" && key != "Sec-Websocket-Extensions" {
			for _, value := range values {
				header.Add(key, value)
			}
		}
	}

	backendConn, resp, err := websocket.DefaultDialer.Dial(backendURL, header)
	if err != nil {
		p.logger.Error("failed to connect to backend WebSocket",
			zap.String("url", backendURL),
			zap.Error(err),
		)
		clientConn.WriteMessage(websocket.CloseMessage,
			websocket.FormatCloseMessage(websocket.CloseInternalServerErr, "failed to connect to backend"))
		return
	}
	defer backendConn.Close()
	if resp != nil {
		defer resp.Body.Close()
	}

	// Update metrics
	observability.ActiveWebSockets.Inc()
	defer observability.ActiveWebSockets.Dec()

	p.logger.Info("WebSocket connection established",
		zap.String("client_addr", r.RemoteAddr),
		zap.String("backend_url", backendURL),
	)

	// Create context for cancellation
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	// Proxy messages in both directions
	errChan := make(chan error, 2)

	// Client -> Backend
	go func() {
		errChan <- p.pumpMessages(ctx, clientConn, backendConn, "inbound")
	}()

	// Backend -> Client
	go func() {
		errChan <- p.pumpMessages(ctx, backendConn, clientConn, "outbound")
	}()

	// Wait for either direction to complete
	err = <-errChan
	if err != nil && !websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
		p.logger.Error("WebSocket proxy error",
			zap.Error(err),
		)
	}

	cancel() // Cancel context to stop the other goroutine

	p.logger.Info("WebSocket connection closed",
		zap.String("client_addr", r.RemoteAddr),
	)
}

// pumpMessages pumps messages from source to destination
func (p *WebSocketProxy) pumpMessages(ctx context.Context, src, dst *websocket.Conn, direction string) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
			messageType, message, err := src.ReadMessage()
			if err != nil {
				if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseNormalClosure) {
					p.logger.Warn("unexpected WebSocket close",
						zap.String("direction", direction),
						zap.Error(err),
					)
				}
				return err
			}

			// Update metrics
			observability.WebSocketMessagesTotal.WithLabelValues(direction).Inc()

			// Forward message
			if err := dst.WriteMessage(messageType, message); err != nil {
				p.logger.Error("failed to forward WebSocket message",
					zap.String("direction", direction),
					zap.Error(err),
				)
				return err
			}
		}
	}
}

// ProxyHTTPToWebSocket proxies HTTP requests to WebSocket publish endpoint
func (p *WebSocketProxy) ProxyHTTPToWebSocket(w http.ResponseWriter, r *http.Request, targetURL string) error {
	// Parse target URL
	target, err := url.Parse(targetURL)
	if err != nil {
		return err
	}

	// Create proxy request
	proxyReq, err := http.NewRequestWithContext(r.Context(), r.Method, target.String(), r.Body)
	if err != nil {
		return err
	}

	// Copy headers
	for key, values := range r.Header {
		for _, value := range values {
			proxyReq.Header.Add(key, value)
		}
	}

	// Send request
	client := &http.Client{}
	resp, err := client.Do(proxyReq)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	// Copy response headers
	for key, values := range resp.Header {
		for _, value := range values {
			w.Header().Add(key, value)
		}
	}

	// Copy status code
	w.WriteHeader(resp.StatusCode)

	// Copy body
	_, err = io.Copy(w, resp.Body)
	return err
}
