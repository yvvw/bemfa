package main

import (
	"bemfa/internal/action"
	"bemfa/internal/session"
	"bytes"
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

type recorder struct {
	session.Broker
	calls  int
	topics []string
	opts   session.ConnectOptions
	cancel context.CancelFunc
}

func (r *recorder) Connect(_ context.Context, opts session.ConnectOptions) error {
	r.opts = opts
	if opts.OnConnect != nil {
		opts.OnConnect()
	}
	return nil
}
func (r *recorder) Subscribe(_ context.Context, topic string, h session.MessageHandler) error {
	h(session.Message{Topic: topic, Payload: []byte("on#1"), Retained: true})
	h(session.Message{Topic: topic, Payload: []byte("on#1")})
	r.cancel()
	return nil
}
func (r *recorder) Disconnect(time.Duration) {}
func (r *recorder) Unsubscribe(_ context.Context, topics ...string) error {
	r.calls++
	r.topics = topics
	return nil
}

func setConfig(t *testing.T, data string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BEMFA_CONFIG", path)
}

func TestExampleRoutes(t *testing.T) {
	t.Setenv("BEMFA_TOKEN", "test")
	c, err := loadConfig("config.example.json")
	if err != nil {
		t.Fatal(err)
	}
	for payload, want := range map[string]string{"on#1": "WOL", "on#2": "WINDOWS_SHUTDOWN", "on#3": "WINDOWS_REBOOT"} {
		got := ""
		d, err := action.Parse(c.Rules, action.Config{GOOS: "windows", Wake: func(context.Context, []byte, string) error { got = "WOL"; return nil }, Power: func(_ context.Context, name string) error { got = name; return nil }})
		if err != nil {
			t.Fatal(err)
		}
		if err := d.Dispatch(t.Context(), "ASSESTANT009", []byte(payload), false); err != nil || got != want {
			t.Fatalf("%s got %s %v", payload, got, err)
		}
	}
}

func TestParseArgs(t *testing.T) {
	t.Setenv("BEMFA_CONFIG", "")
	if mode, path, err := parseArgs(nil); err != nil || mode != "run" || path != "config.json" {
		t.Fatal(mode, path, err)
	}
	t.Setenv("BEMFA_CONFIG", "env.json")
	for _, tc := range []struct {
		args       []string
		mode, path string
	}{
		{nil, "run", "env.json"},
		{[]string{"-c", "my file.json"}, "run", "my file.json"},
		{[]string{"--watch", "--config", "test.json"}, "watch", "test.json"},
		{[]string{"--config=test.json", "--dry-run"}, "dry-run", "test.json"},
		{[]string{"-c=test.json"}, "run", "test.json"},
	} {
		if mode, path, err := parseArgs(tc.args); err != nil || mode != tc.mode || path != tc.path {
			t.Fatal(tc.args, mode, path, err)
		}
	}
	for _, args := range [][]string{{"-c"}, {"--config="}, {"-c", "--config"}, {"-c", "a", "--config=b"}, {"--watch", "--dry-run"}, {"--watch", "--watch"}, {"--unknown"}} {
		if _, _, err := parseArgs(args); err == nil {
			t.Fatal(args)
		}
	}
}

func TestModes(t *testing.T) {
	t.Setenv("BEMFA_TOKEN", "test")
	setConfig(t, `{"rules":[{"type":"CURTAIN","device":"ASSESTANT","payload":1,"actions":[{"type":"WOL","mac":"02:00:00:00:00:01"}]}]}`)
	old := slog.Default()
	defer slog.SetDefault(old)
	for _, mode := range []string{"--watch", "--dry-run"} {
		var buf bytes.Buffer
		slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		r := &recorder{cancel: cancel}
		err := run(ctx, []string{mode}, r)
		cancel()
		if err != nil {
			t.Fatal(err)
		}
		if r.opts.Server != defaultServer || r.calls != 1 || !slices.Equal(r.topics, []string{"ASSESTANT009"}) {
			t.Fatal(mode, r.topics)
		}
		logs := buf.String()
		if mode == "--watch" && (!strings.Contains(logs, "retained=true") || strings.Count(logs, "on#1") != 2) {
			t.Fatal(logs)
		}
		if mode == "--dry-run" && strings.Count(logs, "action=WOL") != 1 {
			t.Fatal(logs)
		}
	}
}

const sample = `{"rules":[{"type":"CURTAIN","device":"ASSESTANT","payload":1,"actions":[{"type":"DELAY","duration":"1m30s"}]}]}`

func TestSchema(t *testing.T) {
	t.Setenv("BEMFA_TOKEN", "test")
	setConfig(t, sample)
	if _, err := loadConfig(os.Getenv("BEMFA_CONFIG")); err != nil {
		t.Fatal(err)
	}
	for _, pair := range [][2]string{
		{`"rules"`, `"version":1,"rules"`},
		{`"rules"`, `"mqtt":{"server":"tcp://host:1883"},"rules"`},
		{"CURTAIN", "curtain"},
		{"CURTAIN", "OUTLET"},
		{"ASSESTANT", "#"},
		{`"payload":1`, `"payload":"1"`},
		{`"payload":1`, `"payload":101`},
		{"1m30s", "0s"},
		{"1m30s", "-1s"},
		{"1m30s", "9999999999999999999999h"},
		{`"duration"`, `"timeout"`},
		{`"DELAY","duration":"1m30s"`, `"WOL","mac":"02:00:00:00:00:01","timeout":"5s"`},
		{`"DELAY","duration":"1m30s"`, `"WINDOWS_SHUTDOWN","timeout":"5s"`},
		{`"DELAY","duration":"1m30s"`, `"WINDOWS_REBOOT","timeout":"5s"`},
		{`"DELAY","duration":"1m30s"`, `"WOL","mac":"00"`},
		{`"DELAY","duration":"1m30s"`, `"WINDOWS_REBOOT"},{"type":"WINDOWS_SHUTDOWN"`},
		{`"DELAY"`, `"WINDOWS_SHUTDOWN"`},
	} {
		data := strings.Replace(sample, pair[0], pair[1], 1)
		setConfig(t, data)
		if _, err := loadConfig(os.Getenv("BEMFA_CONFIG")); err == nil {
			t.Error(data)
		}
	}
}

func TestRejectBeforeConnect(t *testing.T) {
	t.Setenv("BEMFA_TOKEN", "test")
	setConfig(t, strings.TrimSuffix(sample, `]}`)+`,{"type":"CURTAIN","device":"ASSESTANT","payload":1,"actions":[{"type":"DELAY","duration":"2s"}]}]}`)
	for _, mode := range []string{"", "--watch", "--dry-run"} {
		r := new(recorder)
		if err := run(t.Context(), strings.Fields(mode), r); err == nil || !strings.Contains(err.Error(), "duplicate ASSESTANT009") || r.opts.Token != "" {
			t.Fatal(mode, err)
		}
	}
	for _, mode := range []string{"check", "monitor", "watch", "dry-run", "subscribe", "unsubscribe"} {
		if err := run(t.Context(), []string{mode}, nil); err == nil || !strings.Contains(err.Error(), "usage:") {
			t.Fatal(mode, err)
		}
	}
}

func TestDefaultSubscription(t *testing.T) {
	t.Setenv("BEMFA_TOKEN", "override")
	setConfig(t, `{"mqtt":{"token":"file","server":"tcp://localhost:1883","allow_plaintext":true,"op_timeout":"500ms"},`+strings.Replace(sample[1:], "1m30s", "1ms", 1))
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	r := &recorder{cancel: cancel}
	if err := run(ctx, nil, r); err != nil {
		t.Fatal(err)
	}
	if r.calls != 1 || r.opts.Token != "override" || r.opts.Server != "tcp://localhost:1883" {
		t.Fatal("unexpected subscription options")
	}
}
