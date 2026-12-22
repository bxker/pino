package main

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// Web push: VAPID keys, subscriptions, message encryption (RFC 8291, aes128gcm) and
// sending. What gets sent, in the server's time zone (TZ):
//   - events with a start time: at the event's reminder (default 10 minutes before)
//   - tasks with a due time: at that time
//   - a morning summary at 8:00: all-day events, tasks, bills and house jobs due today
//   - "changes by others": what another person added or finished, gathered for a minute
//
// Items with people assigned go only to those people's devices; unassigned items go to
// everyone. A device belongs to whoever is signed in on it, and gets notifications from each
// of their households. A device that was signed out, or whose owner left, gets nothing.

type prefs struct {
	Reminders bool `json:"reminders"`
	Changes   bool `json:"changes"`
}

type subscription struct {
	Endpoint string `json:"endpoint"`
	Keys     struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
}

// device is a subscription as kept in push.json.
type device struct {
	subscription
	Account string `json:"account"` // empty on devices from before accounts, which get nothing
	Session string `json:"session"`
	Prefs   prefs  `json:"prefs"`
	Created int64  `json:"created"`
}

// target is a device, seen from one household.
type target struct {
	device
	contact
}

func (t target) isFor(who []string) bool {
	return len(who) == 0 || t.person == "" || slices.Contains(who, t.person)
}

type message struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	Tag   string `json:"tag,omitempty"`
	URL   string `json:"url"`
}

type result struct {
	Status int    `json:"status"`
	Error  string `json:"error,omitempty"`
}

type push struct {
	publicKey string
	key       *ecdsa.PrivateKey
	subject   string
	homes     *homes
	client    *http.Client
	file      *stateFile
	gather    time.Duration // how long changes by others are collected

	mu      sync.Mutex
	st      pushState
	tokens  map[string]token
	pending map[author][]logEntry
}

type pushState struct {
	Subs    []device         `json:"subs"`
	Sent    map[string]int64 `json:"sent"` // notice key -> when (ms)
	LastRun int64            `json:"lastRun"`
}

type token struct {
	value string
	exp   time.Time
}

func openPush(dir, subject string, hs *homes) (*push, error) {
	p := &push{subject: subject, homes: hs, gather: time.Minute, tokens: map[string]token{}, pending: map[author][]logEntry{},
		client: &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	p.file = newStateFile(filepath.Join(dir, "push.json"), 0o600, func() ([]byte, error) {
		p.mu.Lock()
		defer p.mu.Unlock()
		return marshal(p.st)
	})
	raw, err := os.ReadFile(p.file.path)
	if err == nil {
		err = json.Unmarshal(raw, &p.st)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("push.json unreadable: %w", err)
	}
	if p.st.Subs == nil {
		p.st.Subs = []device{}
	}
	if p.st.Sent == nil {
		p.st.Sent = map[string]int64{}
	}
	if p.key, err = vapidKey(filepath.Join(dir, "vapid.json")); err != nil {
		return nil, fmt.Errorf("vapid.json: %w", err)
	}
	pub, err := p.key.PublicKey.ECDH()
	if err != nil {
		return nil, err
	}
	p.publicKey = b64(pub.Bytes())
	return p, nil
}

func (p *push) flush() error { return p.file.flush() }

/* ---------- keys and tokens ---------- */

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func unb64(s string) []byte {
	s = strings.TrimRight(strings.NewReplacer("+", "-", "/", "_").Replace(s), "=")
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil
	}
	return b
}

// vapidKey loads the key pair that identifies this server to push services, or makes it on
// first start. A new pair would silently cut off every subscribed device, so an
// unreadable file is an error, never replaced.
func vapidKey(path string) (*ecdsa.PrivateKey, error) {
	type jwk struct {
		Kty string `json:"kty"`
		Crv string `json:"crv"`
		X   string `json:"x"`
		Y   string `json:"y"`
		D   string `json:"d"`
	}
	var f struct {
		JWK jwk `json:"jwk"`
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return nil, err
		}
		f.JWK = jwk{"EC", "P-256", b64(k.X.FillBytes(make([]byte, 32))), b64(k.Y.FillBytes(make([]byte, 32))), b64(k.D.FillBytes(make([]byte, 32)))}
		b, err := marshal(f)
		if err != nil {
			return nil, err
		}
		return k, writeAtomic(path, b, 0o600)
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, err
	}
	d, x, y := unb64(f.JWK.D), unb64(f.JWK.X), unb64(f.JWK.Y)
	priv, err := ecdh.P256().NewPrivateKey(d)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(priv.PublicKey().Bytes(), slices.Concat([]byte{4}, x, y)) {
		return nil, errors.New("public and private key don't match")
	}
	return &ecdsa.PrivateKey{D: new(big.Int).SetBytes(d), PublicKey: ecdsa.PublicKey{Curve: elliptic.P256(), X: new(big.Int).SetBytes(x), Y: new(big.Int).SetBytes(y)}}, nil
}

