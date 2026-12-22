package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// Accounts, households, invites and sessions, kept in accounts.json.
//
// Keys are made and unlocked in the browser (app/auth.js). A password becomes two
// independent values there: one proves who you are and comes here, the other unlocks the
// account key and never does. Everything this file calls a key is encrypted ("sealed")
// and opaque to the server:
//
//	password or recovery code -> account key -> household key -> (next step) the data
//
// An invite holds a household key sealed with a secret that only its link carries.

// kdf is how a password is stretched in the browser (Argon2id). The server only stores
// it, and refuses settings weaker than OWASP's minimum.
type kdf struct {
	Salt string `json:"salt"`
	M    int    `json:"m"` // KiB
	T    int    `json:"t"`
	P    int    `json:"p"`
}

// credentials come from the browser whenever a password is set.
type credentials struct {
	KDF  kdf    `json:"kdf"`
	Auth string `json:"auth"` // proof of the password, 32 bytes
	Key  string `json:"key"`  // account key, sealed with the password
}

// recovery comes from the browser whenever a recovery code is made.
type recovery struct {
	Auth string `json:"auth"` // proof of the code, 32 bytes
	Key  string `json:"key"`  // account key, sealed with the code
}

type account struct {
	ID          string `json:"id"`
	Email       string `json:"email"`
	KDF         kdf    `json:"kdf"`
	Auth        string `json:"auth"` // SHA-256 of the proof
	Key         string `json:"key"`
	RecoverAuth string `json:"recoverAuth"` // SHA-256 of the proof
	RecoverKey  string `json:"recoverKey"`
	Created     int64  `json:"created"`
}

type household struct {
	ID      string `json:"id"`
	Label   string `json:"label"` // its name, sealed with the household key
	Dir     string `json:"dir"`   // under DATA_DIR; "" for the first household
	Created int64  `json:"created"`
}

type member struct {
	Account   string `json:"account"`
	Household string `json:"household"`
	Owner     bool   `json:"owner"`
	Person    string `json:"person"` // who they are in the household's own list of people
	Key       string `json:"key"`    // household key, sealed with the account key
	Joined    int64  `json:"joined"`
}

type invite struct {
	ID        string `json:"id"`
	Household string `json:"household"`
	By        string `json:"by"`
	Person    string `json:"person"`
	Auth      string `json:"auth"` // SHA-256 of the proof the link carries
	Key       string `json:"key"`  // household key, sealed with the link's secret
	Expires   int64  `json:"expires"`
}

type session struct {
	ID      string `json:"id"`
	Account string `json:"account"`
	Device  string `json:"device"`
	Created int64  `json:"created"`
	Seen    int64  `json:"seen"`
}

type accountsState struct {
	Secret     string                `json:"secret"` // makes up salts for emails without an account
	Accounts   map[string]*account   `json:"accounts"`
	Households map[string]*household `json:"households"`
	Members    []member              `json:"members"`
	Invites    map[string]*invite    `json:"invites"`
	Sessions   map[string]*session   `json:"sessions"` // by SHA-256 of the cookie
}

const (
	sessionIdle   = 180 * 24 * time.Hour
	inviteLife    = 7 * 24 * time.Hour
	maxHouseholds = 20 // per account
	maxMembers    = 20 // per household
	maxInvites    = 20 // per household
)

type accounts struct {
	file      *stateFile
	mu        sync.Mutex
	st        accountsState
	setupCode string // set only while there are no accounts
	tries     map[string]*attempts
	now       func() time.Time
}

// problem is an error the person can act on.
type problem struct {
	status        int
	code, message string
}

func (p *problem) Error() string { return p.message }

var (
	errSignIn    = &problem{401, "sign_in", "Please sign in."}
	errDenied    = &problem{403, "permission_denied", "You don't have access to that."}
	errOwnerOnly = &problem{403, "permission_denied", "Only an owner of this household can do that."}
	errInvite    = &problem{404, "not_found", "This invite has expired or was already used. Ask for a new one."}
	errBad       = &problem{400, "invalid_argument", "That request doesn't look right."}
)

