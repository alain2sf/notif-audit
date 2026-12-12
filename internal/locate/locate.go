package locate

import (
	"context"
	"fmt"
)

// controlID is looked up together with every request. Finder always exists, so
// a service that does not find it is not working, and its "nothing found" is
// worth nothing.
const controlID = "com.apple.finder"

// Check is the answer of one service about one bundle id.
type Check struct {
	State State
	Paths []string // bundles that exist
}

// Result holds the answers about one bundle id.
type Result struct {
	LaunchServices Check
	// Spotlight is asked only when Launch Services finds nothing. Otherwise,
	// and when it cannot answer, its state is Unknown.
	Spotlight Check
}

// State combines the answers: Present if either service found the application,
// and Missing only if both worked and found nothing.
func (r Result) State() State {
	ls, sp := r.LaunchServices.State, r.Spotlight.State
	switch {
	case ls == Present || sp == Present:
		return Present
	case ls == Missing && sp == Missing:
		return Missing
	default:
		return Unknown
	}
}

// Results are the answers to one call of Apps.
type Results struct {
	ByID map[string]Result // keyed by bundle id, as given
	// SpotlightErr tells why Spotlight could not be used. Applications that
	// Launch Services does not know are then Unknown.
	SpotlightErr error
}

// Locator looks up bundle ids.
type Locator struct {
	run Runner
}

// New returns a Locator that runs its commands with run, normally Exec.
func New(run Runner) *Locator {
	return &Locator{run: run}
}

// Apps looks up bundle ids, ignoring case, first with Launch Services and then
// with Spotlight. An empty id is Unknown. Without an answer from Launch
// Services there is nothing to report, so that is an error.
func (l *Locator) Apps(ctx context.Context, ids []string) (Results, error) {
	res := Results{ByID: make(map[string]Result, len(ids))}
	ask := []string{controlID}
	for _, id := range ids {
		if _, seen := res.ByID[id]; seen {
			continue
		}
		res.ByID[id] = Result{}
		if id != "" {
			ask = append(ask, id)
		}
	}

	found, err := l.launchServices(ctx, ask)
	if err != nil {
		return Results{}, fmt.Errorf("look up apps in Launch Services: %w", err)
	}
	var rest []string
	for i, id := range ask[1:] {
		check := checkPaths(found[i+1])
		res.ByID[id] = Result{LaunchServices: check}
		if check.State != Present {
			rest = append(rest, id)
		}
	}

	if err := l.addSpotlight(ctx, res.ByID, rest); err != nil {
		// A cancelled call has no result, rather than one that looks complete.
		if ctx.Err() != nil {
			return Results{}, ctx.Err()
		}
		res.SpotlightErr = fmt.Errorf("look up apps in Spotlight: %w", err)
	}
	return res, nil
}

func (l *Locator) addSpotlight(ctx context.Context, byID map[string]Result, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	control, err := l.spotlight(ctx, controlID)
	if err != nil {
		return err
	}
	if checkPaths(control).State != Present {
		return fmt.Errorf("it does not find %s: is indexing off?", controlID)
	}
	for _, id := range ids {
		if !searchable(id) {
			continue // stays Unknown
		}
		paths, err := l.spotlight(ctx, id)
		if err != nil {
			return err
		}
		r := byID[id]
		r.Spotlight = checkPaths(paths)
		byID[id] = r
	}
	return nil
}

// checkPaths turns the paths a service returned into its answer. Both services
// can return a bundle that has just been deleted or is on another disk.
func checkPaths(paths []string) Check {
	c := Check{State: Missing}
	for _, p := range paths {
		switch CheckPath(p) {
		case Present:
			c.Paths = append(c.Paths, p)
		case Unknown:
			c.State = Unknown
		}
	}
	if len(c.Paths) > 0 {
		c.State = Present
	}
	return c
}
