package ws

import (
	"context"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"strings"
	"time"

	"github.com/gorilla/websocket"

	"vt-meeting/realtime/internal/auth"
	"vt-meeting/realtime/internal/config"
	"vt-meeting/realtime/internal/metrics"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin: func(r *http.Request) bool {
		return true // tighten via REALTIME_WS_ALLOWED_ORIGINS in production
	},
}

// Handler serves WebSocket upgrades at GET /ws.
type Handler struct {
	Cfg config.Settings
	Hub *Hub
	Log *slog.Logger
}

// ServeHTTP upgrades the connection and starts read/write pumps (no domain logic here).
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if h.Hub.ConnectionCount() >= int64(h.Cfg.MaxConnections) {
		http.Error(w, "service busy", http.StatusServiceUnavailable)
		return
	}

	token := strings.TrimSpace(r.URL.Query().Get("token"))
	if token == "" {
		token = strings.TrimSpace(r.Header.Get("Authorization"))
		if strings.HasPrefix(strings.ToLower(token), "bearer ") {
			token = strings.TrimSpace(token[7:])
		}
	}
	sessionID := strings.TrimSpace(r.URL.Query().Get("session_id"))
	if token == "" || sessionID == "" {
		http.Error(w, "token and session_id required", http.StatusUnauthorized)
		return
	}
	claims, err := auth.ParseAccessToken(token, h.Cfg)
	if err != nil {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if claims.SessionID != "" && claims.SessionID != sessionID {
		http.Error(w, "session mismatch", http.StatusForbidden)
		return
	}

	traceID := traceFromRequest(r)
	traceParent := strings.TrimSpace(r.Header.Get("traceparent"))
	baggage := SanitizeBaggage(r.Header.Get("baggage"), h.Cfg.BaggageMaxBytes, h.Cfg.BaggageMaxKeyBytes, h.Cfg.BaggageMaxValueBytes)

	wait := time.Duration(h.Cfg.UpgradeAcquireWaitMs) * time.Millisecond
	if wait <= 0 {
		wait = 200 * time.Millisecond
	}
	ctx, cancel := context.WithTimeout(r.Context(), wait)
	defer cancel()
	if !h.Hub.AcquireUpgrade(ctx) {
		metrics.UpgradeRejected.Inc()
		http.Error(w, "service busy", http.StatusServiceUnavailable)
		return
	}

	upgrader.ReadBufferSize = h.Cfg.ReadBufferSize
	upgrader.WriteBufferSize = h.Cfg.WriteBufferSize
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		h.Hub.ReleaseUpgrade()
		return
	}

	client := newClient(h.Hub, conn, claims.UserID, sessionID, claims.Role, claims.DisplayName, claims.AvatarURL, traceID, traceParent, baggage, r.Context(), peerIP(r), h.Cfg.ClientSendBuf, claims.ExpUnix)
	if !h.Hub.Register(client, sessionID) {
		h.Hub.ReleaseUpgrade()
		_ = conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseTryAgainLater, "room or connection limit"))
		_ = conn.Close()
		return
	}
	h.Hub.ReleaseUpgrade()
	if h.Log != nil {
		h.Log.Info("ws_connected",
			"trace_id", traceID,
			"user_id", claims.UserID,
			"session_id", sessionID,
		)
	}

	life := time.Duration(0)
	if m := h.Cfg.MaxConnectionLifetimeMinutes; m > 0 {
		base := time.Duration(m) * time.Minute
		// Spread by connection order + random jitter to avoid synchronized reconnects.
		ord := float64(client.connOrder % 101) / 101.0
		mult := 0.76 + ord*0.36 + rand.Float64()*0.24
		life = time.Duration(float64(base) * mult)
	}
	rc := readCfg{
		maxMessageBytes:   h.Cfg.MaxMessageBytes,
		pongWait:          h.Cfg.PongWait,
		jwtRefreshWarnSec: h.Cfg.JWTRefreshWarnSeconds,
		maxConnLifetime:   life,
	}
	wc := writeCfg{writeWait: h.Cfg.WriteWait, pingPeriod: h.Cfg.PingPeriod}

	go client.writePump(wc)
	client.readPump(rc)
}

func traceFromRequest(r *http.Request) string {
	if x := strings.TrimSpace(r.Header.Get("X-Request-ID")); x != "" {
		return x
	}
	if x := strings.TrimSpace(r.Header.Get("Trace-Id")); x != "" {
		return x
	}
	if x := strings.TrimSpace(r.URL.Query().Get("trace_id")); x != "" {
		return x
	}
	if tp := strings.TrimSpace(r.Header.Get("traceparent")); tp != "" {
		parts := strings.Split(tp, "-")
		if len(parts) >= 2 && len(parts[1]) >= 16 {
			return parts[1]
		}
	}
	return "-"
}
