package main

import (
	"encoding/json"
	"errors"
	"log"
	"net"
	"net/http"
	"strings"
)

// Routes for signing in, and for who is in a household. The rules are in accounts.go.

// fail answers with an error a person can act on, or logs it and says to try again.
func fail(w http.ResponseWriter, err error) {
	var p *problem
	if errors.As(err, &p) {
		refuse(w, p.status, p.code, p.message)
		return
	}
	log.Println("error:", err)
	refuse(w, 500, "unavailable", "Something went wrong on the server. Try again.")
}

// done answers with v, or with the error if there is one.
func done(w http.ResponseWriter, v any, err error) {
	if err != nil {
		fail(w, err)
		return
	}
	if v == nil {
		v = map[string]bool{"ok": true}
	}
	sendJSON(w, 200, v)
}

// read decodes a JSON body; on failure it has already answered.
func read(w http.ResponseWriter, r *http.Request, into any) bool {
	if r.Method != http.MethodPost {
		refuse(w, 405, "invalid_argument", "method")
		return false
	}
	raw, ok := jsonBody(w, r, 16<<10)
	if !ok {
		return false
	}
	if json.Unmarshal(raw, into) != nil {
		fail(w, errBad)
		return false
	}
	return true
}

/* ---------- the session cookie ---------- */

// The __Host- name makes browsers insist on https, this exact host and path /. On
// http://localhost, for working on Pino, a plain name is used instead.
func cookieFor(r *http.Request) http.Cookie {
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	c := http.Cookie{Name: "__Host-pino", Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode}
	if host == "localhost" || host == "127.0.0.1" {
		c.Name, c.Secure = "pino", false
	}
	return c
}

func setCookie(w http.ResponseWriter, r *http.Request, token string) {
	c := cookieFor(r)
	c.Value, c.MaxAge = token, 400*24*3600 // the longest browsers keep; the server ends unused sessions sooner
	if token == "" {
		c.MaxAge = -1
	}
	http.SetCookie(w, &c)
}

func (s *server) session(r *http.Request) (session, string, bool) {
	c, err := r.Cookie(cookieFor(r).Name)
	if err != nil {
		return session{}, "", false
	}
	me, ok := s.accounts.who(c.Value)
	return me, c.Value, ok
}

func (s *server) signedIn(w http.ResponseWriter, r *http.Request) (session, bool) {
	me, _, ok := s.session(r)
	if !ok {
		fail(w, errSignIn)
	}
	return me, ok
}

// deviceName turns a User-Agent into something to recognize in the list of devices.
func deviceName(ua string) string {
	first := func(pairs ...string) string {
		for i := 0; i < len(pairs); i += 2 {
			if strings.Contains(ua, pairs[i]) {
				return pairs[i+1]
			}
		}
		return ""
	}
	on := first("iPhone", "iPhone", "iPad", "iPad", "Android", "Android", "Windows", "Windows PC", "Macintosh", "Mac", "CrOS", "Chromebook", "Linux", "Linux")
	in := first("Edg", "Edge", "OPR/", "Opera", "Firefox/", "Firefox", "FxiOS", "Firefox", "CriOS", "Chrome", "Chrome/", "Chrome", "Safari/", "Safari")
	switch {
	case on == "":
		return "Unknown device"
	case in == "": // an iPhone's Home Screen app doesn't say Safari
		return on + " app"
	}
	return on + ", " + in
}

/* ---------- /api/auth/ ---------- */

