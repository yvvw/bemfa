package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"bemfa/internal/action"
	"bemfa/internal/session"
)

func parseArgs(args []string) (string, string, error) {
	usage := errors.New("usage: bemfa [-c FILE | --config FILE] [subscribe|unsubscribe|watch|dry-run]")
	var mode, path string
	for len(args) > 0 {
		arg := args[0]
		args = args[1:]
		switch arg {
		case "subscribe", "unsubscribe", "watch", "dry-run":
			if mode != "" {
				return "", "", usage
			}
			mode = arg
		default:
			key, value, inline := strings.Cut(arg, "=")
			if path != "" || (key != "-c" && key != "--config") {
				return "", "", usage
			}
			if !inline {
				if len(args) == 0 || strings.HasPrefix(args[0], "-") {
					return "", "", usage
				}
				value, args = args[0], args[1:]
			}
			if value == "" {
				return "", "", usage
			}
			path = value
		}
	}
	if mode == "" {
		mode = "subscribe"
	}
	if path == "" {
		path = os.Getenv("BEMFA_CONFIG")
	}
	if path == "" {
		path = "config.json"
	}
	return mode, path, nil
}

func run(ctx context.Context, args []string, broker session.Broker) error {
	mode, path, err := parseArgs(args)
	if err != nil {
		return err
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
