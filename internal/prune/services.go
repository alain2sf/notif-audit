package prune

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"os/user"
)

// RestartServices asks the notification services of the current user to quit.
// launchd starts them again at once, and they read both stores anew. It is the
// normal request to quit: they can finish their work first.
func RestartServices(ctx context.Context) error {
	u, err := user.Current()
	if err != nil {
		return err
	}
	out, err := exec.CommandContext(ctx, "/usr/bin/killall", "-u", u.Username, "usernoted", "NotificationCenter").CombinedOutput() // #nosec G204 -- fixed program, no shell
	if err != nil {
		return fmt.Errorf("killall: %w: %s", err, bytes.TrimSpace(out))
	}
	return nil
}