func openAccounts(dir string) (*accounts, error) {
	a := &accounts{tries: map[string]*attempts{}, now: time.Now}
	a.file = newStateFile(filepath.Join(dir, "accounts.json"), 0o600, func() ([]byte, error) {
		a.mu.Lock()
		defer a.mu.Unlock()
		return marshal(a.st)
	})
	raw, err := os.ReadFile(a.file.path)
	if err == nil {
		err = json.Unmarshal(raw, &a.st)
		if err == nil && a.st.Secret == "" {
			err = errors.New("incomplete")
		}
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("accounts.json unreadable, refusing to start so nothing is overwritten: %w", err)
	}
	if a.st.Secret == "" {
		a.st.Secret = randomID(32)
	}
	if a.st.Accounts == nil {
		a.st.Accounts = map[string]*account{}
	}
	if a.st.Households == nil {
		a.st.Households = map[string]*household{}
	}
	if a.st.Invites == nil {
		a.st.Invites = map[string]*invite{}
	}
	if a.st.Sessions == nil {
		a.st.Sessions = map[string]*session{}
	}
	if len(a.st.Accounts) == 0 {
		a.setupCode = newSetupCode()
	}
	return a, nil
}

func (a *accounts) flush() error { return a.file.flush() }

// save writes accounts.json now: an account or a key must not be lost to a crash.
// Call it without holding mu.
func (a *accounts) save() error {
	a.file.changed()
	return a.file.flush()
}

/* ---------- small pieces ---------- */

func randomID(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return b64(b)
}

// newSetupCode is short enough to type: 40 random bits, and guesses are throttled.
func newSetupCode() string {
	const letters = "ABCDEFGHJKMNPQRSTVWXYZ0123456789"
	b := make([]byte, 8)
	rand.Read(b)
	for i := range b {
		b[i] = letters[b[i]%32]
	}
	return string(b[:4]) + "-" + string(b[4:])
}

func hash(s string) string {
	sum := sha256.Sum256([]byte(s))
	return b64(sum[:])
}

func same(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }

func cleanEmail(s string) (string, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	name, domain, ok := strings.Cut(s, "@")
	return s, ok && name != "" && domain != "" && len(s) <= 254 && !strings.ContainsAny(s, " \t\r\n<>\"")
}

func isProof(s string) bool  { return len(unb64(s)) == 32 }
func isSealed(s string) bool { n := len(unb64(s)); return n >= 28 && n <= 400 }
func isPerson(s string) bool { return s == "" || (len(s) <= 60 && segment.MatchString(s)) }

func (c credentials) ok() bool {
	k := c.KDF
	return len(unb64(k.Salt)) == 16 && k.M >= 19456 && k.M <= 1<<20 && k.T >= 2 && k.T <= 20 && k.P >= 1 && k.P <= 8 && isProof(c.Auth) && isSealed(c.Key)
}

func (r recovery) ok() bool { return isProof(r.Auth) && isSealed(r.Key) }

/* ---------- slowing down guesses ---------- */

type attempts struct {
	n     int
	until time.Time
}

