package account

import (
	"fmt"
	"time"
)

type attempts struct {
	n     int
	until time.Time
}

// attempt counts a try at something secret, and refuses it while too many have failed.
// Every try counts as a failure until succeeded is called, so parallel guesses count too.
func (a *Accounts) attempt(what string) error {
	now := a.now()
	if len(a.tries) > 10000 {
		for k, t := range a.tries {
			if now.After(t.until.Add(time.Hour)) {
				delete(a.tries, k)
			}
		}
	}
	t := a.tries[what]
	if t == nil {
		t = &attempts{}
		a.tries[what] = t
	}
	if wait := t.until.Sub(now); wait > 0 {
		return &Problem{429, "too_many", fmt.Sprintf("Too many tries. Wait %s and try again.", waitText(wait))}
	}
	if !t.until.IsZero() && now.Sub(t.until) > time.Hour {
		t.n = 0
	}
	t.n++
	if t.n >= 5 {
		t.until = now.Add(min(5*time.Second<<min(t.n-5, 10), 15*time.Minute))
	}
	return nil
}

func (a *Accounts) succeeded(what string) { delete(a.tries, what) }

func waitText(d time.Duration) string {
	if d <= time.Minute {
		return fmt.Sprintf("%d seconds", int(d.Seconds())+1)
	}
	return fmt.Sprintf("%d minutes", int(d.Minutes())+1)
}
