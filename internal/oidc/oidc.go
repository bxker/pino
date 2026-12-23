// Package oidc signs people in through an OpenID Connect provider, such as Dex or Keycloak.
//
// It does the authorization code flow with PKCE, and checks the provider's answer. What an
// answer is worth, and whose account it opens, is up to package account.
package oidc

import (
	"context"
	"crypto"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/bxker/vesta/internal/b64"
)

// Config comes from the VESTA_OIDC_ settings.
type Config struct {
	Issuer, ID, Secret string
	Name               string // on the button: "Sign in with <Name>"
}

type metadata struct {
	Issuer string `json:"issuer"`
	Auth   string `json:"authorization_endpoint"`
	Token  string `json:"token_endpoint"`
	Keys   string `json:"jwks_uri"`
}

// Provider is safe for use by several requests at once. It is first contacted when someone
// signs in, so Vesta starts and works without it.
type Provider struct {
	Config
	http *http.Client
	now  func() time.Time

	mu      sync.Mutex
	meta    *metadata
	keys    map[string]crypto.PublicKey
	fetched time.Time // when keys were last asked for
}

// secure: https, or this machine for working on Vesta.
func secure(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.Fragment != "" {
		return false
	}
	h := u.Hostname()
	return u.Scheme == "https" || u.Scheme == "http" && (h == "localhost" || h == "127.0.0.1" || h == "::1")
}

// New returns nil when nothing is set: signing in this way is then off.
func New(c Config) (*Provider, error) {
	if c.Issuer == "" && c.ID == "" && c.Secret == "" {
		return nil, nil
	}
	if c.Issuer == "" || c.ID == "" || c.Secret == "" {
		return nil, errors.New("set VESTA_OIDC_ISSUER, VESTA_OIDC_CLIENT_ID and VESTA_OIDC_CLIENT_SECRET together, or none of them")
	}
	if !secure(c.Issuer) {
		return nil, errors.New("VESTA_OIDC_ISSUER must be an https address")
	}
	return &Provider{Config: c, now: time.Now, http: &http.Client{
		Timeout: 10 * time.Second,
		// The client secret and codes go only to the addresses the provider named.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

func random() string {
	b := make([]byte, 32)
	rand.Read(b)
	return b64.Encode(b)
}

// Flow is one try at signing in: what the browser must bring back, and what the provider's
// answer must match. The browser keeps it, sealed by package server.
type Flow struct {
	State    string `json:"state"`
	Nonce    string `json:"nonce"`
	Verifier string `json:"verifier"`
	Redirect string `json:"redirect"`
}

// Begin returns the provider's address to send the browser to.
func (p *Provider) Begin(ctx context.Context, redirect string) (Flow, string, error) {
	m, err := p.discover(ctx)
	if err != nil {
		return Flow{}, "", err
	}
	u, err := url.Parse(m.Auth)
	if err != nil {
		return Flow{}, "", err
	}
	f := Flow{State: random(), Nonce: random(), Verifier: random(), Redirect: redirect}
	sum := sha256.Sum256([]byte(f.Verifier))
	q := u.Query()
	for k, v := range map[string]string{
		"response_type": "code", "client_id": p.ID, "redirect_uri": redirect, "scope": "openid email profile",
		"state": f.State, "nonce": f.Nonce, "code_challenge": b64.Encode(sum[:]), "code_challenge_method": "S256",
	} {
		q.Set(k, v)
	}
	u.RawQuery = q.Encode()
	return f, u.String(), nil
}

// Identity is someone at the provider. Only Issuer and Subject together say who: an email can
// change hands, so Label is just for showing.
type Identity struct {
	Issuer  string `json:"issuer"`
	Subject string `json:"subject"`
	Label   string `json:"label"`
}

// Finish trades the code for the provider's answer, and checks it. The caller has compared
// the state already.
func (p *Provider) Finish(ctx context.Context, f Flow, code string) (Identity, error) {
	m, err := p.discover(ctx)
	if err != nil {
		return Identity{}, err
	}
	form := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {f.Redirect}, "code_verifier": {f.Verifier}}
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, m.Token, strings.NewReader(form.Encode()))
	if err != nil {
		return Identity{}, err
	}
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.SetBasicAuth(url.QueryEscape(p.ID), url.QueryEscape(p.Secret))
	var out struct {
		IDToken string `json:"id_token"`
	}
	if err := p.fetch(r, &out); err != nil {
		return Identity{}, err
	}
	return p.verify(ctx, out.IDToken, f.Nonce)
}

func (p *Provider) fetch(r *http.Request, into any) error {
	r.Header.Set("Accept", "application/json")
	res, err := p.http.Do(r)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return err
	}
	if res.StatusCode != 200 {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(raw, &e) // only makes the message better
		return fmt.Errorf("%s answered %d %.100q", r.URL.Host, res.StatusCode, e.Error)
	}
	if err := json.Unmarshal(raw, into); err != nil {
		return fmt.Errorf("%s: %w", r.URL.Host, err)
	}
	return nil
}