// token is the signed JWT (ES256) a push service checks, reused until near its end.
func (p *push) token(aud string) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if t := p.tokens[aud]; time.Until(t.exp) > time.Hour {
		return t.value, nil
	}
	exp := time.Now().Add(12 * time.Hour)
	claims, err := marshal(map[string]any{"aud": aud, "exp": exp.Unix(), "sub": p.subject})
	if err != nil {
		return "", err
	}
	unsigned := b64([]byte(`{"typ":"JWT","alg":"ES256"}`)) + "." + b64(claims)
	sum := sha256.Sum256([]byte(unsigned))
	r, s, err := ecdsa.Sign(rand.Reader, p.key, sum[:])
	if err != nil {
		return "", err
	}
	v := unsigned + "." + b64(append(r.FillBytes(make([]byte, 32)), s.FillBytes(make([]byte, 32))...))
	p.tokens[aud] = token{v, exp}
	return v, nil
}

/* ---------- encryption (RFC 8291) ---------- */

func mac(key []byte, parts ...[]byte) []byte {
	h := hmac.New(sha256.New, key)
	for _, b := range parts {
		h.Write(b)
	}
	return h.Sum(nil)
}

func encrypt(payload []byte, p256dh, auth string) ([]byte, error) {
	secret := unb64(auth)
	theirs, err := ecdh.P256().NewPublicKey(unb64(p256dh))
	if err != nil || len(secret) != 16 {
		return nil, errors.New("bad subscription keys")
	}
	ours, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	shared, err := ours.ECDH(theirs)
	if err != nil {
		return nil, err
	}
	salt := make([]byte, 16)
	rand.Read(salt)
	pub := ours.PublicKey().Bytes()
	ikm := mac(mac(secret, shared), []byte("WebPush: info\x00"), theirs.Bytes(), pub, []byte{1})
	prk := mac(salt, ikm)
	cek := mac(prk, []byte("Content-Encoding: aes128gcm\x00\x01"))[:16]
	nonce := mac(prk, []byte("Content-Encoding: nonce\x00\x01"))[:12]
	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	out := binary.BigEndian.AppendUint32(salt, 4096)
	out = append(append(out, byte(len(pub))), pub...)
	return gcm.Seal(out, nonce, append(slices.Clone(payload), 2), nil), nil
}

/* ---------- sending ---------- */

// Only real push services: the endpoint comes from a browser, and must not turn this
// server into a way to send requests anywhere else.
var pushHosts = regexp.MustCompile(`(^|\.)push\.apple\.com$|^fcm\.googleapis\.com$|(^|\.)push\.services\.mozilla\.com$|(^|\.)notify\.windows\.com$`)

func okEndpoint(s string) bool {
	u, err := url.Parse(s)
	return err == nil && u.Scheme == "https" && u.User == nil && (u.Port() == "" || u.Port() == "443") && pushHosts.MatchString(strings.ToLower(u.Hostname()))
}

var notTopic = regexp.MustCompile(`[^A-Za-z0-9_-]`)

