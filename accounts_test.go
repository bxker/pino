package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// The server never looks inside keys, so tests use stand-ins of the right shape.
var sealed = b64(make([]byte, 60))

func proof(s string) string { return b64(mac([]byte("test"), []byte(s))) }

func newCredentials(password string) string {
	return `"kdf":{"salt":"` + b64(make([]byte, 16)) + `","m":65536,"t":3,"p":1},"auth":"` + proof(password) + `","key":"` + sealed + `"`
}

// newAccount's password is "pw <email>" and its recovery code "code <email>".
func newAccount(email string) string {
	return `"email":"` + email + `",` + newCredentials("pw "+email) + `,"recovery":{"auth":"` + proof("code "+email) + `","key":"` + sealed + `"}`
}

func (f *fixture) as(cookie string, run func()) {
	old := f.cookie
	f.cookie = cookie
	defer func() { f.cookie = old }()
	run()
}

func (f *fixture) post(url, body string) (int, string) {
	w := f.do("POST", url, appJSON, body)
	return w.Code, w.Body.String()
}

// invite makes one as the current person and returns what the link would carry.
func (f *fixture) invite(person string) string {
	f.Helper()
	var out struct{ ID string }
	json.Unmarshal([]byte(f.want(200, f.do("POST", f.api("invite"), appJSON, `{"auth":"`+proof("link")+`","key":"`+sealed+`","person":"`+person+`"}`))), &out)
	return `"id":"` + out.ID + `","auth":"` + proof("link") + `"`
}

// join invites a new account into the current household, and returns its cookie.
func (f *fixture) join(email, person string) (cookie string) {
	f.Helper()
	link := f.invite(person)
	f.as("", func() {
		w := f.do("POST", "/api/auth/join", appJSON, `{`+link+`,"key":"`+sealed+`","account":{`+newAccount(email)+`}}`)
		f.want(200, w)
		cookie = cookieOf(w)
	})
	return cookie
}

func (f *fixture) login(email, password string) (cookie string) {
	f.Helper()
	f.as("", func() {
		w := f.do("POST", "/api/auth/login", appJSON, `{"email":"`+email+`","auth":"`+proof(password)+`"}`)
		f.want(200, w)
		cookie = cookieOf(w)
	})
	return cookie
}

func (f *fixture) accountID(email string) string {
	x := f.accounts.byEmail(email)
	if x == nil {
		f.Fatal("no account", email)
	}
	return x.ID
}

func TestSetupNeedsTheCode(t *testing.T) {
	f := start(t, t.TempDir())
	body := func(code string) string {
		return `{"code":"` + code + `",` + newAccount("ana@example.com") + `,"household":{"key":"` + sealed + `","label":"` + sealed + `"}}`
	}
	if _, s := f.post("/api/auth/me", "{}"); s != `{"data":false,"setup":true,"signedIn":false}` {
		t.Error(s)
	}
	f.want(403, f.do("POST", "/api/auth/setup", appJSON, body("AAAA-AAAA")))
	f.want(403, f.do("POST", "/api/auth/setup", appJSON, body("")))
	code := strings.ToLower(strings.ReplaceAll(f.accounts.setupCode, "-", ""))
	f.want(200, f.do("POST", "/api/auth/setup", appJSON, body(code)))
	f.want(409, f.do("POST", "/api/auth/setup", appJSON, body(code)))
	f.want(409, f.do("POST", "/api/auth/setup", appJSON, body("")))
	if _, s := f.post("/api/auth/me", "{}"); s != `{"setup":false,"signedIn":false}` {
		t.Error(s)
	}
	if again := start(t, f.dir); again.accounts.setupCode != "" {
		t.Error("a new setup code after setup")
	}
}