// attempt counts a try at something secret, and refuses it while too many have failed.
// Every try counts as a failure until succeeded is called, so parallel guesses count too.
func (a *accounts) attempt(what string) error {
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
		return &problem{429, "too_many", fmt.Sprintf("Too many tries. Wait %s and try again.", waitText(wait))}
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

func (a *accounts) succeeded(what string) { delete(a.tries, what) }

func waitText(d time.Duration) string {
	if d <= time.Minute {
		return fmt.Sprintf("%d seconds", int(d.Seconds())+1)
	}
	return fmt.Sprintf("%d minutes", int(d.Minutes())+1)
}

/* ---------- sessions ---------- */

// newSession returns the cookie's value. Call it with mu held.
func (a *accounts) newSession(acct, device string) string {
	token, now := randomID(32), a.now().UnixMilli()
	if r := []rune(device); len(r) > 60 {
		device = string(r[:60])
	}
	a.st.Sessions[hash(token)] = &session{ID: randomID(9), Account: acct, Device: device, Created: now, Seen: now}
	return token
}

// who returns the session behind a cookie. Unused sessions end after sessionIdle.
func (a *accounts) who(token string) (session, bool) {
	if token == "" {
		return session{}, false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	key, now := hash(token), a.now()
	s := a.st.Sessions[key]
	if s == nil || a.st.Accounts[s.Account] == nil {
		return session{}, false
	}
	if a.idle(s) {
		delete(a.st.Sessions, key)
		a.file.changed()
		return session{}, false
	}
	if now.Sub(time.UnixMilli(s.Seen)) > time.Hour {
		s.Seen = now.UnixMilli()
		a.file.changed()
	}
	return *s, true
}

// alive: is this session still signed in, and still in this household?
func (a *accounts) alive(s session, hid string) bool {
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
func (a *accounts) endSessions(match func(*session) bool) {
	for k, s := range a.st.Sessions {
		if match(s) {
			delete(a.st.Sessions, k)
		}
	}
}

// contact is where a household's notifications may go: one signed-in device of a member.
type contact struct {
	account string
	person  string
	several bool // the account has other households too
}

// reach lists the signed-in devices of a household's members, by session id.
func (a *accounts) reach(hid string) map[string]contact {
	a.mu.Lock()
	defer a.mu.Unlock()
	count, out := map[string]int{}, map[string]contact{}
	for _, m := range a.st.Members {
		count[m.Account]++
	}
	for _, s := range a.st.Sessions {
		if m, ok := a.membership(s.Account, hid); ok && !a.idle(s) {
			out[s.ID] = contact{s.Account, m.Person, count[s.Account] > 1}
		}
	}
	return out
}

func (a *accounts) idle(s *session) bool {
	return a.now().Sub(time.UnixMilli(s.Seen)) > sessionIdle
}

type deviceInfo struct {
	ID      string `json:"id"`
	Device  string `json:"device"`
	Created int64  `json:"created"`
	Seen    int64  `json:"seen"`
	Current bool   `json:"current"`
}

func (a *accounts) devices(s session) []deviceInfo {
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []deviceInfo
	for _, x := range a.st.Sessions {
		if x.Account == s.Account {
			out = append(out, deviceInfo{x.ID, x.Device, x.Created, x.Seen, x.ID == s.ID})
		}
	}
	slices.SortFunc(out, func(x, y deviceInfo) int { return int(y.Seen/1000 - x.Seen/1000) })
	return out
}

// signOut ends one of the account's own sessions.
func (a *accounts) signOut(s session, id string) error {
	a.mu.Lock()
	a.endSessions(func(x *session) bool { return x.Account == s.Account && x.ID == id })
	a.mu.Unlock()
	return a.save()
}

/* ---------- signing up and in ---------- */

func (a *accounts) byEmail(email string) *account {
	for _, x := range a.st.Accounts {
		if x.Email == email {
			return x
		}
	}
	return nil
}

// params returns how to stretch a password for this email. For an email without an
// account the answer is made up but steady, so it doesn't say which emails have one.
func (a *accounts) params(email string) kdf {
	email, _ = cleanEmail(email)
	a.mu.Lock()
	defer a.mu.Unlock()
	if x := a.byEmail(email); x != nil {
		return x.KDF
	}
	h := hmac.New(sha256.New, []byte(a.st.Secret))
	h.Write([]byte(email))
	return kdf{Salt: b64(h.Sum(nil)[:16]), M: 65536, T: 3, P: 1}
}

type signup struct {
	Email string `json:"email"`
	credentials
	Recovery recovery `json:"recovery"`
}

// create adds an account. Call it with mu held.
func (a *accounts) create(s signup) (*account, error) {
	email, ok := cleanEmail(s.Email)
	if !ok {
		return nil, &problem{400, "invalid_argument", "That doesn't look like an email address."}
	}
	if !s.credentials.ok() || !s.Recovery.ok() {
		return nil, errBad
	}
	if a.byEmail(email) != nil {
		return nil, &problem{409, "exists", "There's already an account with that email. Sign in instead."}
	}
	x := &account{ID: randomID(12), Email: email, KDF: s.KDF, Auth: hash(s.Auth), Key: s.Key, RecoverAuth: hash(s.Recovery.Auth), RecoverKey: s.Recovery.Key, Created: a.now().UnixMilli()}
	a.st.Accounts[x.ID] = x
	return x, nil
}

func (a *accounts) needsSetup() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.st.Accounts) == 0
}

type newHousehold struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

func (n newHousehold) ok() bool { return isSealed(n.Key) && isSealed(n.Label) }

// setup makes the first account. It owns the first household, which is whatever data
// was already on the server.
func (a *accounts) setup(code string, s signup, h newHousehold, device string) (token string, err error) {
	err = func() error {
		a.mu.Lock()
		defer a.mu.Unlock()
		if len(a.st.Accounts) > 0 {
			return &problem{409, "exists", "Pino is already set up. Sign in, or ask for an invite."}
		}
		if err := a.attempt("setup"); err != nil {
			return err
		}
		if !same(strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(code), "-", "")), strings.ReplaceAll(a.setupCode, "-", "")) {
			return &problem{403, "wrong_code", "That setup code isn't right. It's in the server's log, and changes when Pino restarts."}
		}
		a.succeeded("setup")
		if !h.ok() {
			return errBad
		}
		x, err := a.create(s)
		if err != nil {
			return err
		}
		hh := &household{ID: randomID(9), Label: h.Label, Created: a.now().UnixMilli()}
		a.st.Households[hh.ID] = hh
		a.st.Members = append(a.st.Members, member{Account: x.ID, Household: hh.ID, Owner: true, Key: h.Key, Joined: a.now().UnixMilli()})
		token, a.setupCode = a.newSession(x.ID, device), ""
		return nil
	}()
	if err != nil {
		return "", err
	}
	return token, a.save()
}

