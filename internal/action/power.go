package action

import (
	"context"
	"errors"
	"os/exec"
	"runtime"
)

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
