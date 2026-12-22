package account

import (
	"slices"
	"time"
)

// newSession returns the cookie's value. Call it with mu held.
func (a *Accounts) newSession(acct, device string) string {
	token, now := randomID(32), a.now().UnixMilli()
	if r := []rune(device); len(r) > 60 {
		device = string(r[:60])
	}
	a.st.Sessions[Hash(token)] = &Session{ID: randomID(9), Account: acct, Device: device, Created: now, Seen: now}
	return token
}

// Session returns the session behind a cookie. Unused sessions end after sessionIdle.
func (a *Accounts) Session(token string) (Session, bool) {
	if token == "" {
		return Session{}, false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	key, now := Hash(token), a.now()
	s := a.st.Sessions[key]
	if s == nil || a.st.Accounts[s.Account] == nil {
		return Session{}, false
	}
	if a.idle(s) {
		delete(a.st.Sessions, key)
		a.file.Changed()
		return Session{}, false
	}
	if now.Sub(time.UnixMilli(s.Seen)) > time.Hour {
		s.Seen = now.UnixMilli()
		a.file.Changed()
	}
	return *s, true
}

// Alive: is this session still signed in, and still in this household?
func (a *Accounts) Alive(s Session, hid string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, x := range a.st.Sessions {
		if x.ID == s.ID {
			_, ok := a.membership(s.Account, hid)
			return ok
		}
	}
	return false
}

// endSessions signs devices out. Their live updates and notifications stop with them:
// both check alive or reach before every send. Call it with mu held.
func (a *Accounts) endSessions(match func(*Session) bool) {
	for k, s := range a.st.Sessions {
		if match(s) {
			delete(a.st.Sessions, k)
		}
	}
}

// Contact is where a household's notifications may go: one signed-in device of a member.
type Contact struct {
	Account string
	Person  string
	Several bool // the account has other households too
}

// Reach lists the signed-in devices of a household's members, by session id.
func (a *Accounts) Reach(hid string) map[string]Contact {
	a.mu.Lock()
	defer a.mu.Unlock()
	count, out := map[string]int{}, map[string]Contact{}
	for _, m := range a.st.Members {
		count[m.Account]++
	}
	for _, s := range a.st.Sessions {
		if m, ok := a.membership(s.Account, hid); ok && !a.idle(s) {
			out[s.ID] = Contact{s.Account, m.Person, count[s.Account] > 1}
		}
	}
	return out
}

func (a *Accounts) idle(s *Session) bool {
	return a.now().Sub(time.UnixMilli(s.Seen)) > sessionIdle
}

type DeviceInfo struct {
	ID      string `json:"id"`
	Device  string `json:"device"`
	Created int64  `json:"created"`
	Seen    int64  `json:"seen"`
	Current bool   `json:"current"`
}

func (a *Accounts) Devices(s Session) []DeviceInfo {
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []DeviceInfo
	for _, x := range a.st.Sessions {
		if x.Account == s.Account {
			out = append(out, DeviceInfo{x.ID, x.Device, x.Created, x.Seen, x.ID == s.ID})
		}
	}
	slices.SortFunc(out, func(x, y DeviceInfo) int { return int(y.Seen/1000 - x.Seen/1000) })
	return out
}

// SignOut ends one of the account's own sessions.
func (a *Accounts) SignOut(s Session, id string) error {
	a.mu.Lock()
	a.endSessions(func(x *Session) bool { return x.Account == s.Account && x.ID == id })
	a.mu.Unlock()
	return a.save()
}