func (s *server) auth(w http.ResponseWriter, r *http.Request, route string) {
	device := deviceName(r.UserAgent())
	entered := func(token string, err error) {
		if err == nil && token != "" {
			setCookie(w, r, token)
		}
		done(w, nil, err)
	}
	switch route { // without signing in
	case "me":
		me, token, ok := s.session(r)
		if !ok {
			out := map[string]bool{"signedIn": false, "setup": s.accounts.needsSetup()}
			if out["setup"] { // is there anything from before accounts to take over?
				hm, err := s.homes.get(household{})
				out["data"] = err == nil && hm.count() > 0
			}
			sendJSON(w, 200, out)
			return
		}
		setCookie(w, r, token)
		sendJSON(w, 200, s.accounts.me(me))
		return
	case "params":
		var in struct{ Email string }
		if read(w, r, &in) {
			sendJSON(w, 200, s.accounts.params(in.Email))
		}
		return
	case "setup":
		var in struct {
			Code string `json:"code"`
			signup
			Household newHousehold `json:"household"`
		}
		if read(w, r, &in) {
			entered(s.accounts.setup(in.Code, in.signup, in.Household, device))
		}
		return
	case "login":
		var in struct{ Email, Auth string }
		if read(w, r, &in) {
			entered(s.accounts.login(in.Email, in.Auth, device))
		}
		return
	case "recover":
		var in struct{ Email, Auth string }
		if read(w, r, &in) {
			key, err := s.accounts.recoverKey(in.Email, in.Auth)
			done(w, map[string]string{"key": key}, err)
		}
		return
	case "reset":
		var in struct {
			Email, Auth string
			Password    credentials
		}
		if read(w, r, &in) {
			entered(s.accounts.reset(in.Email, in.Auth, in.Password, device))
		}
		return
	case "invite":
		var in struct{ ID, Auth string }
		if read(w, r, &in) {
			out, err := s.accounts.openInvite(s.maybe(r), in.ID, in.Auth)
			done(w, out, err)
		}
		return
	case "join":
		var in struct {
			ID, Auth, Key string
			Account       *signup
		}
		if read(w, r, &in) {
			hid, token, err := s.accounts.join(s.maybe(r), in.ID, in.Auth, in.Key, in.Account, device)
			if err == nil && token != "" {
				setCookie(w, r, token)
			}
			done(w, map[string]string{"household": hid}, err)
		}
		return
	}

	me, ok := s.signedIn(w, r)
	if !ok {
		return
	}
	switch route {
	case "devices":
		sendJSON(w, 200, map[string]any{"devices": s.accounts.devices(me)})
	case "logout":
		var in struct{}
		if read(w, r, &in) {
			err := s.accounts.signOut(me, me.ID)
			setCookie(w, r, "")
			done(w, nil, err)
		}
	case "remove-device":
		var in struct{ ID string }
		if read(w, r, &in) {
			done(w, nil, s.accounts.signOut(me, in.ID))
		}
	case "password":
		var in struct {
			Auth     string
			Password credentials
		}
		if read(w, r, &in) {
			done(w, nil, s.accounts.changePassword(me, in.Auth, in.Password))
		}
	case "recovery":
		var in struct {
			Auth     string
			Recovery recovery
		}
		if read(w, r, &in) {
			done(w, nil, s.accounts.changeRecovery(me, in.Auth, in.Recovery))
		}
	case "household":
		var in newHousehold
		if read(w, r, &in) {
			h, err := s.accounts.addHousehold(me, in)
			done(w, map[string]string{"household": h.ID}, err)
		}
	default:
		refuse(w, 404, "not_found", "no such route")
	}
}

func (s *server) maybe(r *http.Request) *session {
	if me, _, ok := s.session(r); ok {
		return &me
	}
	return nil
}

/* ---------- /api/h/<household>/ ---------- */

func (s *server) membership(w http.ResponseWriter, r *http.Request, me session, hid, route string) {
	if route == "members" && r.Method == http.MethodGet {
		members, invites, err := s.accounts.roster(me, hid)
		done(w, map[string]any{"members": members, "invites": invites}, err)
		return
	}
	var in struct {
		newInvite
		ID, Account, Label string
		Owner              bool
	}
	if !read(w, r, &in) {
		return
	}
	switch route {
	case "label":
		done(w, nil, s.accounts.relabel(me, hid, in.Label))
	case "claim":
		done(w, nil, s.accounts.claim(me, hid, in.Person))
	case "invite":
		out, err := s.accounts.addInvite(me, hid, in.newInvite)
		done(w, out, err)
	case "cancel-invite":
		done(w, nil, s.accounts.cancelInvite(me, hid, in.ID))
	case "remove-member":
		done(w, nil, s.accounts.removeMember(me, hid, in.Account))
	case "owner":
		done(w, nil, s.accounts.setOwner(me, hid, in.Account, in.Owner))
	default:
		refuse(w, 404, "not_found", "no such route")
	}
}
