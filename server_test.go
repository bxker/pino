package main

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type fixture struct {
	*testing.T
	dir      string
	accounts *accounts
	homes    *homes
	store    *store // the first household's
	push     *push
	srv      *server
	cookie   string // who do signs its requests as
	hid      string // the household api points at
}

func start(t *testing.T, dir string) *fixture {
	t.Helper()
	a, err := openAccounts(dir)
	if err != nil {
		t.Fatal(err)
	}
	hs, err := openHomes(dir, a)
	if err != nil {
		t.Fatal(err)
	}
	p, err := openPush(dir, "https://example.com", hs)
	if err != nil {
		t.Fatal(err)
	}
	return &fixture{T: t, dir: dir, accounts: a, homes: hs, store: hs.open[""].store, push: p, srv: newServer(os.DirFS("app"), hs, p, []string{"pino"})}
}

// setup is a server that ana has set up, with requests sent as her.
func setup(t *testing.T) *fixture {
	t.Helper()
	f := start(t, t.TempDir())
	f.signUp()
	return f
}

func (f *fixture) signUp() {
	f.Helper()
	w := f.do("POST", "/api/auth/setup", appJSON, `{"code":"`+f.accounts.setupCode+`",`+newAccount("ana@example.com")+`,"household":{"key":"`+sealed+`","label":"`+sealed+`"}}`)
	f.want(200, w)
	f.cookie = cookieOf(w)
	f.hid = f.accounts.all()[0].ID
}

// api is a route in the current household.
func (f *fixture) api(route string) string { return "/api/h/" + f.hid + "/" + route }

func cookieOf(w *httptest.ResponseRecorder) string {
	for _, c := range w.Result().Cookies() {
		return c.Name + "=" + c.Value
	}
	return ""
}

const appJSON = "application/json"

// do sends a request as the app would; with an empty contentType, without its header too.
func (f *fixture) do(method, url, contentType, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, url, strings.NewReader(body))
	r.Host = "pino"
	if f.cookie != "" {
		r.Header.Set("Cookie", f.cookie)
	}
	if contentType != "" {
		r.Header.Set("Content-Type", contentType)
		r.Header.Set("X-Eavesfold", "1")
	}
	w := httptest.NewRecorder()
	f.srv.ServeHTTP(w, r)
	return w
}

func (f *fixture) want(code int, w *httptest.ResponseRecorder) string {
	f.Helper()
	if w.Code != code {
		f.Errorf("status %d, want %d: %s", w.Code, code, w.Body)
	}
	return w.Body.String()
}

const docA = "doc?path=items/a"

func TestHosts(t *testing.T) {
	f := setup(t)
	for host, code := range map[string]int{
		"pino": 200, "PINO:80": 200, "pino.example.ts.net": 200, "localhost:8080": 200, "192.168.1.10": 200, "10.0.0.5:80": 200, "[::1]:8080": 200, "[::1]": 200,
		"evil.example": 421, "evil.example:8080": 421, "other.example.ts.net": 421, "pino.evil.example": 421, "pino.a.ts.net.evil.example": 421, "": 421,
	} {
		r := httptest.NewRequest("GET", "/api/auth/me", nil)
		r.Host = host
		w := httptest.NewRecorder()
		f.srv.ServeHTTP(w, r)
		if w.Code != code {
			t.Errorf("host %q: %d, want %d", host, w.Code, code)
		}
	}
	r := httptest.NewRequest("GET", "/healthz", nil)
	r.Host = "anything.example"
	w := httptest.NewRecorder()
	f.srv.ServeHTTP(w, r)
	f.want(200, w)
}

func TestWritesNeedTheAppHeaderAndJSON(t *testing.T) {
	f := setup(t)
	f.want(403, f.do("PUT", f.api(docA), "", `{"x":1}`))
	f.want(403, f.do("DELETE", f.api(docA), "", ""))
	f.want(403, f.do("POST", f.api("assets"), "", "png"))
	f.want(415, f.do("PUT", f.api(docA), "text/plain", `{"x":1}`))
	for _, bad := range []string{`[1]`, `null`, `"x"`, `{"x":`, ``, `{} {}`} {
		f.want(400, f.do("PUT", f.api(docA), appJSON, bad))
	}
	for _, path := range []string{"items", "items/a/b", "items/..", "items/a%20b", "", "/items/a"} {
		f.want(400, f.do("PUT", f.api("doc?path="+path), appJSON, `{}`))
	}
	f.want(400, f.do("PUT", f.api(docA), appJSON, `{"x":"`+strings.Repeat("a", maxDoc)+`"}`))
	f.want(413, f.do("PUT", f.api(docA), appJSON, `{"x":"`+strings.Repeat("a", maxDoc+2000)+`"}`))
	if w := f.do("OPTIONS", f.api(docA), "", ""); w.Code != 403 || w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Error("a CORS preflight must never be approved")
	}
	if n := f.store.count(); n != 0 {
		t.Errorf("%d documents written by refused requests", n)
	}
}

