package account_test

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/bxker/vesta/internal/account"
	"github.com/bxker/vesta/internal/b64"
	"github.com/bxker/vesta/internal/testkit"
)

func TestSetupNeedsTheCode(t *testing.T) {
	f := testkit.Start(t, t.TempDir())
	body := func(code string) string {
		return `{"code":"` + code + `",` + testkit.NewAccount("ana@example.com") + `,"household":{"key":"` + testkit.Sealed + `","label":"` + testkit.Sealed + `"}}`
	}
	if _, s := f.Post("/api/auth/me", "{}"); s != `{"data":false,"setup":true,"signedIn":false}` {
		t.Error(s)
	}
	f.Want(403, f.Do("POST", "/api/auth/setup", testkit.JSON, body("AAAA-AAAA")))
	f.Want(403, f.Do("POST", "/api/auth/setup", testkit.JSON, body("")))
	code := strings.ToLower(strings.ReplaceAll(f.Accounts.SetupCode(), "-", ""))
	f.Want(200, f.Do("POST", "/api/auth/setup", testkit.JSON, body(code)))
	f.Want(409, f.Do("POST", "/api/auth/setup", testkit.JSON, body(code)))
	f.Want(409, f.Do("POST", "/api/auth/setup", testkit.JSON, body("")))
	if _, s := f.Post("/api/auth/me", "{}"); s != `{"setup":false,"signedIn":false}` {
		t.Error(s)
	}
	if again := testkit.Start(t, f.Dir); again.Accounts.SetupCode() != "" {
		t.Error("a new setup code after setup")
	}
}

func TestSigningIn(t *testing.T) {
	f := testkit.Setup(t)
	for _, body := range []string{`{"email":"ana@example.com","auth":"` + testkit.Proof("wrong") + `"}`, `{"email":"nobody@example.com","auth":"` + testkit.Proof("pw ana@example.com") + `"}`, `{"email":"ana@example.com"}`} {
		f.Want(403, f.Do("POST", "/api/auth/login", testkit.JSON, body))
	}
	f.Login(" ANA@Example.com ", "pw ana@example.com")

	// Unknown emails get a steady, made-up answer, so nobody can tell who has an account.
	_, a := f.Post("/api/auth/params", `{"email":"nobody@example.com"}`)
	_, b := f.Post("/api/auth/params", `{"email":"Nobody@example.com"}`)
	_, c := f.Post("/api/auth/params", `{"email":"someone@example.com"}`)
	if a != b || a == c || !strings.HasSuffix(a, `","m":65536,"t":3,"p":1}`) {
		t.Error(a, b, c)
	}
	w := f.Do("POST", "/api/auth/login", testkit.JSON, `{"email":"ana@example.com","auth":"`+testkit.Proof("pw ana@example.com")+`"}`)
	if c := w.Result().Cookies()[0]; !c.HttpOnly || !c.Secure || c.SameSite != 3 || c.Path != "/" || c.Domain != "" || c.Name != "__Host-vesta" {
		t.Error("cookie:", c)
	}
	// Nothing that could sign someone in, or unlock anything, is in the file as it was sent.
	file := f.AccountsFile()
	for _, secret := range []string{testkit.Proof("pw ana@example.com"), testkit.Proof("code ana@example.com"), strings.TrimPrefix(f.Cookie, "__Host-vesta=")} {
		if strings.Contains(string(file), secret) {
			t.Error("accounts.json holds a secret in the clear")
		}
	}
}

