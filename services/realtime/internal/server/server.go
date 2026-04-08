// Package server wires HTTP, WebSocket hub, Redis, and graceful shutdown.
package server

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"vt-meeting/realtime/internal/config"
	"vt-meeting/realtime/internal/metrics"
	"vt-meeting/realtime/internal/redisx"
	"vt-meeting/realtime/internal/sfu"
	"vt-meeting/realtime/internal/ws"
	"vt-meeting/realtime/internal/wsjsonschema"
)

// Run starts the realtime HTTP server until SIGINT/SIGTERM or ctx cancel.
func Run(ctx context.Context, cfg config.Settings, v *wsjsonschema.Validator, log *slog.Logger) error {
	if log == nil {
		log = slog.Default()
	}
	nodeID := cfg.NodeID
	if nodeID == "" || nodeID == "local" {
		nodeID = uuid.NewString()
	}

	var val ws.SchemaValidator
	if v != nil {
		val = v
	}
	hub := ws.NewHub(cfg, val)

	bridge, err := redisx.NewBridge(ctx, cfg, nodeID, func(sessionID string, wire redisx.FanoutWire) bool {
		return hub.RedisDelivery(sessionID, wire)
	})
	if err != nil {
		return err
	}
	var sfuRedis *redis.Client
	if bridge != nil {
		hub.SetRedis(bridge)
		sfuRedis = bridge.Client()
	}
	hub.SetSFUGateway(sfu.NewGateway(cfg, sfuRedis))

	hubCtx, hubCancel := context.WithCancel(ctx)
	defer hubCancel()
	go hub.Run(hubCtx)
	workers := cfg.RedisPublishWorkers
	if workers < 1 {
		workers = 1
	}
	for i := 0; i < workers; i++ {
		go hub.RunPublishWorker(ctx)
	}

	if bridge != nil {
		go bridge.Run(ctx)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/health/live", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	mux.HandleFunc("/health/ready", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.TrimSpace(cfg.RedisURL) == "" {
			_, _ = w.Write([]byte(`{"status":"ok","redis":"skipped"}`))
			return
		}
		pctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := redisx.Ping(pctx, cfg); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			b, _ := json.Marshal(map[string]string{"status": "degraded", "redis": err.Error()})
			_, _ = w.Write(b)
			return
		}
		_, _ = w.Write([]byte(`{"status":"ok","redis":"ok"}`))
	})
	if cfg.MetricsEnabled {
		mux.Handle("/metrics", metrics.Handler())
	}
	mux.Handle("/ws", &ws.Handler{Cfg: cfg, Hub: hub, Log: log})

	addr := cfg.Host + ":" + strconv.Itoa(cfg.Port)
	srv := &http.Server{Addr: addr, Handler: mux}

	errCh := make(chan error, 1)
	go func() {
		log.Info("realtime listening", "addr", addr, "node_id", nodeID)
		errCh <- srv.ListenAndServe()
	}()

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)

	select {
	case <-ctx.Done():
		log.Info("shutdown", "reason", "context")
	case s := <-sig:
		log.Info("shutdown", "signal", s.String())
	case err := <-errCh:
		if err != nil && err != http.ErrServerClosed {
			return err
		}
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
	hubCancel()
	return nil
}