func (p *push) send(ctx context.Context, d device, m message, urgency string) result {
	fail := func(err error) result {
		log.Println("push: send error", err)
		return result{Error: err.Error()}
	}
	payload, err := marshal(m)
	if err != nil {
		return fail(err)
	}
	sealed, err := encrypt(payload, d.Keys.P256dh, d.Keys.Auth)
	if err != nil {
		return fail(err)
	}
	u, err := url.Parse(d.Endpoint)
	if err != nil {
		return fail(errors.New("bad endpoint"))
	}
	jwt, err := p.token(u.Scheme + "://" + u.Host)
	if err != nil {
		return fail(err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.Endpoint, bytes.NewReader(sealed))
	if err != nil {
		return fail(errors.New("bad endpoint"))
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("TTL", "86400")
	req.Header.Set("Urgency", urgency)
	req.Header.Set("Authorization", "vapid t="+jwt+", k="+p.publicKey)
	if topic := notTopic.ReplaceAllString(m.Tag, ""); topic != "" {
		if len(topic) > 32 {
			topic = hash(topic)[:32]
		}
		req.Header.Set("Topic", topic)
	}
	res, err := p.client.Do(req)
	if err != nil {
		var ue *url.Error // its text holds the endpoint, which is a secret
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return fail(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 200))
	switch {
	case res.StatusCode == 404 || res.StatusCode == 410:
		p.unsubscribe(d.Endpoint)
		log.Println("push: subscription gone, removed")
	case res.StatusCode >= 300:
		log.Printf("push: send failed %d %q", res.StatusCode, b)
	default:
		b = nil
	}
	return result{res.StatusCode, strings.ToValidUTF8(string(b), "")}
}

/* ---------- subscriptions ---------- */

func (p *push) find(endpoint string) (device, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, d := range p.st.Subs {
		if d.Endpoint == endpoint {
			return d, true
		}
	}
	return device{}, false
}

// targets lists the devices a household's notifications may go to.
func (p *push) targets(hid string, wanted func(prefs) bool) []target {
	reach := p.homes.accounts.reach(hid)
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []target
	for _, d := range p.st.Subs {
		if c, ok := reach[d.Session]; ok && c.account == d.Account && wanted(d.Prefs) {
			out = append(out, target{d, c})
		}
	}
	return out
}

func (p *push) subscribe(s subscription, by session, pr prefs) bool {
	if !okEndpoint(s.Endpoint) {
		return false
	}
	if _, err := encrypt([]byte("x"), s.Keys.P256dh, s.Keys.Auth); err != nil {
		return false
	}
	d := device{subscription: s, Account: by.Account, Session: by.ID, Prefs: pr, Created: time.Now().UnixMilli()}
	p.mu.Lock()
	defer p.mu.Unlock()
	kept := []device{}
	for _, old := range p.st.Subs {
		if old.Endpoint == s.Endpoint {
			d.Created = old.Created
		} else {
			kept = append(kept, old)
		}
	}
	kept = append(kept, d)
	p.st.Subs = kept[max(0, len(kept)-200):]
	p.file.changed()
	return true
}

func (p *push) unsubscribe(endpoint string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.st.Subs = slices.DeleteFunc(slices.Clone(p.st.Subs), func(d device) bool { return d.Endpoint == endpoint })
	p.file.changed()
}

func (p *push) test(ctx context.Context, d device) result {
	return p.send(ctx, d, message{"Pino", "Notifications are on for this device.", "test", "/"}, "high")
}

/* ---------- reminders ---------- */

func (p *push) run(ctx context.Context) {
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			p.tick(ctx, time.Now())
		}
	}
}

// tick sends what became due since the last run, at most 15 minutes back after a restart.
func (p *push) tick(ctx context.Context, now time.Time) {
	p.mu.Lock()
	from := time.UnixMilli(max(p.st.LastRun, now.Add(-15*time.Minute).UnixMilli()))
	p.st.LastRun = now.UnixMilli()
	for k, t := range p.st.Sent {
		if t < now.AddDate(0, 0, -3).UnixMilli() {
			delete(p.st.Sent, k)
		}
	}
	p.mu.Unlock()
	p.file.changed()
	for _, h := range p.homes.accounts.all() {
		if targets := p.targets(h.ID, func(pr prefs) bool { return pr.Reminders }); len(targets) > 0 {
			p.remind(ctx, h, targets, from, now)
		}
	}
	p.file.changed()
}

func (p *push) remind(ctx context.Context, h household, targets []target, from, now time.Time) {
	hm, err := p.homes.get(h)
	if err != nil {
		log.Println("reminders:", err)
		return
	}
	for _, n := range due(hm.items(), from, now) {
		key := scoped(h, n.key)
		p.mu.Lock()
		_, sent := p.st.Sent[key]
		p.st.Sent[key] = now.UnixMilli()
		p.mu.Unlock()
		if sent {
			continue
		}
		for _, d := range targets {
			if n.lines == nil {
				if d.isFor(n.who) {
					p.notify(ctx, h, d, message{n.title, n.body, n.tag, n.url}, "high")
				}
				continue
			}
			var mine []string
			for _, l := range n.lines {
				if d.isFor(l.who) {
					mine = append(mine, l.text)
				}
			}
			if len(mine) == 0 {
				continue
			}
			title := "Today"
			if len(mine) > 1 {
				title = fmt.Sprintf("Today: %d things", len(mine))
			}
			p.notify(ctx, h, d, message{title, listed(mine, 6), n.tag, n.url}, "normal")
		}
	}
}

