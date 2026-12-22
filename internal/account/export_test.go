package account

import "time"

// What the tests need besides what the other packages use.

const (
	InviteLife  = inviteLife
	SessionIdle = sessionIdle
)

// SetClock replaces the time accounts go by.
func (a *Accounts) SetClock(now func() time.Time) { a.now = now }
