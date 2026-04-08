package main

import (
	"context"
	"log/slog"
	"os"

	"vt-meeting/realtime/internal/config"
	"vt-meeting/realtime/internal/server"
	"vt-meeting/realtime/internal/wsjsonschema"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		panic(err)
	}
	v, err := wsjsonschema.NewFromEnv()
	if err != nil {
		panic(err)
	}
	log := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	if err := server.Run(context.Background(), cfg, v, log); err != nil {
		os.Exit(1)
	}
}