func (p *Provider) get(ctx context.Context, addr string, into any) error {
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, addr, nil)
	if err != nil {
		return err
	}
	return p.fetch(r, into)
}

func (p *Provider) discover(ctx context.Context) (metadata, error) {
	p.mu.Lock()
	known := p.meta
	p.mu.Unlock()
	if known != nil {
		return *known, nil
	}
	var m metadata
	if err := p.get(ctx, strings.TrimSuffix(p.Issuer, "/")+"/.well-known/openid-configuration", &m); err != nil {
		return m, err
	}
	if m.Issuer != p.Issuer {
		return m, fmt.Errorf("the provider calls itself %.200q, not VESTA_OIDC_ISSUER", m.Issuer)
	}
	if !secure(m.Auth) || !secure(m.Token) || !secure(m.Keys) {
		return m, errors.New("the provider's addresses must all be https")
	}
	p.mu.Lock()
	p.meta = &m
	p.mu.Unlock()
	return m, nil
}

/* ---------- the ID token ---------- */

type audience []string

func (a *audience) UnmarshalJSON(b []byte) error {
	var one string
	if json.Unmarshal(b, &one) == nil {
		*a = audience{one}
		return nil
	}
	return json.Unmarshal(b, (*[]string)(a))
}

const leeway = time.Minute // clocks differ a little

func (p *Provider) verify(ctx context.Context, token, nonce string) (Identity, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return Identity{}, errors.New("no ID token")
	}
	var head struct {
		Alg  string   `json:"alg"`
		Kid  string   `json:"kid"`
		Crit []string `json:"crit"`
	}
	if json.Unmarshal(b64.Decode(parts[0]), &head) != nil || len(head.Crit) > 0 {
		return Identity{}, errors.New("unreadable ID token")
	}
	key, err := p.key(ctx, head.Kid)
	if err != nil {
		return Identity{}, err
	}
	if !signed(head.Alg, key, parts[0]+"."+parts[1], b64.Decode(parts[2])) {
		return Identity{}, errors.New("the ID token's signature is wrong")
	}
	var c struct {
		Issuer   string   `json:"iss"`
		Subject  string   `json:"sub"`
		Audience audience `json:"aud"`
		Party    string   `json:"azp"`
		Expires  float64  `json:"exp"`
		Issued   float64  `json:"iat"`
		Nonce    string   `json:"nonce"`
		Email    string   `json:"email"`
		User     string   `json:"preferred_username"`
		Name     string   `json:"name"`
	}
	if json.Unmarshal(b64.Decode(parts[1]), &c) != nil {
		return Identity{}, errors.New("unreadable ID token")
	}
	now, mine := p.now(), false
	for _, a := range c.Audience {
		mine = mine || a == p.ID
	}
	switch {
	case c.Issuer != p.Issuer:
		return Identity{}, errors.New("the ID token is from another issuer")
	case !mine, len(c.Audience) > 1 && c.Party == "", c.Party != "" && c.Party != p.ID:
		return Identity{}, errors.New("the ID token is for another app")
	case !now.Before(time.Unix(int64(c.Expires), 0).Add(leeway)):
		return Identity{}, errors.New("the ID token has expired")
	case time.Unix(int64(c.Issued), 0).After(now.Add(leeway)):
		return Identity{}, errors.New("the ID token is from the future")
	case nonce == "" || c.Nonce != nonce:
		return Identity{}, errors.New("the ID token is for another sign-in")
	case c.Subject == "" || len(c.Subject) > 255:
		return Identity{}, errors.New("the ID token doesn't say who")
	}
	label := c.Email
	if label == "" {
		label = c.User
	}
	if label == "" {
		label = c.Name
	}
	if r := []rune(label); len(r) > 100 {
		label = string(r[:100])
	}
	return Identity{c.Issuer, c.Subject, label}, nil
}

