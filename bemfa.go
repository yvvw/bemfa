package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"bemfa/internal/action"
	"bemfa/internal/session"
)

func run(ctx context.Context, args []string, broker session.Broker) error {
	mode := "subscribe"
	if len(args) == 1 {
		mode = args[0]
	}
	if len(args) > 1 || (mode != "subscribe" && mode != "unsubscribe" && mode != "watch" && mode != "dry-run") {
		return errors.New("usage: bemfa [subscribe|unsubscribe|watch|dry-run] (set BEMFA_CONFIG to select a file)")
	}
	path := os.Getenv("BEMFA_CONFIG")
	if path == "" {
		path = "config.json"
	}
	cfg, err := loadConfig(path)
	if err != nil {
		return err
	}
	dispatcher, err := action.Parse(cfg.Rules, action.Config{})
	if err != nil {
		return err
	}
	s := session.New(session.Config{Broker: broker, Server: cfg.MQTT.Server, Token: cfg.MQTT.Token,
		ConnectTimeout: time.Duration(cfg.MQTT.ConnectTimeout), OpTimeout: time.Duration(cfg.MQTT.OpTimeout), IncludeRetained: mode == "watch"})
	if mode == "unsubscribe" {
		topics := cfg.Unsubscribe.Topics
		if len(topics) == 0 {
			topics = dispatcher.Topics()
		}
		return s.Unsubscribe(ctx, topics, cfg.Unsubscribe.Times)
	}
	return s.Subscribe(ctx, dispatcher.Topics(), func(msg session.Message) {
		if mode == "watch" {
			slog.Info("message", "topic", msg.Topic, "payload", string(msg.Payload), "retained", msg.Retained)
			return
		}
		if err := dispatcher.Dispatch(ctx, msg.Topic, msg.Payload, mode == "dry-run"); err != nil {
			slog.Error("action failed", "topic", msg.Topic, "err", err)
		}
	})
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:], nil)
	stop()
	if err != nil {
		slog.Error("bemfa", "err", err)
		os.Exit(1)
	}
}
