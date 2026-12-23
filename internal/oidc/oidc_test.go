package oidc_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"strings"
	"testing"
	"time"

	"github.com/bxker/vesta/internal/b64"
	"github.com/bxker/vesta/internal/oidc"
	"github.com/bxker/vesta/internal/oidc/oidctest"
)

const back = "https://vesta.example/callback"

func client(t *testing.T, p *oidctest.Provider) *oidc.Provider {
	t.Helper()
	c, err := oidc.New(oidc.Config{Issuer: p.URL, ID: oidctest.ClientID, Secret: oidctest.Secret, Name: "Test"})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func signIn(t *testing.T, p *oidctest.Provider, c *oidc.Provider) (oidc.Identity, error) {
	t.Helper()
	f, addr, err := c.Begin(context.Background(), back)
	if err != nil {
		return oidc.Identity{}, err
	}
	return c.Finish(context.Background(), f, p.Visit(addr, "github|1").Get("code"))
}

func TestSignIn(t *testing.T) {
	for _, alg := range []string{"RS256", "ES256"} {
		p := oidctest.Start(t)
		p.Alg = alg
		c := client(t, p)
		who, err := signIn(t, p, c)
		if err != nil || who != (oidc.Identity{Issuer: p.URL, Subject: "github|1", Label: "github|1@example.com"}) {
			t.Error(alg, who, err)
		}
		if _, err := signIn(t, p, c); err != nil || p.Asked["/keys"] != 1 {
			t.Error("asked for the keys again", p.Asked, err)
		}
	}
}

func TestWrongAnswersAreRefused(t *testing.T) {
	set := func(k string, v any) func(map[string]any) { return func(c map[string]any) { c[k] = v } }
	now := time.Now().Unix()
	for name, change := range map[string]func(map[string]any){
		"issuer": set("iss", "https://evil.example"), "audience": set("aud", "other-app"), "no audience": set("aud", nil),
		"several audiences, no party": set("aud", []string{oidctest.ClientID, "other-app"}), "party": set("azp", "other-app"),
		"expired": set("exp", now-120), "no expiry": set("exp", nil), "future": set("iat", now+600),
		"nonce": set("nonce", "another"), "no nonce": set("nonce", nil), "no subject": set("sub", ""), "long subject": set("sub", strings.Repeat("a", 256)),
	} {
		p := oidctest.Start(t)
		p.Claims = change
		if who, err := signIn(t, p, client(t, p)); err == nil {
			t.Error(name, "accepted", who)
		}
	}
	forge := func(alg, kid string, sig func(text string) string) func(string, string) string {
		return func(_, body string) string {
			text := b64.Encode([]byte(`{"alg":"`+alg+`","kid":"`+kid+`"}`)) + "." + body
			return text + "." + sig(text)
		}
	}
	mac := func(text string) string {
		h := hmac.New(sha256.New, []byte(oidctest.Secret))
		h.Write([]byte(text))
		return b64.Encode(h.Sum(nil))
	}
	junk := func(string) string { return b64.Encode(make([]byte, 64)) }
	for name, token := range map[string]func(string, string) string{
		"no signature":          forge("none", "k1-RS256", func(string) string { return "" }),
		"shared secret":         forge("HS256", "k1-RS256", mac),
		"shared secret key":     forge("HS256", "shared", mac),
		"another key":           forge("RS256", "k9", junk),
		"wrong signature":       forge("RS256", "k1-RS256", junk),
		"wrong EC signature":    forge("ES256", "k1-ES256", junk),
		"the other kind of key": forge("ES256", "k1-RS256", junk),
		"empty":                 func(string, string) string { return "" },
		"not base64":            func(string, string) string { return "?.?.?" },
	} {
		p := oidctest.Start(t)
		p.Token = token
		if who, err := signIn(t, p, client(t, p)); err == nil {
			t.Error(name, "accepted", who)
		}
	}
}

func TestCodeNeedsItsOwnVerifier(t *testing.T) {
	p := oidctest.Start(t)
	c := client(t, p)
	_, addr, err := c.Begin(context.Background(), back)
	if err != nil {
		t.Fatal(err)
	}
	other, _, err := c.Begin(context.Background(), back)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Finish(context.Background(), other, p.Visit(addr, "x").Get("code")); err == nil {
		t.Error("a code from another sign-in was accepted")
	}
}

func TestNewSigningKey(t *testing.T) {
	p := oidctest.Start(t)
	c := client(t, p)
	if _, err := signIn(t, p, c); err != nil {
		t.Fatal(err)
	}
	p.Rotate("k2")
	if _, err := signIn(t, p, c); err == nil {
		t.Error("asked for keys again right away")
	}
	c.SetClock(func() time.Time { return time.Now().Add(30 * time.Second) })
	if _, err := signIn(t, p, c); err != nil {
		t.Error("the new key was not picked up:", err)
	}
}

func TestDiscovery(t *testing.T) {
	for name, change := range map[string]func(map[string]string){
		"another issuer":  func(m map[string]string) { m["issuer"] = "https://evil.example" },
		"plain http":      func(m map[string]string) { m["token_endpoint"] = "http://evil.example/token" },
		"missing address": func(m map[string]string) { delete(m, "jwks_uri") },
	} {
		p := oidctest.Start(t)
		p.Meta = change
		if _, err := signIn(t, p, client(t, p)); err == nil {
			t.Error(name, "accepted")
		}
	}
}

func TestSettings(t *testing.T) {
	if p, err := oidc.New(oidc.Config{Name: "x"}); p != nil || err != nil {
		t.Error("should be off", p, err)
	}
	for _, c := range []oidc.Config{
		{Issuer: "https://a.example"}, {Issuer: "https://a.example", ID: "x"}, {ID: "x", Secret: "y"},
		{Issuer: "http://a.example", ID: "x", Secret: "y"}, {Issuer: "a.example", ID: "x", Secret: "y"},
	} {
		if _, err := oidc.New(c); err == nil {
			t.Error("accepted", c)
		}
	}
}