// signed accepts the two kinds providers use. The key decides which one is allowed, so a
// token can't talk its way into "none" or a shared secret.
func signed(alg string, key crypto.PublicKey, text string, sig []byte) bool {
	sum := sha256.Sum256([]byte(text))
	switch k := key.(type) {
	case *rsa.PublicKey:
		return alg == "RS256" && rsa.VerifyPKCS1v15(k, crypto.SHA256, sum[:], sig) == nil
	case *ecdsa.PublicKey:
		return alg == "ES256" && len(sig) == 64 && ecdsa.Verify(k, sum[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:]))
	}
	return false
}

// key returns the provider's signing key with this id, asking for the list again if it is new.
func (p *Provider) key(ctx context.Context, kid string) (crypto.PublicKey, error) {
	p.mu.Lock()
	k, ok := p.keys[kid]
	wait := p.now().Sub(p.fetched) < 10*time.Second
	p.mu.Unlock()
	if ok {
		return k, nil
	}
	if wait {
		return nil, errors.New("the ID token is signed with an unknown key")
	}
	m, err := p.discover(ctx)
	if err != nil {
		return nil, err
	}
	var set struct {
		Keys []struct{ Kty, Use, Kid, N, E, Crv, X, Y string } `json:"keys"`
	}
	if err := p.get(ctx, m.Keys, &set); err != nil {
		return nil, err
	}
	keys := map[string]crypto.PublicKey{}
	for _, j := range set.Keys {
		if j.Use != "" && j.Use != "sig" {
			continue
		}
		switch {
		case j.Kty == "RSA":
			n, e := new(big.Int).SetBytes(b64.Decode(j.N)), new(big.Int).SetBytes(b64.Decode(j.E))
			if n.BitLen() >= 2048 && n.BitLen() <= 8192 && e.IsInt64() && e.Int64() >= 3 && e.Int64() < 1<<31 {
				keys[j.Kid] = &rsa.PublicKey{N: n, E: int(e.Int64())}
			}
		case j.Kty == "EC" && j.Crv == "P-256":
			x, y := b64.Decode(j.X), b64.Decode(j.Y)
			if len(x) != 32 || len(y) != 32 {
				continue
			}
			// crypto/ecdh checks that the point is on the curve.
			if _, err := ecdh.P256().NewPublicKey(slices.Concat([]byte{4}, x, y)); err == nil {
				keys[j.Kid] = &ecdsa.PublicKey{Curve: elliptic.P256(), X: new(big.Int).SetBytes(x), Y: new(big.Int).SetBytes(y)}
			}
		}
	}
	p.mu.Lock()
	p.keys, p.fetched = keys, p.now()
	k, ok = keys[kid]
	p.mu.Unlock()
	if !ok {
		return nil, errors.New("the ID token is signed with an unknown key")
	}
	return k, nil
}
