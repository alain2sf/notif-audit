//go:build server

package main

import (
	"errors"

	"github.com/alain2sf/notif-audit/internal/prune"
)

// checkMode keeps the server build, which shows the interface in a browser for
// tests (make preview), away from the live stores: any program on this Mac
// could connect to it.
func checkMode(s prune.Stores) error {
	if s.Live() {
		return errors.New("the server build works on copies only: give --ncprefs, --db and --backup-dir")
	}
	return nil
}
