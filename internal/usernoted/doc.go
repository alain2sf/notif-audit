// Package usernoted reads the database of usernoted, the macOS notification
// service, and deletes applications from it.
//
// The schema is undocumented, so the package fails closed. DB is always
// read-only. Deleting is a method of Verified only, and the only way to get a
// Verified is DB.Verify, which compares the complete schema with the one
// recorded for that macOS build. Delete also needs a Backup, and checks the
// schema again inside its own transaction.
//
// The package never reads the contents of notifications.
package usernoted