// Every route that touches a household, asked for by someone signed out, by someone from
// another household, and by a member who was removed.
func TestOnlyMembersGetIn(t *testing.T) {
	f := setup(t)
	f.want(200, f.do("PUT", f.api(docA), appJSON, `{"secret":true}`))
	var photo struct{ URL string }
	json.Unmarshal([]byte(f.want(200, f.do("POST", f.api("assets"), "image/png", "png"))), &photo)

	ben := f.join("ben@example.com", "")
	cat := f.join("cat@example.com", "")
	home := f.hid
	f.as(cat, func() { // cat has a household of her own, and leaves ana's
		var out struct{ Household string }
		json.Unmarshal([]byte(f.want(200, f.do("POST", "/api/auth/household", appJSON, `{"key":"`+sealed+`","label":"`+sealed+`"}`))), &out)
		f.want(200, f.do("POST", f.api("remove-member"), appJSON, `{"account":"`+f.accountID("cat@example.com")+`"}`))
		f.hid = out.Household
		f.want(200, f.do("PUT", f.api(docA), appJSON, `{"cats":true}`))
		if got := f.want(200, f.do("GET", f.api("all"), "", "")); got != `{"docs":{"items/a":{"cats":true}}}` {
			t.Error("household data mixed up:", got)
		}
		f.hid = home
	})
	f.as(ben, func() {
		f.want(200, f.do("GET", f.api("all"), "", ""))
		f.want(200, f.do("GET", photo.URL, "", ""))
	})
	f.want(200, f.do("POST", f.api("remove-member"), appJSON, `{"account":"`+f.accountID("ben@example.com")+`"}`))

	for who, c := range map[string]struct {
		cookie string
		code   int
	}{"signed out": {"", 401}, "made-up cookie": {"__Host-pino=" + randomID(32), 401}, "removed": {ben, 403}, "another household": {cat, 403}} {
		f.as(c.cookie, func() {
			for _, q := range [][3]string{
				{"GET", "all"}, {"GET", "events"}, {"GET", "members"}, {"PUT", docA, `{"x":1}`}, {"DELETE", docA}, {"POST", "assets", "png"},
				{"POST", "label", `{"label":"` + sealed + `"}`}, {"POST", "claim", `{"person":"p1"}`}, {"POST", "invite", `{"auth":"` + proof("x") + `","key":"` + sealed + `"}`},
				{"POST", "cancel-invite", `{}`}, {"POST", "remove-member", `{"account":"x"}`}, {"POST", "owner", `{"account":"x","owner":true}`}, {"POST", "nope", `{}`},
			} {
				if w := f.do(q[0], f.api(q[1]), appJSON, q[2]); w.Code != c.code || strings.Contains(w.Body.String(), "secret") {
					t.Errorf("%s: %s %s: %d %s", who, q[0], q[1], w.Code, w.Body)
				}
			}
			if w := f.do("GET", photo.URL, "", ""); w.Code != 401 && w.Code != 404 {
				t.Errorf("%s got the photo: %d", who, w.Code)
			}
		})
	}
	f.as("", func() {
		for _, p := range []string{"/api/auth/devices", "/api/auth/logout", "/api/auth/password", "/api/auth/recovery", "/api/auth/household", "/api/auth/remove-device", "/api/push/key", "/api/push/subscribe", "/api/db/all", "/api/anything"} {
			f.want(401, f.do("POST", p, appJSON, `{}`))
		}
	})
	if got := f.want(200, f.do("GET", f.api("all"), "", "")); got != `{"docs":{"items/a":{"secret":true}}}` {
		t.Error("changed by someone who shouldn't:", got)
	}
}

