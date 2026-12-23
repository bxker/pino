package server

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/bxker/vesta/internal/account"
	"github.com/bxker/vesta/internal/b64"
	"github.com/bxker/vesta/internal/oidc"
)

// Signing in through a provider: begin sends the browser there, and callback is where the
// provider sends it back.

const (
	callbackPath = "/api/auth/provider/callback"
	flowLife     = 10 * time.Minute
)

// flow is kept by the browser between the two, sealed, so unfinished tries cost no memory.
type flow struct {
	oidc.Flow
	Link    *account.Session `json:"link,omitempty"` // link to this account, rather than sign in
	Expires int64            `json:"expires"`
}

// A key for this run of the server: a restart only means starting that sign-in again.
func newFlowKey() cipher.AEAD {
	key := make([]byte, 32)
	rand.Read(key)
	block, err := aes.NewCipher(key)
	if err != nil {
		panic(err) // only for a wrong key length
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		panic(err)
	}
	return aead
}

func (s *Server) providerName() string {
	if s.Provider == nil {
		return ""
	}
	return s.Provider.Name
}

// The provider sends the browser back from another site, which holds back SameSite=Strict
// cookies. So this one is Lax, unlike the session's, and good for a few minutes only.
func flowCookie(r *http.Request, value string) *http.Cookie {
	c := cookieFor(r)
	c.Name += "-provider"
	c.SameSite, c.Value, c.MaxAge = http.SameSiteLaxMode, value, int(flowLife.Seconds())
	if value == "" {
		c.MaxAge = -1
	}
	return &c
}

func (s *Server) beginProvider(w http.ResponseWriter, r *http.Request, link *account.Session) {
	if s.Provider == nil {
		refuse(w, 404, "not_found", "Signing in this way is off.")
		return
	}
	scheme := "https://"
	if !cookieFor(r).Secure {
		scheme = "http://"
	}
	f, addr, err := s.Provider.Begin(r.Context(), scheme+r.Host+callbackPath)
	if err != nil {
		log.Println("sign-in provider:", err)
		refuse(w, 502, "provider", "Can't reach "+s.Provider.Name+" right now. Use your password instead.")
		return
	}
	raw, err := json.Marshal(flow{f, link, time.Now().Add(flowLife).UnixMilli()})
	if err != nil {
		fail(w, err)
		return
	}
	http.SetCookie(w, flowCookie(r, b64.Encode(s.flowKey.Seal(nil, nil, raw, nil))))
	sendJSON(w, 200, map[string]string{"url": addr})
}

func (s *Server) openFlow(r *http.Request) (f flow, ok bool) {
	c, err := r.Cookie(flowCookie(r, "").Name)
	if err != nil {
		return f, false
	}
	raw, err := s.flowKey.Open(nil, nil, b64.Decode(c.Value), nil)
	if err != nil || json.Unmarshal(raw, &f) != nil || time.Now().UnixMilli() > f.Expires {
		return f, false
	}
	state := r.URL.Query().Get("state")
	return f, state != "" && subtle.ConstantTimeCompare([]byte(state), []byte(f.State)) == 1
}

// callback always ends at the app, which says what happened from the part after #.
func (s *Server) callback(w http.ResponseWriter, r *http.Request) {
	end := func(result string) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("Referrer-Policy", "no-referrer")
		http.Redirect(w, r, "/#provider="+result, http.StatusSeeOther)
	}
	if s.Provider == nil {
		end("failed")
		return
	}
	f, ok := s.openFlow(r)
	http.SetCookie(w, flowCookie(r, ""))
	if !ok {
		end("expired")
		return
	}
	q := r.URL.Query()
	if e := q.Get("error"); e != "" || q.Get("code") == "" {
		log.Printf("sign-in provider said %.60q", e)
		if e == "access_denied" {
			end("cancelled")
		} else {
			end("failed")
		}
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	who, err := s.Provider.Finish(ctx, f.Flow, q.Get("code"))
	if err != nil {
		log.Println("sign-in provider:", err)
		end("failed")
		return
	}
	result := "signed-in"
	if f.Link != nil {
		result, err = "linked", s.accounts.Link(*f.Link, who)
	} else {
		var token string
		if token, err = s.accounts.LoginWith(who, deviceName(r.UserAgent())); err == nil {
			setCookie(w, r, token)
		}
	}
	var p *account.Problem
	switch {
	case err == nil:
		end(result)
	case errors.As(err, &p):
		end(p.Code)
	default:
		log.Println("error:", err)
		end("failed")
	}
}
