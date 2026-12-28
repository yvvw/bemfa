package action

import (
	"context"
	"errors"
	"os/exec"
	"runtime"
	"sync"
	"time"
)

type gate struct {
	mu   sync.Mutex
	next time.Time
}

func (g *gate) execute(ctx context.Context, run func(context.Context, string) error, kind string) error {
	if !g.mu.TryLock() {
		return errors.New("power action in progress")
	}
	defer g.mu.Unlock()
	if time.Now().Before(g.next) {
		return errors.New("power action cooling down")
	}
	if err := run(ctx, kind); err != nil {
		return err
	}
	g.next = time.Now().Add(30 * time.Second)
	return nil
}

func windowsPower(ctx context.Context, kind string) error {
	if runtime.GOOS != "windows" {
		return errors.New("power actions require Windows")
	}
	var flag string
	switch kind {
	case "WINDOWS_REBOOT":
		flag = "/r"
	case "WINDOWS_SHUTDOWN":
		flag = "/s"
	default:
		return errors.New("unknown power action")
	}
	return exec.CommandContext(ctx, "shutdown.exe", flag, "/t", "0").Run()
}
