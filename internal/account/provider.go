package account

import (
	"slices"

	"github.com/bxker/vesta/internal/oidc"
)

const maxLogins = 5 // per account

var errUnlinked = &Problem{403, "not_linked", "That sign-in isn't linked to a Vesta account. Sign in with your password, then link it in Family & settings."}

// login is a provider identity that opens an account. It was linked by someone signed in to
// that account who also gave its password, never because an email matched.
type login struct {
	ID string `json:"id"`
	oidc.Identity
	Created int64 `json:"created"`
}

type LoginInfo struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

func sameIdentity(a, b oidc.Identity) bool { return a.Issuer == b.Issuer && a.Subject == b.Subject }

// linked needs mu held.
func (a *Accounts) linked(who oidc.Identity) *account {
	for _, x := range a.st.Accounts {
		if slices.ContainsFunc(x.Logins, func(l login) bool { return sameIdentity(l.Identity, who) }) {
			return x
		}
	}
	return nil
}

// LoginWith signs in the account this identity is linked to. The account's key stays sealed:
// a new device still needs the password to open it.
func (a *Accounts) LoginWith(who oidc.Identity, device string) (token string, err error) {
	a.mu.Lock()
	x := a.linked(who)
	if x != nil {
		token = a.newSession(x.ID, device)
	}
	a.mu.Unlock()
	if x == nil {
		return "", errUnlinked
	}
	return token, a.save()
}

// Confirm checks the password before a sign-in is linked.
func (a *Accounts) Confirm(s Session, auth string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	_, err := a.confirm(s, auth)
	return err
}

// Link adds a way to sign in. The session must still be signed in: it is some minutes since
// Confirm.
func (a *Accounts) Link(s Session, who oidc.Identity) error {
	err := func() error {
		a.mu.Lock()
		defer a.mu.Unlock()
		x := a.st.Accounts[s.Account]
		alive := false
		for _, o := range a.st.Sessions {
			alive = alive || o.ID == s.ID && o.Account == s.Account
		}
		if x == nil || !alive {
			return ErrSignIn
		}
		switch by := a.linked(who); {
		case by == x:
			return nil
		case by != nil:
			return &Problem{409, "taken", "That sign-in is already linked to another Vesta account."}
		case len(x.Logins) >= maxLogins:
			return &Problem{409, "too_many", "That's the most sign-ins one account can have. Remove one first."}
		}
		x.Logins = append(x.Logins, login{randomID(9), who, a.now().UnixMilli()})
		return nil
	}()
	if err != nil {
		return err
	}
	return a.save()
}

func (a *Accounts) Unlink(s Session, id string) error {
	a.mu.Lock()
	if x := a.st.Accounts[s.Account]; x != nil {
		x.Logins = slices.DeleteFunc(x.Logins, func(l login) bool { return l.ID == id })
	}
	a.mu.Unlock()
	return a.save()
}
