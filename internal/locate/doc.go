// Package locate finds out whether an application still exists, by its
// recorded path or by its bundle id.
//
// Every answer is Present, Missing or Unknown. Missing is evidence for a
// removal, so it is given only when a check worked and found nothing. A check
// that failed, or could not be made, is Unknown.
package locate