func TestSigningIn(t *testing.T) {
	f := setup(t)
	for _, body := range []string{`{"email":"ana@example.com","auth":"` + proof("wrong") + `"}`, `{"email":"nobody@example.com","auth":"` + proof("pw ana@example.com") + `"}`, `{"email":"ana@example.com"}`} {
		f.want(403, f.do("POST", "/api/auth/login", appJSON, body))
	}
	f.login(" ANA@Example.com ", "pw ana@example.com")

	// Unknown emails get a steady, made-up answer, so nobody can tell who has an account.
	_, a := f.post("/api/auth/params", `{"email":"nobody@example.com"}`)
	_, b := f.post("/api/auth/params", `{"email":"Nobody@example.com"}`)
	_, c := f.post("/api/auth/params", `{"email":"someone@example.com"}`)
	if a != b || a == c || !strings.HasSuffix(a, `","m":65536,"t":3,"p":1}`) {
		t.Error(a, b, c)
	}
	w := f.do("POST", "/api/auth/login", appJSON, `{"email":"ana@example.com","auth":"`+proof("pw ana@example.com")+`"}`)
	if c := w.Result().Cookies()[0]; !c.HttpOnly || !c.Secure || c.SameSite != 3 || c.Path != "/" || c.Domain != "" || c.Name != "__Host-pino" {
		t.Error("cookie:", c)
	}
	// Nothing that could sign someone in, or unlock anything, is in the file as it was sent.
	f.accounts.flush()
	file, _ := f.accounts.file.encode()
	for _, secret := range []string{proof("pw ana@example.com"), proof("code ana@example.com"), strings.TrimPrefix(f.cookie, "__Host-pino=")} {
		if strings.Contains(string(file), secret) {
			t.Error("accounts.json holds a secret in the clear")
		}
	}
}

func TestGuessingIsSlowedDown(t *testing.T) {
	f := setup(t)
	now := time.Now()
	f.accounts.now = func() time.Time { return now }
	try := func(pw string) int {
		code, _ := f.post("/api/auth/login", `{"email":"ana@example.com","auth":"`+proof(pw)+`"}`)
		return code
	}
	for range 5 {
		if c := try("guess"); c != 403 {
			t.Fatal(c)
		}
	}
	if c := try("pw ana@example.com"); c != 429 {
		t.Error("the right password must wait too:", c)
	}
	guesses := 0
	for end := now.Add(24 * time.Hour); now.Before(end); now = now.Add(time.Second) {
		if try("guess") == 403 {
			guesses++
		}
	}
	if guesses > 150 {
		t.Errorf("%d guesses in a day", guesses)
	}
	now = now.Add(20 * time.Minute)
	if c := try("pw ana@example.com"); c != 200 {
		t.Error(c)
	}
	if c := try("guess"); c != 403 {
		t.Error("still counting after signing in:", c)
	}
}

func TestPasswordAndRecovery(t *testing.T) {
	f := setup(t)
	other := f.login("ana@example.com", "pw ana@example.com")
	next := `"password":{` + newCredentials("new") + `}`
	f.want(403, f.do("POST", "/api/auth/password", appJSON, `{"auth":"`+proof("wrong")+`",`+next+`}`))
	weak := strings.Replace(next, `"m":65536`, `"m":1024`, 1)
	f.want(400, f.do("POST", "/api/auth/password", appJSON, `{"auth":"`+proof("pw ana@example.com")+`",`+weak+`}`))
	f.want(200, f.do("POST", "/api/auth/password", appJSON, `{"auth":"`+proof("pw ana@example.com")+`",`+next+`}`))
	f.want(200, f.do("GET", f.api("all"), "", ""))
	f.as(other, func() { f.want(401, f.do("GET", f.api("all"), "", "")) })
	f.want(403, f.do("POST", "/api/auth/login", appJSON, `{"email":"ana@example.com","auth":"`+proof("pw ana@example.com")+`"}`))

	f.want(200, f.do("POST", "/api/auth/recovery", appJSON, `{"auth":"`+proof("new")+`","recovery":{"auth":"`+proof("code 2")+`","key":"`+sealed+`"}}`))
	code := func(c string) string { return `"email":"ana@example.com","auth":"` + proof(c) + `"` }
	f.want(403, f.do("POST", "/api/auth/recover", appJSON, `{`+code("code ana@example.com")+`}`)) // replaced
	f.want(200, f.do("POST", "/api/auth/recover", appJSON, `{`+code("code 2")+`}`))
	last := `,"password":{` + newCredentials("last") + `}}`
	f.want(403, f.do("POST", "/api/auth/reset", appJSON, `{`+code("wrong")+last))
	f.want(200, f.do("POST", "/api/auth/reset", appJSON, `{`+code("code 2")+last))
	f.want(401, f.do("GET", f.api("all"), "", "")) // signed out everywhere
	f.cookie = f.login("ana@example.com", "last")
	f.want(200, f.do("GET", f.api("all"), "", ""))
}

