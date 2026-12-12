// Package audit combines the notification preferences and the usernoted
// database into one report: which entries belong to applications or tools that
// no longer exist, and what removing them would delete.
//
// It only reads. An item has a Removal only when the evidence is complete, so
// any doubt ends as StatusUnknown with nothing to remove. Report.ReadOnly
// tells whether changes must be refused altogether.
package audit
