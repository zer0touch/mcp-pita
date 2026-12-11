//go:build !unix

package deps

import (
	"context"
	"os/exec"
	"runtime"
	"time"
)

func isElevated() bool {
	if runtime.GOOS != "windows" {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "net", "session")
	return cmd.Run() == nil
}