func TestInvites(t *testing.T) {
	f := setup(t)
	link := f.invite("p2")
	join := func(email string) string {
		return `{` + link + `,"key":"` + sealed + `","account":{` + newAccount(email) + `}}`
	}
	f.as("", func() {
		f.want(404, f.do("POST", "/api/auth/invite", appJSON, strings.Replace(`{`+link+`}`, proof("link"), proof("guess"), 1)))
		f.want(200, f.do("POST", "/api/auth/invite", appJSON, `{`+link+`}`))
		f.want(409, f.do("POST", "/api/auth/join", appJSON, join("ana@example.com"))) // doesn't use it up
		f.want(200, f.do("POST", "/api/auth/join", appJSON, join("ben@example.com")))
		f.want(404, f.do("POST", "/api/auth/join", appJSON, join("eve@example.com"))) // once only
	})
	if members, _, _ := f.accounts.roster(session{Account: f.accountID("ana@example.com")}, f.hid); len(members) != 2 || members[1].Person != "p2" || members[1].Owner {
		t.Error(members)
	}

	link = f.invite("")
	f.accounts.now = func() time.Time { return time.Now().Add(inviteLife + time.Minute) }
	f.want(404, f.do("POST", "/api/auth/invite", appJSON, `{`+link+`}`))
	f.accounts.now = time.Now

	link = f.invite("")
	f.want(200, f.do("POST", f.api("cancel-invite"), appJSON, `{`+link+`}`))
	f.want(404, f.do("POST", "/api/auth/invite", appJSON, `{`+link+`}`))

	// An invite made by someone who is then removed must not let them back in.
	ben := f.login("ben@example.com", "pw ben@example.com")
	f.as(ben, func() { link = f.invite("") })
	f.want(200, f.do("POST", f.api("remove-member"), appJSON, `{"account":"`+f.accountID("ben@example.com")+`"}`))
	f.as(ben, func() { f.want(404, f.do("POST", "/api/auth/join", appJSON, `{`+link+`,"key":"`+sealed+`"}`)) })

	// Someone who already has an account joins with it.
	link = f.invite("")
	f.as(ben, func() {
		f.want(200, f.do("POST", "/api/auth/join", appJSON, `{`+link+`,"key":"`+sealed+`"}`))
		f.want(200, f.do("GET", f.api("all"), "", ""))
	})
}

func TestOwners(t *testing.T) {
	f := setup(t)
	ben := f.join("ben@example.com", "")
	ana, benID := `{"account":"`+f.accountID("ana@example.com")+`"`, `{"account":"`+f.accountID("ben@example.com")+`"`
	f.as(ben, func() {
		f.want(403, f.do("POST", f.api("remove-member"), appJSON, ana+`}`))
		f.want(403, f.do("POST", f.api("owner"), appJSON, benID+`,"owner":true}`))
	})
	f.want(409, f.do("POST", f.api("remove-member"), appJSON, ana+`}`))
	f.want(409, f.do("POST", f.api("owner"), appJSON, ana+`,"owner":false}`))
	f.want(200, f.do("POST", f.api("owner"), appJSON, benID+`,"owner":true}`))
	f.want(200, f.do("POST", f.api("remove-member"), appJSON, ana+`}`)) // now she can leave
	f.want(403, f.do("GET", f.api("all"), "", ""))
	f.as(ben, func() { f.want(200, f.do("GET", f.api("all"), "", "")) })
}

