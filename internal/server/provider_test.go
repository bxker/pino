package server_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/bxker/vesta/internal/oidc"
	"github.com/bxker/vesta/internal/oidc/oidctest"
	"github.com/bxker/vesta/internal/testkit"
)

func withProvider(t *testing.T) (*testkit.Kit, *oidctest.Provider) {
	t.Helper()
	f, p := testkit.Setup(t), oidctest.Start(t)
	c, err := oidc.New(oidc.Config{Issuer: p.URL, ID: oidctest.ClientID, Secret: oidctest.Secret, Name: "Test"})
	f.OK(err)
	f.Server.Provider = c
	return f, p
}

// begin returns where the browser is sent, and the cookie it keeps meanwhile.
func begin(f *testkit.Kit, route, body string) (addr, cookie string) {
	f.Helper()
	w := f.Do("POST", "/api/auth/"+route, testkit.JSON, body)
	var out struct{ URL string }
	f.OK(json.Unmarshal([]byte(f.Want(200, w)), &out))
	c := w.Result().Cookies()[0]
	if c.SameSite != http.SameSiteLaxMode || !c.HttpOnly || !c.Secure || !strings.HasPrefix(c.Name, "__Host-") {
		f.Error("cookie", c)
	}
	return out.URL, c.Name + "=" + c.Value
}

// comeBack is the browser arriving from the provider, which holds back the session's cookie.
func comeBack(f *testkit.Kit, q url.Values, cookie string) (result string, w *httptest.ResponseRecorder) {
	f.Helper()
	f.As(cookie, func() { w = f.Do("GET", "/api/auth/provider/callback?"+q.Encode(), "", "") })
	f.Want(303, w)
	return strings.TrimPrefix(w.Header().Get("Location"), "/#provider="), w
}

func sessionOf(w *httptest.ResponseRecorder) string {
	for _, c := range w.Result().Cookies() {
		if c.Name == "__Host-vesta" {
			return c.Name + "=" + c.Value
		}
	}
	return ""
}

var password = `{"auth":"` + testkit.Proof("pw ana@example.com") + `"}`

func TestLinkThenSignIn(t *testing.T) {
	f, p := withProvider(t)
	try := func(subject string) (string, string) {
		addr, c := begin(f, "provider", `{}`)
		r, w := comeBack(f, p.Visit(addr, subject), c)
		return r, sessionOf(w)
	}
	// Even an identity with ana's own email opens nothing until she links it.
	p.Claims = func(c map[string]any) { c["email"] = "ana@example.com"; c["email_verified"] = true }
	if r, s := try("github|1"); r != "not_linked" || s != "" {
		t.Fatal("unlinked:", r, s)
	}
	addr, c := begin(f, "provider/link", password)
	if r, w := comeBack(f, p.Visit(addr, "github|1"), c); r != "linked" || sessionOf(w) != "" {
		t.Fatal("linking:", r)
	}
	r, s := try("github|1")
	if r != "signed-in" || s == "" {
		t.Fatal("linked:", r)
	}
	f.As(s, func() {
		me := f.Want(200, f.Do("GET", "/api/auth/me", "", ""))
		if !strings.Contains(me, `"email":"ana@example.com"`) || !strings.Contains(me, `"provider":"Test"`) {
			t.Error(me)
		}
		// Being signed in this way isn't knowing the password.
		f.Want(403, f.Do("POST", "/api/auth/provider/link", testkit.JSON, `{"auth":"`+testkit.Proof("x")+`"}`))
	})
	if r, _ := try("github|2"); r != "not_linked" {
		t.Error("someone else at the same provider:", r)
	}
	if !strings.Contains(string(testkit.Start(t, f.Dir).AccountsFile()), "github|1") {
		t.Error("the link wasn't saved")
	}
	// Removing the link ends it.
	var me struct{ Logins []struct{ ID string } }
	f.OK(json.Unmarshal([]byte(f.Want(200, f.Do("GET", "/api/auth/me", "", ""))), &me))
	f.Want(200, f.Do("POST", "/api/auth/provider/unlink", testkit.JSON, `{"id":"`+me.Logins[0].ID+`"}`))
	if r, _ := try("github|1"); r != "not_linked" {
		t.Error("after removing it:", r)
	}
}

func TestOneIdentityOneAccount(t *testing.T) {
	f, p := withProvider(t)
	addr, c := begin(f, "provider/link", password)
	comeBack(f, p.Visit(addr, "github|1"), c)
	f.As(f.Join("ben@example.com", "p2"), func() {
		addr, c := begin(f, "provider/link", `{"auth":"`+testkit.Proof("pw ben@example.com")+`"}`)
		if r, _ := comeBack(f, p.Visit(addr, "github|1"), c); r != "taken" {
			t.Error(r)
		}
	})
}

func TestLinkNeedsThePasswordAndALiveSession(t *testing.T) {
	f, p := withProvider(t)
	f.Want(403, f.Do("POST", "/api/auth/provider/link", testkit.JSON, `{"auth":"`+testkit.Proof("wrong")+`"}`))
	addr, c := begin(f, "provider/link", password)
	f.Want(200, f.Do("POST", "/api/auth/logout", testkit.JSON, `{}`))
	if r, _ := comeBack(f, p.Visit(addr, "github|1"), c); r != "sign_in" {
		t.Error("linked after signing out:", r)
	}
	f.As("", func() { f.Want(401, f.Do("POST", "/api/auth/provider/link", testkit.JSON, password)) })
}

func TestCallbackOnlyForTheBrowserThatBegan(t *testing.T) {
	f, p := withProvider(t)
	addr, c := begin(f, "provider/link", password)
	comeBack(f, p.Visit(addr, "github|1"), c)
	addr, c = begin(f, "provider", `{}`)
	_, other := begin(f, "provider", `{}`)
	for name, cookie := range map[string]string{"no cookie": "", "another try's cookie": other, "made up": "__Host-vesta-provider=AAAA"} {
		if r, w := comeBack(f, p.Visit(addr, "github|1"), cookie); r != "expired" || sessionOf(w) != "" {
			t.Error(name, r)
		}
	}
	q := p.Visit(addr, "github|1")
	q.Set("state", "x")
	if r, _ := comeBack(f, q, c); r != "expired" {
		t.Error("wrong state:", r)
	}
	q = p.Visit(addr, "github|1")
	if r, _ := comeBack(f, url.Values{"error": {"access_denied"}, "state": q["state"]}, c); r != "cancelled" {
		t.Error(r)
	}
	if r, _ := comeBack(f, url.Values{"code": {"nope"}, "state": q["state"]}, c); r != "failed" {
		t.Error(r)
	}
}

func TestProviderOffOrDown(t *testing.T) {
	f := testkit.Setup(t)
	f.Want(404, f.Do("POST", "/api/auth/provider", testkit.JSON, `{}`))
	c, err := oidc.New(oidc.Config{Issuer: "http://127.0.0.1:1", ID: "x", Secret: "y", Name: "Test"})
	f.OK(err)
	f.Server.Provider = c
	f.Want(502, f.Do("POST", "/api/auth/provider", testkit.JSON, `{}`))
	f.Want(403, f.Do("POST", "/api/auth/provider", "", `{}`)) // another site can't start one
	f.Login("ana@example.com", "pw ana@example.com")
}