func (a *accounts) login(email, auth, device string) (token string, err error) {
	err = func() error {
		a.mu.Lock()
		defer a.mu.Unlock()
		email, _ := cleanEmail(email)
		if err := a.attempt("login:" + email); err != nil {
			return err
		}
		x := a.byEmail(email)
		if x == nil || !same(hash(auth), x.Auth) {
			return &problem{403, "wrong_password", "That email and password don't match."}
		}
		a.succeeded("login:" + email)
		token = a.newSession(x.ID, device)
		return nil
	}()
	if err != nil {
		return "", err
	}
	return token, a.save()
}

// recoverable checks a recovery code. Call it with mu held.
func (a *accounts) recoverable(email, auth string) (*account, error) {
	email, _ = cleanEmail(email)
	if err := a.attempt("recover:" + email); err != nil {
		return nil, err
	}
	x := a.byEmail(email)
	if x == nil || !same(hash(auth), x.RecoverAuth) {
		return nil, &problem{403, "wrong_code", "That email and recovery code don't match."}
	}
	a.succeeded("recover:" + email)
	return x, nil
}

func (a *accounts) recoverKey(email, auth string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	x, err := a.recoverable(email, auth)
	if err != nil {
		return "", err
	}
	return x.RecoverKey, nil
}

// reset sets a new password with the recovery code, and signs out every device.
func (a *accounts) reset(email, auth string, c credentials, device string) (token string, err error) {
	err = func() error {
		a.mu.Lock()
		defer a.mu.Unlock()
		x, err := a.recoverable(email, auth)
		if err != nil {
			return err
		}
		if !c.ok() {
			return errBad
		}
		x.KDF, x.Auth, x.Key = c.KDF, hash(c.Auth), c.Key
		a.endSessions(func(s *session) bool { return s.Account == x.ID })
		token = a.newSession(x.ID, device)
		return nil
	}()
	if err != nil {
		return "", err
	}
	return token, a.save()
}

