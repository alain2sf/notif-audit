//go:build !server

package main

import "github.com/alain2sf/notif-audit/internal/prune"

// checkMode allows every choice of stores in the real application.
func checkMode(prune.Stores) error { return nil }
