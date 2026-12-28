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
	"time"
)

func newTestLogger() (*slog.Logger, *bytes.Buffer) {
	var buf bytes.Buffer
	return slog.New(slog.NewTextHandler(&buf, nil)), &buf
}

func light(n int, actions ...Action) Rule {
	return Rule{Type: Light, Device: "ASSESTANT", Payload: n, Actions: actions}
}

func TestBrightness(t *testing.T) {
	for payload, want := range map[string]int{"on#1": 1, "on#2#16777215": 2, "on#3#0#3000": 3, "on#100": 100, "on": 0, "off": 0, "off#2": 0, "on#0": 0, "on#101": 0, "on#2.0": 0, "on#-1": 0, "on#2#": 0, "on#2#16777216": 0, "on#2#0#1": 0, "on#2#0#3000#0": 0, "ON#2": 0, "on#2\n": 0, "on#2#red": 0} {
		if got := brightness([]byte(payload)); got != want {
			t.Errorf("%q got %d want %d", payload, got, want)
		}
	}
}

func TestPowerGuard(t *testing.T) {
	rules := []Rule{light(2, Action{Type: "WINDOWS_SHUTDOWN"}), light(3, Action{Type: "WINDOWS_REBOOT"})}
	if _, err := Parse(rules, Config{GOOS: "linux"}); err == nil {
		t.Fatal("accepted Windows action")
	}
	var calls atomic.Int32
	d, err := Parse(rules, Config{GOOS: "windows", Power: func(_ context.Context, name string) error {
		calls.Add(1)
		if name != "WINDOWS_SHUTDOWN" {
			t.Error(name)
		}
		return nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(d.Topics(), []string{"ASSESTANT002"}) {
		t.Fatal(d.Topics())
	}
	d.Dispatch(t.Context(), "ASSESTANT002", []byte("on#3"), true)
	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() { d.Dispatch(t.Context(), "ASSESTANT002", []byte("on#2#1"), false) })
	}
	wg.Wait()
	if err := d.Dispatch(t.Context(), "ASSESTANT002", []byte("on#3"), false); err == nil || calls.Load() != 1 {
		t.Fatal("power cooldown not shared")
	}
}

func TestSequence(t *testing.T) {
	a := Action{Type: "WOL", MAC: "02:00:00:00:00:01", Interface: "eth0"}
	b := a
	b.Interface = "eth1"
	var got []string
	failure := errors.New("failed")
	d, err := Parse([]Rule{light(1, a, Action{Type: "DELAY", Duration: Duration(time.Millisecond)}, b, a)}, Config{Wake: func(_ context.Context, _ []byte, n string) error {
		got = append(got, n)
		if n == "eth1" {
			return failure
		}
		return nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Dispatch(t.Context(), "ASSESTANT002", []byte("on#1"), false); !errors.Is(err, failure) {
		t.Fatal(err)
	}
	d.Dispatch(t.Context(), "ASSESTANT002", []byte("on#1"), false)
	if !slices.Equal(got, []string{"eth0", "eth1"}) {
		t.Fatal(got)
	}
}

func TestCancellationAndTimeout(t *testing.T) {
	a := Action{Type: "WOL", MAC: "02:00:00:00:00:01", Timeout: Duration(time.Millisecond)}
	d, err := Parse([]Rule{light(1, Action{Type: "DELAY", Duration: Duration(time.Hour)}, a), light(2, a)}, Config{Wake: func(ctx context.Context, _ []byte, _ string) error { <-ctx.Done(); return ctx.Err() }})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Millisecond)
	defer cancel()
	if err := d.Dispatch(ctx, "ASSESTANT002", []byte("on#1"), false); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	if err := d.Dispatch(t.Context(), "ASSESTANT002", []byte("on#2"), false); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
}