// confirm checks the password again before something sensitive. Call it with mu held.
func (a *accounts) confirm(s session, auth string) (*account, error) {
	if err := a.attempt("confirm:" + s.Account); err != nil {
		return nil, err
	}
	x := a.st.Accounts[s.Account]
	if x == nil || !same(hash(auth), x.Auth) {
		return nil, &problem{403, "wrong_password", "That password isn't right."}
	}
	a.succeeded("confirm:" + s.Account)
	return x, nil
}

// changePassword also signs out every other device.
func (a *accounts) changePassword(s session, old string, c credentials) error {
	err := func() error {
		a.mu.Lock()
		defer a.mu.Unlock()
		x, err := a.confirm(s, old)
		if err != nil {
			return err
		}
		if !c.ok() {
			return errBad
		}
		x.KDF, x.Auth, x.Key = c.KDF, hash(c.Auth), c.Key
		a.endSessions(func(o *session) bool { return o.Account == s.Account && o.ID != s.ID })
		return nil
	}()
	if err != nil {
		return err
	}
	return a.save()
}

func (a *accounts) changeRecovery(s session, auth string, r recovery) error {
	err := func() error {
		a.mu.Lock()
		defer a.mu.Unlock()
		x, err := a.confirm(s, auth)
		if err != nil {
			return err
		}
		if !r.ok() {
			return errBad
		}
		x.RecoverAuth, x.RecoverKey = hash(r.Auth), r.Key
		return nil
	}()
	if err != nil {
		return err
	}
	return a.save()
}

/* ---------- households ---------- */

// membership needs mu held.
func (a *accounts) membership(acct, hid string) (*member, bool) {
	for i := range a.st.Members {
		if m := &a.st.Members[i]; m.Account == acct && m.Household == hid {
			return m, true
		}
	}
	return nil, false
}

// home returns a household the account is in.
func (a *accounts) home(acct, hid string) (household, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, ok := a.membership(acct, hid); !ok {
		return household{}, false
	}
	return *a.st.Households[hid], true
}

type myHousehold struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Key    string `json:"key"`
	Owner  bool   `json:"owner"`
	Person string `json:"person"`
}

type me struct {
	SignedIn   bool          `json:"signedIn"`
	Account    string        `json:"account"`
	Email      string        `json:"email"`
	KDF        kdf           `json:"kdf"`
	Key        string        `json:"key"`
	Households []myHousehold `json:"households"`
}

func (a *accounts) me(s session) me {
	a.mu.Lock()
	defer a.mu.Unlock()
	x := a.st.Accounts[s.Account]
	out := me{true, x.ID, x.Email, x.KDF, x.Key, []myHousehold{}}
	for _, m := range a.st.Members {
		if m.Account == x.ID {
			out.Households = append(out.Households, myHousehold{m.Household, a.st.Households[m.Household].Label, m.Key, m.Owner, m.Person})
		}
	}
	return out
}

// all lists every household, the first one first.
func (a *accounts) all() []household {
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []household
	for _, h := range a.st.Households {
		out = append(out, *h)
	}
	slices.SortFunc(out, func(x, y household) int { return strings.Compare(x.Dir, y.Dir) })
	return out
}

func (a *accounts) addHousehold(s session, n newHousehold) (household, error) {
	h, err := func() (household, error) {
		a.mu.Lock()
		defer a.mu.Unlock()
		if !n.ok() {
			return household{}, errBad
		}
		count := 0
		for _, m := range a.st.Members {
			if m.Account == s.Account {
				count++
			}
		}
		if count >= maxHouseholds {
			return household{}, &problem{409, "too_many", "That's the most households one account can have."}
		}
		id := randomID(9)
		h := &household{ID: id, Label: n.Label, Dir: "households/" + id, Created: a.now().UnixMilli()}
		a.st.Households[id] = h
		a.st.Members = append(a.st.Members, member{Account: s.Account, Household: id, Owner: true, Key: n.Key, Joined: h.Created})
		return *h, nil
	}()
	if err != nil {
		return h, err
	}
	return h, a.save()
}

