package main

import (
	"context"

	"github.com/alain2sf/notif-audit/internal/usernoted"
)

// Service is what the interface can call.
type Service struct {
	home string
}

// Probe tells whether the notification database can be read, which needs Full
// Disk Access.
func (s *Service) Probe(ctx context.Context) (int, error) {
	db, err := usernoted.Open(ctx, usernoted.DefaultPath(s.home))
	if err != nil {
		return 0, err
	}
	defer func() { _ = db.Close() }()
	apps, err := db.Apps(ctx)
	return len(apps), err
}