// scoped keeps two households' notices apart. The first one's keys stay as they were
// before there were several, so an update never repeats a reminder.
func scoped(h household, key string) string {
	if h.Dir == "" {
		return key
	}
	return h.ID + ":" + key
}

// notify sends a household's message, opening that household when the person has several.
func (p *push) notify(ctx context.Context, h household, t target, m message, urgency string) {
	m.Tag = scoped(h, m.Tag)
	if t.several {
		m.URL = "/?h=" + h.ID + strings.TrimPrefix(m.URL, "/")
	}
	p.send(ctx, t.device, m, urgency)
}

func listed(lines []string, most int) string {
	if len(lines) <= most {
		return strings.Join(lines, "\n")
	}
	return strings.Join(lines[:most], "\n") + fmt.Sprintf("\n+%d more", len(lines)-most)
}

/* ---------- changes by others ---------- */

// logDoc is a log/<day>_<person> document: what one person did that day.
type logDoc struct {
	Who     string     `json:"who"`
	Entries []logEntry `json:"entries"`
}

type logEntry struct {
	T      float64 `json:"t"`
	Action string  `json:"a"`
	Kind   string  `json:"k"`
	ID     string  `json:"id"`
	Title  string  `json:"title"`
	Detail string  `json:"d"`
}

func (e logEntry) key() string { return fmt.Sprint(e.T, "|", e.ID, "|", e.Action) }

var (
	quiet = map[string]bool{"edited": true, "viewed": true, "claimed": true, "moved": true, "snoozed": true, "restored": true}
	verbs = map[string]string{"completed": "Finished", "done": "Finished", "deleted": "Removed"}
)

// author is who made changes: the account that sent them, and the name they go by.
type author struct {
	household, account, person string
}

func (p *push) onLog(h household, account string, data, before json.RawMessage) {
	var now, old logDoc
	if json.Unmarshal(data, &now) != nil || now.Who == "" {
		return
	}
	if before != nil {
		json.Unmarshal(before, &old)
	}
	seen := map[string]bool{}
	for _, e := range old.Entries {
		seen[e.key()] = true
	}
	var fresh []logEntry
	for _, e := range now.Entries {
		if !seen[e.key()] && !quiet[e.Action] && e.Action != "" && e.Title != "" && e.Kind != "home" {
			fresh = append(fresh, e)
		}
	}
	if len(fresh) == 0 {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	by := author{h.ID, account, now.Who}
	if _, waiting := p.pending[by]; !waiting {
		time.AfterFunc(p.gather, func() { p.sendChanges(h, by) })
	}
	p.pending[by] = append(p.pending[by], fresh...)
}

func (p *push) sendChanges(h household, by author) {
	p.mu.Lock()
	entries := p.pending[by]
	delete(p.pending, by)
	p.mu.Unlock()
	hm, err := p.homes.get(h)
	if err != nil {
		log.Println("changes:", err)
		return
	}
	var home struct {
		People []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"people"`
	}
	if raw := hm.get("home/settings"); raw != nil {
		json.Unmarshal(raw, &home)
	}
	name := "Someone"
	for _, x := range home.People {
		if x.ID == by.person && x.Name != "" {
			name = x.Name
		}
	}
	var lines []string
	for _, e := range entries {
		verb := verbs[e.Action]
		if verb == "" {
			r := []rune(e.Action)
			verb = strings.ToUpper(string(r[:1])) + string(r[1:])
		}
		l := verb + " " + e.Title
		if e.Action == "paid" && e.Detail != "" {
			l += " · " + e.Detail
		}
		lines = append(lines, l)
	}
	m := message{name, listed(lines, 5), "chg-" + by.person, "/#activity"}
	for _, d := range p.targets(h.ID, func(pr prefs) bool { return pr.Changes }) {
		if d.account != by.account {
			p.notify(context.Background(), h, d, m, "normal")
		}
	}
}