// change runs f with the caller's membership, then saves.
func (a *accounts) change(s session, hid string, ownerOnly bool, f func(m *member) error) error {
	err := func() error {
		a.mu.Lock()
		defer a.mu.Unlock()
		m, ok := a.membership(s.Account, hid)
		if !ok {
			return errDenied
		}
		if ownerOnly && !m.Owner {
			return errOwnerOnly
		}
		return f(m)
	}()
	if err != nil {
		return err
	}
	return a.save()
}

func (a *accounts) relabel(s session, hid, label string) error {
	return a.change(s, hid, false, func(*member) error {
		if !isSealed(label) {
			return errBad
		}
		a.st.Households[hid].Label = label
		return nil
	})
}

// claim says who a member is in the household's list of people.
func (a *accounts) claim(s session, hid, person string) error {
	return a.change(s, hid, false, func(m *member) error {
		if person == "" || !isPerson(person) {
			return errBad
		}
		for _, o := range a.st.Members {
			if o.Household == hid && o.Account != s.Account && o.Person == person {
				return &problem{409, "taken", "Someone else in this household is already that person."}
			}
		}
		m.Person = person
		return nil
	})
}

type memberInfo struct {
	Account string `json:"account"`
	Email   string `json:"email"`
	Owner   bool   `json:"owner"`
	Person  string `json:"person"`
	Joined  int64  `json:"joined"`
	You     bool   `json:"you"`
}

type inviteInfo struct {
	ID      string `json:"id"`
	Person  string `json:"person"`
	Expires int64  `json:"expires"`
}

func (a *accounts) roster(s session, hid string) (members []memberInfo, invites []inviteInfo, err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, ok := a.membership(s.Account, hid); !ok {
		return nil, nil, errDenied
	}
	invites = []inviteInfo{}
	for _, m := range a.st.Members {
		if m.Household == hid {
			members = append(members, memberInfo{m.Account, a.st.Accounts[m.Account].Email, m.Owner, m.Person, m.Joined, m.Account == s.Account})
		}
	}
	for _, i := range a.st.Invites {
		if i.Household == hid && i.Expires > a.now().UnixMilli() {
			invites = append(invites, inviteInfo{i.ID, i.Person, i.Expires})
		}
	}
	slices.SortFunc(invites, func(x, y inviteInfo) int { return int((x.Expires - y.Expires) / 1000) })
	return members, invites, nil
}

// removeMember takes someone out, or lets them leave. The last owner has to stay, so a
// household is never left without one.
func (a *accounts) removeMember(s session, hid, acct string) error {
	return a.change(s, hid, acct != s.Account, func(*member) error {
		m, ok := a.membership(acct, hid)
		if !ok {
			return &problem{404, "not_found", "They're not in this household."}
		}
		if m.Owner && a.owners(hid) == 1 {
			return &problem{409, "last_owner", "Make someone else an owner first."}
		}
		a.st.Members = slices.DeleteFunc(a.st.Members, func(m member) bool { return m.Account == acct && m.Household == hid })
		for id, i := range a.st.Invites { // an invite they made shouldn't let them back in
			if i.Household == hid && i.By == acct {
				delete(a.st.Invites, id)
			}
		}
		return nil
	})
}

func (a *accounts) owners(hid string) (n int) {
	for _, m := range a.st.Members {
		if m.Household == hid && m.Owner {
			n++
		}
	}
	return n
}

