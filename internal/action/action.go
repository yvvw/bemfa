package action

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime"
	"slices"
	"sync"
	"time"
)

type Action struct {
	Type      string   `json:"type"`
	MAC       string   `json:"mac"`
	Interface string   `json:"interface"`
	Duration  Duration `json:"duration"`
}

type Config struct {
	GOOS  string
	Wake  func(context.Context, []byte, string) error
	Power func(context.Context, string) error
}

type operation struct {
	name string
	run  func(context.Context) error
}

type route struct {
	mu       sync.Mutex
	next     time.Time
	cooldown time.Duration
	steps    []operation
}

type Dispatcher struct {
	topics []string
	routes map[string]map[int]*route
}

func Parse(rules []Rule, cfg Config) (*Dispatcher, error) {
	if len(rules) == 0 {
		return nil, errors.New("rules cannot be empty")
	}
	if cfg.GOOS == "" {
		cfg.GOOS = runtime.GOOS
	}
	if cfg.Wake == nil {
		cfg.Wake = NewWOLSender().Wake
	}
	if cfg.Power == nil {
		cfg.Power = windowsPower
	}
	d := &Dispatcher{routes: make(map[string]map[int]*route)}
	for i, r := range rules {
		topic, err := r.topic()
		if err != nil {
			return nil, fmt.Errorf("rules[%d]: %w", i, err)
		}
		if r.Payload < 1 || r.Payload > 100 || len(r.Actions) == 0 {
			return nil, fmt.Errorf("rules[%d]: expected opening 1..100 and actions", i)
		}
		if d.routes[topic] == nil {
			d.routes[topic] = make(map[int]*route)
			d.topics = append(d.topics, topic)
		}
		if d.routes[topic][r.Payload] != nil {
			return nil, fmt.Errorf("rules[%d]: duplicate %s opening %d", i, topic, r.Payload)
		}
		rt := &route{cooldown: time.Duration(r.Cooldown)}
		for j, a := range r.Actions {
			op, err := compile(a, cfg)
			if err != nil {
				return nil, fmt.Errorf("rules[%d].actions[%d]: %w", i, j, err)
			}
			rt.steps = append(rt.steps, op)
		}
		d.routes[topic][r.Payload] = rt
	}
	return d, nil
}

func compile(a Action, cfg Config) (operation, error) {
	op := operation{name: a.Type}
	switch a.Type {
	case "WOL":
		packet, err := magicPacket(a.MAC)
		if err != nil {
			return op, err
		}
		op.run = func(ctx context.Context) error { return cfg.Wake(ctx, packet, a.Interface) }
	case "WINDOWS_REBOOT", "WINDOWS_SHUTDOWN":
		if cfg.GOOS != "windows" {
			return op, fmt.Errorf("%s requires Windows", a.Type)
		}
		op.run = func(ctx context.Context) error { return cfg.Power(ctx, a.Type) }
	case "DELAY":
		if a.Duration <= 0 {
			return op, errors.New("DELAY requires duration")
		}
		op.run = func(ctx context.Context) error {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(a.Duration)):
				return nil
			}
		}
	default:
		return op, fmt.Errorf("unknown action %q", a.Type)
	}
	return op, nil
}

func (d *Dispatcher) Topics() []string { return slices.Clone(d.topics) }

func (d *Dispatcher) Dispatch(ctx context.Context, topic string, payload []byte, dryRun bool) error {
	level := opening(payload)
	rt := d.routes[topic][level]
	if rt == nil {
		return nil
	}
	if !dryRun && rt.cooldown > 0 {
		if !rt.mu.TryLock() {
			slog.Info("action skipped", "topic", topic, "opening", level, "reason", "busy")
			return nil
		}
		defer rt.mu.Unlock()
		if time.Now().Before(rt.next) {
			slog.Info("action skipped", "topic", topic, "opening", level, "reason", "cooldown")
			return nil
		}
		defer func() { rt.next = time.Now().Add(rt.cooldown) }()
	}
	for i, op := range rt.steps {
		if dryRun {
			slog.Info("dry-run", "topic", topic, "opening", level, "step", i+1, "action", op.name)
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := op.execute(ctx); err != nil {
			return fmt.Errorf("%s: %w", op.name, err)
		}
	}
	return nil
}

func (op operation) execute(ctx context.Context) error {
	if op.name == "DELAY" {
		return op.run(ctx)
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	err := op.run(ctx)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}