func TestGuessingIsSlowedDown(t *testing.T) {
	f := testkit.Setup(t)
	now := time.Now()
	f.Accounts.SetClock(func() time.Time { return now })
	try := func(pw string) int {
		code, _ := f.Post("/api/auth/login", `{"email":"ana@example.com","auth":"`+testkit.Proof(pw)+`"}`)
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
	f := testkit.Setup(t)
	other := f.Login("ana@example.com", "pw ana@example.com")
	next := `"password":{` + testkit.NewCredentials("new") + `}`
	f.Want(403, f.Do("POST", "/api/auth/password", testkit.JSON, `{"auth":"`+testkit.Proof("wrong")+`",`+next+`}`))
	weak := strings.Replace(next, `"m":65536`, `"m":1024`, 1)
	f.Want(400, f.Do("POST", "/api/auth/password", testkit.JSON, `{"auth":"`+testkit.Proof("pw ana@example.com")+`",`+weak+`}`))
	f.Want(200, f.Do("POST", "/api/auth/password", testkit.JSON, `{"auth":"`+testkit.Proof("pw ana@example.com")+`",`+next+`}`))
	f.Want(200, f.Do("GET", f.API("all"), "", ""))
	f.As(other, func() { f.Want(401, f.Do("GET", f.API("all"), "", "")) })
	f.Want(403, f.Do("POST", "/api/auth/login", testkit.JSON, `{"email":"ana@example.com","auth":"`+testkit.Proof("pw ana@example.com")+`"}`))

	f.Want(200, f.Do("POST", "/api/auth/recovery", testkit.JSON, `{"auth":"`+testkit.Proof("new")+`","recovery":{"auth":"`+testkit.Proof("code 2")+`","key":"`+testkit.Sealed+`"}}`))
	code := func(c string) string { return `"email":"ana@example.com","auth":"` + testkit.Proof(c) + `"` }
	f.Want(403, f.Do("POST", "/api/auth/recover", testkit.JSON, `{`+code("code ana@example.com")+`}`)) // replaced
	f.Want(200, f.Do("POST", "/api/auth/recover", testkit.JSON, `{`+code("code 2")+`}`))
	last := `,"password":{` + testkit.NewCredentials("last") + `}}`
	f.Want(403, f.Do("POST", "/api/auth/reset", testkit.JSON, `{`+code("wrong")+last))
	f.Want(200, f.Do("POST", "/api/auth/reset", testkit.JSON, `{`+code("code 2")+last))
	f.Want(401, f.Do("GET", f.API("all"), "", "")) // signed out everywhere
	f.Cookie = f.Login("ana@example.com", "last")
	f.Want(200, f.Do("GET", f.API("all"), "", ""))
}

func TestInvites(t *testing.T) {
	f := testkit.Setup(t)
	link := f.Invite("p2")
	join := func(email string) string {
		return `{` + link + `,"key":"` + testkit.Sealed + `","account":{` + testkit.NewAccount(email) + `}}`
	}
	f.As("", func() {
		f.Want(404, f.Do("POST", "/api/auth/invite", testkit.JSON, strings.Replace(`{`+link+`}`, testkit.Proof("link"), testkit.Proof("guess"), 1)))
		f.Want(200, f.Do("POST", "/api/auth/invite", testkit.JSON, `{`+link+`}`))
		f.Want(409, f.Do("POST", "/api/auth/join", testkit.JSON, join("ana@example.com"))) // doesn't use it up
		f.Want(200, f.Do("POST", "/api/auth/join", testkit.JSON, join("ben@example.com")))
		f.Want(404, f.Do("POST", "/api/auth/join", testkit.JSON, join("eve@example.com"))) // once only
	})
	if members, _, _ := f.Accounts.Roster(account.Session{Account: f.AccountID("ana@example.com")}, f.HID); len(members) != 2 || members[1].Person != "p2" || members[1].Owner {
		t.Error(members)
	}

	link = f.Invite("")
	f.Accounts.SetClock(func() time.Time { return time.Now().Add(account.InviteLife + time.Minute) })
	f.Want(404, f.Do("POST", "/api/auth/invite", testkit.JSON, `{`+link+`}`))
	f.Accounts.SetClock(time.Now)

	link = f.Invite("")
	f.Want(200, f.Do("POST", f.API("cancel-invite"), testkit.JSON, `{`+link+`}`))
	f.Want(404, f.Do("POST", "/api/auth/invite", testkit.JSON, `{`+link+`}`))

	// An invite made by someone who is then removed must not let them back in.
	ben := f.Login("ben@example.com", "pw ben@example.com")
	f.As(ben, func() { link = f.Invite("") })
	f.Want(200, f.Do("POST", f.API("remove-member"), testkit.JSON, `{"account":"`+f.AccountID("ben@example.com")+`"}`))
	f.As(ben, func() {
		f.Want(404, f.Do("POST", "/api/auth/join", testkit.JSON, `{`+link+`,"key":"`+testkit.Sealed+`"}`))
	})

	// Someone who already has an account joins with it.
	link = f.Invite("")
	f.As(ben, func() {
		f.Want(200, f.Do("POST", "/api/auth/join", testkit.JSON, `{`+link+`,"key":"`+testkit.Sealed+`"}`))
		f.Want(200, f.Do("GET", f.API("all"), "", ""))
	})
}

func TestOwners(t *testing.T) {
	f := testkit.Setup(t)
	ben := f.Join("ben@example.com", "")
	ana, benID := `{"account":"`+f.AccountID("ana@example.com")+`"`, `{"account":"`+f.AccountID("ben@example.com")+`"`
	f.As(ben, func() {
		f.Want(403, f.Do("POST", f.API("remove-member"), testkit.JSON, ana+`}`))
		f.Want(403, f.Do("POST", f.API("owner"), testkit.JSON, benID+`,"owner":true}`))
	})
	f.Want(409, f.Do("POST", f.API("remove-member"), testkit.JSON, ana+`}`))
	f.Want(409, f.Do("POST", f.API("owner"), testkit.JSON, ana+`,"owner":false}`))
	f.Want(200, f.Do("POST", f.API("owner"), testkit.JSON, benID+`,"owner":true}`))
	f.Want(200, f.Do("POST", f.API("remove-member"), testkit.JSON, ana+`}`)) // now she can leave
	f.Want(403, f.Do("GET", f.API("all"), "", ""))
	f.As(ben, func() { f.Want(200, f.Do("GET", f.API("all"), "", "")) })
}

func TestClaimingAPerson(t *testing.T) {
	f := testkit.Setup(t)
	f.Want(200, f.Do("POST", f.API("claim"), testkit.JSON, `{"person":"p1"}`))
	f.Want(400, f.Do("POST", f.API("claim"), testkit.JSON, `{"person":""}`))
	f.As(f.Join("ben@example.com", "p1"), func() { // taken: he gets to pick
		if _, s := f.Post("/api/auth/me", "{}"); !strings.Contains(s, `"person":""`) {
			t.Error(s)
		}
		f.Want(409, f.Do("POST", f.API("claim"), testkit.JSON, `{"person":"p1"}`))
		f.Want(200, f.Do("POST", f.API("claim"), testkit.JSON, `{"person":"p2"}`))
	})
}

func TestSessions(t *testing.T) {
	f := testkit.Setup(t)
	other := f.Login("ana@example.com", "pw ana@example.com")
	ben := f.Join("ben@example.com", "")
	var out struct{ Devices []account.DeviceInfo }
	json.Unmarshal([]byte(f.Want(200, f.Do("GET", "/api/auth/devices", "", ""))), &out)
	if len(out.Devices) != 2 {
		t.Fatal(out)
	}
	for _, d := range out.Devices {
		if !d.Current {
			f.As(ben, func() { f.Do("POST", "/api/auth/remove-device", testkit.JSON, `{"id":"`+d.ID+`"}`) })
			f.As(other, func() { f.Want(200, f.Do("GET", f.API("all"), "", "")) }) // not ben's to remove
			f.Want(200, f.Do("POST", "/api/auth/remove-device", testkit.JSON, `{"id":"`+d.ID+`"}`))
		}
	}
	f.As(other, func() { f.Want(401, f.Do("GET", f.API("all"), "", "")) })
	f.Want(200, f.Do("GET", f.API("all"), "", ""))
	f.Accounts.SetClock(func() time.Time { return time.Now().Add(account.SessionIdle + time.Hour) })
	f.Want(401, f.Do("GET", f.API("all"), "", ""))
}

func TestKeyPair(t *testing.T) {
	f := testkit.Setup(t)
	pair := func() string {
		k, err := ecdh.P256().GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		return `{"public":"` + b64.Encode(k.PublicKey().Bytes()) + `","private":"` + testkit.Sealed + `"}`
	}
	first := pair()
	f.Want(400, f.Do("POST", "/api/auth/key-pair", testkit.JSON, `{"public":"AAAA","private":"`+testkit.Sealed+`"}`))
	f.Want(200, f.Do("POST", "/api/auth/key-pair", testkit.JSON, first))
	f.Want(409, f.Do("POST", "/api/auth/key-pair", testkit.JSON, pair())) // the first one stays
	if _, me := f.Post("/api/auth/me", "{}"); !strings.Contains(me, first[1:len(first)-1]) {
		t.Error(me)
	}
	if again := testkit.Start(t, f.Dir); !strings.Contains(string(again.AccountsFile()), first[1:60]) {
		t.Error("not kept")
	}
	f.Cookie = ""
	f.Want(401, f.Do("POST", "/api/auth/key-pair", testkit.JSON, pair()))
}
