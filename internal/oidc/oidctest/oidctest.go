// Package oidctest is a sign-in provider for tests. It checks what a real one would, and can
// be told to answer wrongly.
package oidctest

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/bxker/vesta/internal/b64"
)

const ClientID, Secret = "vesta-app", "s3cret:/+"

type Provider struct {
	URL string

	mu     sync.Mutex
	rsa    *rsa.PrivateKey
	ec     *ecdsa.PrivateKey
	kid    string
	codes  map[string]url.Values
	Claims func(c map[string]any)           // changes the ID token's contents
	Token  func(head, claims string) string // replaces the whole token
	Alg    string                           // RS256 or ES256
	Meta   func(m map[string]string)        // changes the discovery document
	Asked  map[string]int                   // requests by path
}

func Start(t testing.TB) *Provider {
	t.Helper()
	r, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	e, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	p := &Provider{rsa: r, ec: e, kid: "k1", Alg: "RS256", codes: map[string]url.Values{}, Asked: map[string]int{}}
	s := httptest.NewServer(p)
	t.Cleanup(s.Close)
	p.URL = s.URL
	return p
}

// Rotate makes the provider sign with another key id from now on.
func (p *Provider) Rotate(kid string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.kid = kid
}

// Visit does what a person signing in as subject does, and returns the code and state their
// browser is sent back with.
func (p *Provider) Visit(address, subject string) url.Values {
	u, _ := url.Parse(address)
	q := u.Query()
	q.Set("subject", subject)
	code := rand.Text()
	p.mu.Lock()
	defer p.mu.Unlock()
	p.codes[code] = q
	return url.Values{"code": {code}, "state": {q.Get("state")}}
}

func (p *Provider) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.Asked[r.URL.Path]++
	send := func(code int, v any) {
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(v)
	}
	switch r.URL.Path {
	case "/.well-known/openid-configuration":
		m := map[string]string{"issuer": p.URL, "authorization_endpoint": p.URL + "/auth?x=1", "token_endpoint": p.URL + "/token", "jwks_uri": p.URL + "/keys"}
		if p.Meta != nil {
			p.Meta(m)
		}
		send(200, m)
	case "/keys":
		pub := p.ec.PublicKey
		send(200, map[string]any{"keys": []map[string]string{
			{"kty": "RSA", "use": "sig", "kid": p.kid + "-RS256", "n": b64.Encode(p.rsa.N.Bytes()), "e": "AQAB"},
			{"kty": "EC", "crv": "P-256", "kid": p.kid + "-ES256", "x": b64.Encode(pub.X.FillBytes(make([]byte, 32))), "y": b64.Encode(pub.Y.FillBytes(make([]byte, 32)))},
			{"kty": "oct", "kid": "shared", "k": "AAAA"},
		}})
	case "/auth": // for a browser: signs in as ?as=, or the last subject used
		q := r.URL.Query()
		q.Set("subject", "github|1")
		code := rand.Text()
		p.codes[code] = q
		http.Redirect(w, r, q.Get("redirect_uri")+"?"+url.Values{"code": {code}, "state": {q.Get("state")}}.Encode(), http.StatusSeeOther)
	case "/token":
		id, secret, _ := r.BasicAuth()
		q := p.codes[r.PostFormValue("code")]
		delete(p.codes, r.PostFormValue("code"))
		sum := sha256.Sum256([]byte(r.PostFormValue("code_verifier")))
		if id != url.QueryEscape(ClientID) || secret != url.QueryEscape(Secret) || q == nil || q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") != b64.Encode(sum[:]) || q.Get("redirect_uri") != r.PostFormValue("redirect_uri") || q.Get("client_id") != ClientID {
			send(400, map[string]string{"error": "invalid_grant"})
			return
		}
		now := time.Now().Unix()
		c := map[string]any{"iss": p.URL, "sub": q.Get("subject"), "aud": ClientID, "exp": now + 600, "iat": now, "nonce": q.Get("nonce"), "email": q.Get("subject") + "@example.com"}
		if p.Claims != nil {
			p.Claims(c)
		}
		send(200, map[string]string{"access_token": "x", "token_type": "bearer", "id_token": p.sign(c)})
	default:
		http.NotFound(w, r)
	}
}

func (p *Provider) sign(claims map[string]any) string {
	h, _ := json.Marshal(map[string]string{"alg": p.Alg, "kid": p.kid + "-" + p.Alg})
	c, _ := json.Marshal(claims)
	head, body := b64.Encode(h), b64.Encode(c)
	if p.Token != nil {
		return p.Token(head, body)
	}
	sum := sha256.Sum256([]byte(head + "." + body))
	var sig []byte
	if p.Alg == "ES256" {
		r, s, _ := ecdsa.Sign(rand.Reader, p.ec, sum[:])
		sig = append(r.FillBytes(make([]byte, 32)), s.FillBytes(make([]byte, 32))...)
	} else {
		sig, _ = rsa.SignPKCS1v15(rand.Reader, p.rsa, crypto.SHA256, sum[:])
	}
	return head + "." + body + "." + b64.Encode(sig)
}