func TestClaimingAPerson(t *testing.T) {
	f := setup(t)
	f.want(200, f.do("POST", f.api("claim"), appJSON, `{"person":"p1"}`))
	f.want(400, f.do("POST", f.api("claim"), appJSON, `{"person":""}`))
	f.as(f.join("ben@example.com", "p1"), func() { // taken: he gets to pick
		if _, s := f.post("/api/auth/me", "{}"); !strings.Contains(s, `"person":""`) {
			t.Error(s)
		}
		f.want(409, f.do("POST", f.api("claim"), appJSON, `{"person":"p1"}`))
		f.want(200, f.do("POST", f.api("claim"), appJSON, `{"person":"p2"}`))
	})
}

func TestSessions(t *testing.T) {
	f := setup(t)
	other := f.login("ana@example.com", "pw ana@example.com")
	ben := f.join("ben@example.com", "")
	var out struct{ Devices []deviceInfo }
	json.Unmarshal([]byte(f.want(200, f.do("GET", "/api/auth/devices", "", ""))), &out)
	if len(out.Devices) != 2 {
		t.Fatal(out)
	}
	for _, d := range out.Devices {
		if !d.Current {
			f.as(ben, func() { f.do("POST", "/api/auth/remove-device", appJSON, `{"id":"`+d.ID+`"}`) })
			f.as(other, func() { f.want(200, f.do("GET", f.api("all"), "", "")) }) // not ben's to remove
			f.want(200, f.do("POST", "/api/auth/remove-device", appJSON, `{"id":"`+d.ID+`"}`))
		}
	}
	f.as(other, func() { f.want(401, f.do("GET", f.api("all"), "", "")) })
	f.want(200, f.do("GET", f.api("all"), "", ""))
	f.accounts.now = func() time.Time { return time.Now().Add(sessionIdle + time.Hour) }
	f.want(401, f.do("GET", f.api("all"), "", ""))
}

func TestDeviceNames(t *testing.T) {
	for ua, want := range map[string]string{
		"Mozilla/5.0 (iPhone; CPU iPhone OS 18_7 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/26.0 Mobile/15E148 Safari/604.1": "iPhone, Safari",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 18_7 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Mobile/15E148":                           "iPhone app",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36 Edg/140.0.0.0":           "Windows PC, Edge",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36":                   "Mac, Chrome",
		"curl/8": "Unknown device",
	} {
		if got := deviceName(ua); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

// Notifications follow membership: each household reaches its own members only, and a
// device that was signed out gets nothing.
func TestNotificationsStayInTheHousehold(t *testing.T) {
	inZone(t, "America/New_York")
	f, o, phones := pushSetup(t)
	first := f.hid
	task := func(title string) {
		f.want(200, f.do("PUT", f.api("doc?path=items/t"), appJSON, `{"type":"task","title":"`+title+`","due":"2027-01-04","who":[]}`))
	}
	task("Ours")
	ben := f.login("ben@example.com", "pw ben@example.com")
	f.as(ben, func() {
		var out struct{ Household string }
		json.Unmarshal([]byte(f.want(200, f.do("POST", "/api/auth/household", appJSON, `{"key":"`+sealed+`","label":"`+sealed+`"}`))), &out)
		f.hid = out.Household
		task("Cabin")
		f.hid = first
	})
	f.push.tick(context.Background(), moment(t, "2027-01-04", "08:00"))
	equal(t, o.take(t, phones), "ana: Today / Ours", "ben: Today / Ours", "ben: Today / Cabin")

	f.want(200, f.do("POST", f.api("remove-member"), appJSON, `{"account":"`+f.accountID("ben@example.com")+`"}`))
	f.want(200, f.do("POST", "/api/auth/logout", appJSON, "{}"))
	f.push.st.Sent, f.push.st.LastRun = map[string]int64{}, 0
	f.push.tick(context.Background(), moment(t, "2027-01-04", "08:00"))
	equal(t, o.take(t, phones), "ben: Today / Cabin")
}
