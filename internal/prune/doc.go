// Package prune applies a removal chosen from an audit report to both stores,
// and undoes the last one. The design is in docs/prune-design.md.
//
// Every change follows the same order: lock, check that nothing changed since
// the report, verify both layouts, back up, write the preferences and read them
// back, change the database in one transaction, restart the services, and check
// the result. If a step fails, the preferences are put back; the database comes
// last, so a failure never leaves it changed.
package prune