func TestDocumentsSurviveARestart(t *testing.T) {
	dir := t.TempDir()
	f := start(t, dir)
	f.signUp()
	body := `{"title":"<b>& \u2028 日本","n":1.50,"big":12345678901234567890,"z":null}`
	f.want(200, f.do("PUT", f.api(docA), appJSON+"; charset=utf-8", body))
	f.want(200, f.do("PUT", f.api("doc?path=items/b"), appJSON, `{"x":1}`))
	f.want(200, f.do("DELETE", f.api("doc?path=items/b"), appJSON, ""))
	if err := f.store.flush(); err != nil {
		t.Fatal(err)
	}
	again := start(t, dir)
	again.cookie, again.hid = f.cookie, f.hid // still signed in
	if got, want := again.want(200, again.do("GET", again.api("all"), "", "")), `{"docs":{"items/a":`+body+`}}`; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	if again.store.size != f.store.size {
		t.Errorf("size %d after a restart, %d before", again.store.size, f.store.size)
	}
}

// Installs from before accounts have a db.json, push.json and vapid.json. Their data becomes
// the first household; their devices keep their choices but must sign in to get anything.
func TestOpensFilesFromBeforeAccounts(t *testing.T) {
	dir := t.TempDir()
	write := func(name, s string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("db.json", `{"v":1,"savedAt":"2026-12-21T00:00:00.000Z","docs":{"items/a":{"data":{"x":1},"t":1797811200000}}}`)
	write("vapid.json", `{"jwk":{"key_ops":["sign"],"ext":true,"kty":"EC","x":"axfR8uEsQkf4vOblY6RA8ncDfYEt6zOg9KE5RdiYwpY","y":"T-NC4v4af5uO5-tKfA-eFivOM1drMV7Oy7ZAaDe_UfU","crv":"P-256","d":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAE"}}`)
	write("push.json", `{"subs":[{"endpoint":"https://web.push.apple.com/a","keys":{"p256dh":"x","auth":"y"},"person":null,"prefs":{"reminders":true,"changes":false},"created":1797811200000}],"sent":{"am:2026-12-21":1797861600000},"lastRun":1797861600123}`)
	f := start(t, dir)
	f.want(401, f.do("GET", "/api/db/all", "", "")) // nothing without an account
	f.signUp()
	if got := f.want(200, f.do("GET", f.api("all"), "", "")); got != `{"docs":{"items/a":{"x":1}}}` {
		t.Error(got)
	}
	if want := "BGsX0fLhLEJH-Lzm5WOkQPJ3A32BLeszoPShOUXYmMKWT-NC4v4af5uO5-tKfA-eFivOM1drMV7Oy7ZAaDe_UfU"; f.push.publicKey != want {
		t.Error("push key changed, which would cut off every device")
	}
	if got := f.want(200, f.do("POST", "/api/push/status", appJSON, `{"endpoint":"https://web.push.apple.com/a"}`)); got != `{"prefs":{"reminders":true,"changes":false},"subscribed":false}` {
		t.Error(got)
	}
	if f.push.st.LastRun != 1797861600123 || len(f.push.st.Sent) != 1 {
		t.Error("reminder state lost")
	}
}

func TestDamagedFilesAreNeverReplaced(t *testing.T) {
	for _, name := range []string{"db.json", "vapid.json", "push.json", "accounts.json"} {
		dir := t.TempDir()
		file := filepath.Join(dir, name)
		os.WriteFile(file, []byte(`{"docs":`), 0o644)
		a, err := openAccounts(dir)
		if err == nil {
			var hs *homes
			if hs, err = openHomes(dir, a); err == nil {
				_, err = openPush(dir, "", hs)
			}
		}
		if err == nil {
			t.Errorf("started with a damaged %s", name)
		}
		if b, _ := os.ReadFile(file); string(b) != `{"docs":` {
			t.Errorf("%s was overwritten", name)
		}
	}
}

func TestPhotos(t *testing.T) {
	f := setup(t)
	f.want(415, f.do("POST", f.api("assets"), "image/svg+xml", "<svg/>"))
	f.want(400, f.do("POST", f.api("assets"), "image/png", ""))
	var out struct{ URL string }
	json.Unmarshal([]byte(f.want(200, f.do("POST", f.api("assets"), "image/png", "png"))), &out)
	w := f.do("GET", out.URL, "", "")
	if f.want(200, w) != "png" || w.Header().Get("Content-Type") != "image/png" {
		t.Error("photo came back different")
	}
	f.want(404, f.do("GET", "/_blob/../db.json", "", ""))
	f.want(404, f.do("GET", "/_blob/"+strings.Repeat("0", 32), "", ""))
}

func TestStaticFiles(t *testing.T) {
	f := setup(t)
	page := f.want(200, f.do("GET", "/", "", ""))
	for _, s := range []string{`<link rel="manifest" href="manifest.webmanifest">`, `<link rel="apple-touch-icon" href="icon-180.png">`,
		"<script src=\"argon2.umd.min.js\"></script>\n<script src=\"keys.js\"></script>\n<script src=\"auth.js\"></script>\n</body>"} {
		if !strings.Contains(page, s) {
			t.Error("page lacks", s)
		}
	}
	if strings.Contains(page, `src="core.js"`) {
		t.Error("the app loads before anyone signs in")
	}
	if ct := f.do("GET", "/manifest.webmanifest", "", "").Header().Get("Content-Type"); ct != "application/manifest+json" {
		t.Error(ct)
	}
	f.want(200, f.do("GET", "/sw.js", "", ""))
	for _, p := range []string{"/nope", "/../go.mod", "/%2e%2e/go.mod", "/..%2fgo.mod", "//etc/passwd", "/app/"} {
		f.want(404, f.do("GET", p, "", ""))
	}
	if b, err := embedded.ReadFile("app/index.html"); err != nil || len(b) == 0 {
		t.Error("the app is not built into the binary")
	}
}

func TestLiveUpdates(t *testing.T) {
	f := setup(t)
	ts := httptest.NewServer(f.srv)
	defer ts.Close()
	req, _ := http.NewRequest("GET", ts.URL+f.api("events"), nil)
	req.Host = "pino"
	req.Header.Set("Cookie", f.cookie)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	lines := make(chan string, 20)
	go func() {
		for sc := bufio.NewScanner(res.Body); sc.Scan(); {
			if sc.Text() != "" {
				lines <- sc.Text()
			}
		}
		close(lines)
	}()
	next := func() string {
		select {
		case l := <-lines:
			return l
		case <-time.After(5 * time.Second):
			t.Fatal("no update within 5 seconds")
			return ""
		}
	}
	if l := next(); l != "retry: 3000" {
		t.Error(l)
	}
	f.do("PUT", f.api(docA), appJSON, `{"x":"<1>"}`)
	f.do("DELETE", f.api(docA), appJSON, "")
	if l := next(); !strings.HasPrefix(l, `data: {"path":"items/a","data":{"x":"<1>"},"t":`) {
		t.Error(l)
	}
	if l := next(); !strings.HasPrefix(l, `data: {"path":"items/a","data":null,"t":`) {
		t.Error(l)
	}
	// Signed out: the stream ends instead of carrying the next change.
	f.want(200, f.do("POST", "/api/auth/logout", appJSON, "{}"))
	if _, _, err := f.store.put("items/a", json.RawMessage(`{"secret":1}`)); err != nil {
		t.Fatal(err)
	}
	select {
	case l, open := <-lines:
		if open {
			t.Error("still sent after signing out:", l)
		}
	case <-time.After(5 * time.Second):
		t.Error("stream still open after signing out")
	}
}

// A phone that stops reading must not slow everyone else down.
func TestSlowClientsAreDropped(t *testing.T) {
	f := setup(t)
	updates, stop := f.store.subscribe()
	defer stop()
	for range cap(updates) + 1 {
		if _, _, err := f.store.put("items/a", json.RawMessage(`{}`)); err != nil {
			t.Fatal(err)
		}
	}
	for range updates { // ends only when the store closed it
	}
	if len(f.store.clients) != 0 {
		t.Error("still subscribed")
	}
}

func TestFullStoreRefusesMore(t *testing.T) {
	f := setup(t)
	f.store.size = maxStore
	f.want(507, f.do("PUT", f.api(docA), appJSON, `{"x":1}`))
}

func TestPushRoutes(t *testing.T) {
	f := setup(t)
	ph := newPhone(t)
	sub := func(endpoint string) string {
		return `{"subscription":{"endpoint":"` + endpoint + `","expirationTime":null,"keys":{"p256dh":"` + ph.p256dh() + `","auth":"` + b64(ph.auth) + `"}}}`
	}
	const url = "https://web.push.apple.com/abc"
	f.want(403, f.do("POST", "/api/push/subscribe", "", sub(url)))
	f.want(400, f.do("POST", "/api/push/subscribe", appJSON, sub("https://evil.example/abc")))
	f.want(400, f.do("POST", "/api/push/subscribe", appJSON, `{"subscription":{"endpoint":"`+url+`","keys":{"p256dh":"AAAA","auth":"AAAA"}}}`))
	f.want(200, f.do("POST", "/api/push/subscribe", appJSON, sub(url)))
	status := func() string {
		return f.want(200, f.do("POST", "/api/push/status", appJSON, `{"endpoint":"`+url+`"}`))
	}
	if s := status(); s != `{"prefs":{"reminders":true,"changes":true},"subscribed":true}` {
		t.Error(s)
	}
	f.want(200, f.do("POST", "/api/push/unsubscribe", appJSON, `{"endpoint":"`+url+`"}`))
	if s := status(); s != `{"subscribed":false}` {
		t.Error(s)
	}
	f.want(404, f.do("POST", "/api/push/test", appJSON, `{"endpoint":"`+url+`"}`))
	f.want(404, f.do("POST", "/api/push/nope", appJSON, `{}`))
}
