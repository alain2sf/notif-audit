package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/alain2sf/notif-audit/internal/audit"
	"github.com/alain2sf/notif-audit/internal/prune"
	"github.com/alain2sf/notif-audit/internal/view"
)

const unchanged = "Nothing was changed."

// prune asks which items to remove, shows the choice once more, and applies it.
func (p program) prune(ctx context.Context, s *prune.System) error {
	r, err := s.Audit(ctx)
	if err != nil {
		return err
	}
	for _, w := range r.Warnings {
		fmt.Fprintf(p.stdout, "Warning: %s\n", view.Printable(w))
	}
	if len(r.ReadOnly) > 0 {
		return fmt.Errorf("nothing may be changed: %s", strings.Join(r.ReadOnly, "; "))
	}
	var offered []audit.Item
	for _, item := range r.Items {
		if !item.Removal.Empty() {
			offered = append(offered, item)
		}
	}
	if len(offered) == 0 {
		fmt.Fprintln(p.stdout, "There is nothing to remove.")
		return nil
	}

	in := newPrompter(p.stdin, p.stdout)
	fmt.Fprintf(p.stdout, "%s could be removed. Answer y to remove, n to keep (default), q to stop asking.\n"+
		"Apps on a disk that is not connected can look missing.\n\n", view.Plural(len(offered), "item"))
	var chosen []audit.Item
	for i, item := range offered {
		fmt.Fprintf(p.stdout, "[%d/%d] %s\n      %s\n      Deletes: %s.\n",
			i+1, len(offered), view.Title(item), view.Printable(item.Reason), strings.Join(view.RemovalParts(item.Removal), ", "))
		answer, err := in.choose(ctx, "      Remove? [y/N/q] ")
		if err != nil {
			return err
		}
		if answer == 'q' {
			break
		}
		if answer == 'y' {
			chosen = append(chosen, item)
		}
	}
	if len(chosen) == 0 {
		fmt.Fprintf(p.stdout, "\nNothing selected. %s\n", unchanged)
		return nil
	}

	plan, err := prune.NewPlan(r, chosen)
	if err != nil {
		return err
	}
	fmt.Fprintf(p.stdout, "\n== Review\n\n")
	for _, item := range chosen {
		fmt.Fprintf(p.stdout, "  %s\n", view.Title(item))
	}
	fmt.Fprintf(p.stdout, "\n  In total: %s.\n", strings.Join(view.RemovalParts(plan.Removal()), ", "))
	p.announce(s)
	if ok, err := in.confirm(ctx, "Type yes to remove them: "); err != nil || !ok {
		return p.refused(err)
	}

	res, err := s.Apply(ctx, plan)
	if err != nil {
		return err
	}
	fmt.Fprintf(p.stdout, "\nRemoved: %s.\nTo put them back: notif-audit --undo\n", strings.Join(view.RemovalParts(plan.Removal()), ", "))
	p.list("There again already (its program may still be in use, or macOS wrote it back):", res.Returned)
	p.checked(res.CheckErr, s.Restart != nil && len(res.Returned) == 0, "None of them came back.")
	return nil
}

// undo shows the last removal and puts it back.
func (p program) undo(ctx context.Context, s *prune.System) error {
	last, err := s.LastRemoval()
	if err != nil {
		return err
	}
	fmt.Fprintf(p.stdout, "The last removal was on %s:\n\n", last.Created.Local().Format(time.DateTime))
	for _, e := range last.Entries {
		fmt.Fprintf(p.stdout, "  preferences entry  %s\n", view.BundleID(e.BundleID))
	}
	for _, src := range last.Sources {
		fmt.Fprintf(p.stdout, "  source             %s of %s\n", view.Printable(src.Path), view.BundleID(src.BundleID))
	}
	for _, a := range last.Apps {
		fmt.Fprintf(p.stdout, "  database app       %s, %s\n", view.BundleID(a.Identifier), view.Plural(int(a.Notifications), "stored notification"))
	}
	if last.State == prune.StatePrepared {
		fmt.Fprintln(p.stdout, "\n  It was interrupted. Only what it did remove is put back.")
	}
	p.announce(s)
	if ok, err := newPrompter(p.stdin, p.stdout).confirm(ctx, "Type yes to put them back: "); err != nil || !ok {
		return p.refused(err)
	}

	res, err := s.Undo(ctx, last)
	if err != nil {
		return err
	}
	fmt.Fprintln(p.stdout, "\nThe removal is undone.")
	p.list("Left alone, because it is there again or has no entry to return to:", res.Skipped)
	p.list("Put back, but gone again:", res.Missing)
	p.checked(res.CheckErr, s.Restart != nil && len(res.Missing) == 0, "Everything is still there.")
	return nil
}

func (p program) announce(s *prune.System) {
	fmt.Fprintf(p.stdout, "\n  Backup: a new folder in %s\n  It holds both stores, with the text of stored notifications.\n", view.Printable(s.BackupDir))
	if s.Restart != nil {
		fmt.Fprintln(p.stdout, "  The notification services are restarted afterwards.")
	}
	fmt.Fprintln(p.stdout)
}

func (p program) refused(err error) error {
	if err == nil {
		fmt.Fprintln(p.stdout, unchanged)
	}
	return err
}

func (p program) list(heading string, lines []string) {
	if len(lines) == 0 {
		return
	}
	fmt.Fprintln(p.stdout, heading)
	for _, l := range lines {
		fmt.Fprintf(p.stdout, "  %s\n", view.Printable(l))
	}
}

func (p program) checked(err error, good bool, message string) {
	if err != nil {
		fmt.Fprintf(p.stdout, "Warning: the change is complete, but the result could not be checked: %s\n"+
			"Log out and in again, then run notif-audit.\n", view.Printable(err.Error()))
	} else if good {
		fmt.Fprintln(p.stdout, message)
	}
}

// prompter asks questions. It reads in its own goroutine, so that Ctrl-C works
// while it waits for an answer; the goroutine ends with the program, or with
// the input.
type prompter struct {
	out   io.Writer
	lines <-chan string // closed at the end of the input
}

func newPrompter(in io.Reader, out io.Writer) *prompter {
	lines := make(chan string)
	go func() {
		defer close(lines)
		for s := bufio.NewScanner(in); s.Scan(); {
			lines <- s.Text()
		}
	}()
	return &prompter{out: out, lines: lines}
}

var errInterrupted = errors.New("interrupted, nothing was changed")

func (p *prompter) ask(ctx context.Context, question string) (answer string, more bool, err error) {
	fmt.Fprint(p.out, question)
	select {
	case <-ctx.Done():
		fmt.Fprintln(p.out)
		return "", false, errInterrupted
	case answer, more = <-p.lines:
		if !more {
			fmt.Fprintln(p.out)
		}
		return strings.ToLower(strings.TrimSpace(answer)), more, nil
	}
}

// choose returns 'y', 'n' or 'q'. The end of the input means 'q'.
func (p *prompter) choose(ctx context.Context, question string) (byte, error) {
	for {
		answer, more, err := p.ask(ctx, question)
		if err != nil {
			return 0, err
		}
		switch {
		case !more:
			return 'q', nil
		case answer == "":
			return 'n', nil
		case answer == "y" || answer == "n" || answer == "q":
			return answer[0], nil
		}
	}
}

// confirm accepts only the whole word yes.
func (p *prompter) confirm(ctx context.Context, question string) (bool, error) {
	answer, _, err := p.ask(ctx, question)
	return answer == "yes", err
}
