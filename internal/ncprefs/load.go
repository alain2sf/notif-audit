package ncprefs

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"time"
)

const domain = "com.apple.ncprefs"

// LoadFile reads a property list file, such as a copy of the domain.
func LoadFile(path string) (*Document, error) {
	f, err := os.Open(path) // #nosec G304 -- the user names the file to read
	if err != nil {
		return nil, fmt.Errorf("load ncprefs: %w", err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxSize+1)) // Parse refuses more than maxSize
	if err != nil {
		return nil, fmt.Errorf("load ncprefs: %w", err)
	}
	return Parse(data)
}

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
