package ncprefs

import (
	"context"
	"fmt"
	"os/exec"
	"time"
)

const domain = "com.apple.ncprefs"

// Load reads the live domain. It goes through the preferences service, with
// "defaults export", because the file on disk can be older than what that
// service holds.
func Load(ctx context.Context) (*Document, error) {
	cmd := exec.CommandContext(ctx, "/usr/bin/defaults", "export", domain, "-")
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("defaults export %s: %w", domain, err)
	}
	return Parse(out)
}
