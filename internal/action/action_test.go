package action

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func newTestLogger() (*slog.Logger, *bytes.Buffer) {
	var buf bytes.Buffer
	return slog.New(slog.NewTextHandler(&buf, nil)), &buf
}

func curtain(n int, actions ...Action) Rule {
	return Rule{Type: Curtain, Device: "ASSESTANT", Payload: n, Actions: actions}
}

func TestOpening(t *testing.T) {
	for payload, want := range map[string]int{"on#1": 1, "on#35": 35, "on#100": 100, "on": 0, "off": 0, "pause": 0, "off#2": 0, "on#0": 0, "on#101": 0, "on#2.0": 0, "on#-1": 0, "on#2#": 0, "on#2#1": 0, "on#3#0#3000": 0, "ON#2": 0, "on#2\n": 0} {
		if got := opening([]byte(payload)); got != want {
			t.Errorf("%q got %d want %d", payload, got, want)
		}
	}
}

func TestPowerWithoutCooldown(t *testing.T) {
	rules := []Rule{curtain(2, Action{Type: "WINDOWS_SHUTDOWN"}), curtain(3, Action{Type: "WINDOWS_REBOOT"})}
	if _, err := Parse(rules, Config{GOOS: "linux"}); err == nil {
		t.Fatal("accepted Windows action")
	}
	var calls atomic.Int32
	d, err := Parse(rules, Config{GOOS: "windows", Power: func(_ context.Context, name string) error {
		calls.Add(1)
		if name != "WINDOWS_SHUTDOWN" && name != "WINDOWS_REBOOT" {
			t.Error(name)
		}
		return nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(d.Topics(), []string{"ASSESTANT009"}) {
		t.Fatal(d.Topics())
	}
	if err := d.Dispatch(t.Context(), "ASSESTANT009", []byte("on#3"), true); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			if err := d.Dispatch(t.Context(), "ASSESTANT009", []byte("on#2"), false); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if err := d.Dispatch(t.Context(), "ASSESTANT009", []byte("on#3"), false); err != nil || calls.Load() != 51 {
		t.Fatalf("got %d calls, want 51, err=%v", calls.Load(), err)
	}
}

func TestSequence(t *testing.T) {
	a := Action{Type: "WOL", MAC: "02:00:00:00:00:01", Interface: "eth0"}
	b := a
	b.Interface = "eth1"
	var got []string
	failure := errors.New("failed")
	rule := curtain(1, a, Action{Type: "DELAY", Duration: Duration(time.Millisecond)}, b, a)
	rule.Cooldown = Duration(time.Minute)
	d, err := Parse([]Rule{rule}, Config{Wake: func(_ context.Context, _ []byte, n string) error {
		got = append(got, n)
		if n == "eth1" {
			return failure
		}
		return nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Dispatch(t.Context(), "ASSESTANT009", []byte("on#1"), false); !errors.Is(err, failure) {
		t.Fatal(err)
	}
	if err := d.Dispatch(t.Context(), "ASSESTANT009", []byte("on#1"), false); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, []string{"eth0", "eth1"}) {
		t.Fatal(got)
	}
}

func TestCancellationAndTimeout(t *testing.T) {
	a := Action{Type: "WOL", MAC: "02:00:00:00:00:01"}
	d, err := Parse([]Rule{curtain(1, Action{Type: "DELAY", Duration: Duration(time.Hour)}, a), curtain(2, a)}, Config{Wake: func(ctx context.Context, _ []byte, _ string) error { <-ctx.Done(); return ctx.Err() }})
	if err != nil {
		t.Fatal(err)
	}
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		if err := d.Dispatch(ctx, "ASSESTANT009", []byte("on#1"), false); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatal(err)
		}
		if elapsed := time.Since(start); elapsed != time.Minute {
			t.Fatalf("DELAY canceled after %v", elapsed)
		}
		start = time.Now()
		if err := d.Dispatch(t.Context(), "ASSESTANT009", []byte("on#2"), false); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatal(err)
		}
		if elapsed := time.Since(start); elapsed != 10*time.Second {
			t.Fatalf("WOL timed out after %v", elapsed)
		}
	})
}