func (a *accounts) setOwner(s session, hid, acct string, owner bool) error {
	return a.change(s, hid, true, func(*member) error {
		m, ok := a.membership(acct, hid)
		if !ok {
			return &problem{404, "not_found", "They're not in this household."}
		}
		if !owner && m.Owner && a.owners(hid) == 1 {
			return &problem{409, "last_owner", "A household needs at least one owner."}
		}
		m.Owner = owner
		return nil
	})
}

/* ---------- invites ---------- */

type newInvite struct {
	Auth   string `json:"auth"`
	Key    string `json:"key"`
	Person string `json:"person"`
}

func (a *accounts) addInvite(s session, hid string, n newInvite) (inviteInfo, error) {
	var out inviteInfo
	err := a.change(s, hid, false, func(*member) error {
		if !isProof(n.Auth) || !isSealed(n.Key) || !isPerson(n.Person) {
			return errBad
		}
		now, count := a.now(), 0
		for id, i := range a.st.Invites {
			if i.Expires <= now.UnixMilli() {
				delete(a.st.Invites, id)
			} else if i.Household == hid {
				count++
			}
		}
		if count >= maxInvites {
			return &problem{409, "too_many", "There are too many open invites. Cancel one first."}
		}
		i := &invite{ID: randomID(9), Household: hid, By: s.Account, Person: n.Person, Auth: hash(n.Auth), Key: n.Key, Expires: now.Add(inviteLife).UnixMilli()}
		a.st.Invites[i.ID] = i
		out = inviteInfo{i.ID, i.Person, i.Expires}
		return nil
	})
	return out, err
}

func (a *accounts) cancelInvite(s session, hid, id string) error {
	return a.change(s, hid, false, func(*member) error {
		if i := a.st.Invites[id]; i != nil && i.Household == hid {
			delete(a.st.Invites, id)
		}
		return nil
	})
}

// find needs mu held.
func (a *accounts) findInvite(id, auth string) (*invite, error) {
	i := a.st.Invites[id]
	if i == nil || i.Expires <= a.now().UnixMilli() || !same(hash(auth), i.Auth) {
		return nil, errInvite
	}
	return i, nil
}

type openedInvite struct {
	Household string `json:"household"`
	Label     string `json:"label"`
	Key       string `json:"key"`
	Member    bool   `json:"member"` // the caller is already in it
}

func (a *accounts) openInvite(s *session, id, auth string) (openedInvite, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	i, err := a.findInvite(id, auth)
	if err != nil {
		return openedInvite{}, err
	}
	out := openedInvite{Household: i.Household, Label: a.st.Households[i.Household].Label, Key: i.Key}
	if s != nil {
		_, out.Member = a.membership(s.Account, i.Household)
	}
	return out, nil
}

// join uses an invite up, for the signed-in account or a new one.
func (a *accounts) join(s *session, id, auth, key string, n *signup, device string) (hid, token string, err error) {
	err = func() error {
		a.mu.Lock()
		defer a.mu.Unlock()
		i, err := a.findInvite(id, auth)
		if err != nil {
			return err
		}
		if !isSealed(key) || (s == nil) == (n == nil) {
			return errBad
		}
		count, person := 0, i.Person
		for _, m := range a.st.Members {
			if m.Household == i.Household {
				count++
				if m.Person == person {
					person = "" // taken since the invite was made; they can pick again
				}
			}
		}
		if count >= maxMembers {
			return &problem{409, "too_many", "This household is full."}
		}
		var acct string
		if s != nil {
			acct = s.Account
			if _, already := a.membership(acct, i.Household); already {
				return &problem{409, "exists", "You're already in this household."}
			}
		} else {
			x, err := a.create(*n)
			if err != nil {
				return err
			}
			acct = x.ID
			token = a.newSession(acct, device)
		}
		a.st.Members = append(a.st.Members, member{Account: acct, Household: i.Household, Person: person, Key: key, Joined: a.now().UnixMilli()})
		delete(a.st.Invites, id)
		hid = i.Household
		return nil
	}()
	if err != nil {
		return "", "", err
	}
	return hid, token, a.save()
}
