package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const maxAsset = 15 << 20

var (
	imageExt   = map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp", "image/gif": ".gif"}
	staticType = map[string]string{".html": "text/html; charset=utf-8", ".js": "text/javascript; charset=utf-8", ".css": "text/css; charset=utf-8", ".json": "application/json", ".svg": "image/svg+xml", ".png": "image/png", ".ico": "image/x-icon", ".webmanifest": "application/manifest+json"}
	blobID     = regexp.MustCompile(`^[a-f0-9]{32}$`)
	tailnet    = regexp.MustCompile(`^([a-z0-9-]+)\.[a-z0-9-]+\.ts\.net$`)
)

const csp = "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; font-src https://fonts.gstatic.com; img-src 'self' data: blob:; connect-src 'self'; frame-ancestors 'none'"

type server struct {
	app     fs.FS
	assets  string
	store   *store
	push    *push
	hosts   map[string]bool
	imports bool
}

func newServer(app fs.FS, dataDir string, st *store, p *push, hosts []string, imports bool) *server {
	s := &server{app: app, assets: filepath.Join(dataDir, "assets"), store: st, push: p, hosts: map[string]bool{"localhost": true}, imports: imports}
	for _, h := range hosts {
		if h = strings.ToLower(strings.TrimSpace(h)); h != "" {
			s.hosts[h] = true
		}
	}
	return s
}

// hostOK: names the app is served under, <name>.<tailnet>.ts.net, and IP literals.
// A rebinding attack always arrives with its own name.
func (s *server) hostOK(host string) bool {
	host = strings.ToLower(host)
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	if s.hosts[host] {
		return true
	}
	if _, err := netip.ParseAddr(host); err == nil {
		return true
	}
	m := tailnet.FindStringSubmatch(host)
	return m != nil && s.hosts[m[1]]
}

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func reply(w http.ResponseWriter, code int, contentType string, body []byte) {
	h := w.Header()
	h.Set("Content-Type", contentType)
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(code)
	w.Write(body)
}

func text(w http.ResponseWriter, code int, body string) { reply(w, code, "text/plain", []byte(body)) }

func sendJSON(w http.ResponseWriter, code int, v any) {
	b, err := marshal(v)
	if err != nil {
		code, b = 500, []byte(`{"code":"unavailable","message":"could not encode the answer"}`)
	}
	reply(w, code, "application/json", b)
}

func refuse(w http.ResponseWriter, code int, kind, message string) {
	sendJSON(w, code, apiError{kind, message})
}

func contentType(r *http.Request) string {
	t, _, _ := strings.Cut(r.Header.Get("Content-Type"), ";")
	return strings.ToLower(strings.TrimSpace(t))
}

// body reads up to limit bytes; on failure it has already answered.
func body(w http.ResponseWriter, r *http.Request, limit int64) ([]byte, bool) {
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if err == nil {
		return b, true
	}
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		refuse(w, 413, "invalid_argument", "too large")
	} else {
		refuse(w, 400, "unavailable", "could not read the request")
	}
	return nil, false
}

func jsonBody(w http.ResponseWriter, r *http.Request, limit int64) ([]byte, bool) {
	if contentType(r) != "application/json" {
		refuse(w, 415, "invalid_argument", "body must be application/json")
		return nil, false
	}
	return body(w, r, limit)
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path
	if p == "/healthz" {
		text(w, 200, "ok")
		return
	}
	// Every request but probes, with its source address (shows which path traffic arrives by).
	addr, _, _ := net.SplitHostPort(r.RemoteAddr)
	log.Printf("%s %s %s %q %q", time.Now().UTC().Format("2006-01-02T15:04:05.000Z"), addr, r.Method, r.Host, r.RequestURI)
	if !s.hostOK(r.Host) {
		log.Printf("refused Host %q", r.Host)
		text(w, 421, "Unknown host")
		return
	}
	reading := r.Method == http.MethodGet || r.Method == http.MethodHead
	if !reading && r.Header.Get("X-Eavesfold") != "1" {
		refuse(w, 403, "permission_denied", "missing X-Eavesfold header")
		return
	}
	switch {
	case p == "/api/db/all" && r.Method == http.MethodGet:
		sendJSON(w, 200, map[string]any{"docs": s.store.all()})
	case p == "/api/db/events" && r.Method == http.MethodGet:
		s.events(w, r)
	case p == "/api/db/doc":
		s.document(w, r)
	case p == "/api/db/import" && r.Method == http.MethodPost:
		s.importAll(w, r)
	case p == "/api/push/key" && r.Method == http.MethodGet:
		sendJSON(w, 200, map[string]string{"key": s.push.publicKey})
	case strings.HasPrefix(p, "/api/push/") && r.Method == http.MethodPost:
		s.pushRoute(w, r, strings.TrimPrefix(p, "/api/push/"))
	case p == "/api/assets" && r.Method == http.MethodPost:
		s.upload(w, r)
	case strings.HasPrefix(p, "/_blob/") && r.Method == http.MethodGet:
		s.blob(w, strings.TrimPrefix(p, "/_blob/"))
	case !reading:
		text(w, 405, "Method not allowed")
	default:
		s.static(w, strings.TrimPrefix(p, "/"))
	}
}

func (s *server) document(w http.ResponseWriter, r *http.Request) {
	dp := r.URL.Query().Get("path")
	if !validDoc(dp) {
		refuse(w, 400, "invalid_argument", "bad document path")
		return
	}
	switch r.Method {
	case http.MethodPut:
		raw, ok := jsonBody(w, r, maxDoc+1024)
		if !ok {
			return
		}
		data, err := object(raw)
		if err != nil {
			refuse(w, 400, "invalid_argument", err.Error())
			return
		}
		if len(data) > maxDoc {
			refuse(w, 400, "invalid_argument", "document over 256 KiB")
			return
		}
		before, t, err := s.store.put(dp, data)
		if err != nil {
			refuse(w, 507, "quota_exceeded", err.Error())
			return
		}
		if strings.HasPrefix(dp, "log/") {
			s.push.onLog(data, before)
		}
		sendJSON(w, 200, map[string]any{"ok": true, "t": t})
	case http.MethodDelete:
		s.store.remove(dp)
		sendJSON(w, 200, map[string]bool{"ok": true})
	default:
		refuse(w, 405, "invalid_argument", "method")
	}
}

func (s *server) events(w http.ResponseWriter, r *http.Request) {
	rc := http.NewResponseController(w)
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no")
	updates, stop := s.store.subscribe()
	defer stop()
	ping := time.NewTicker(25 * time.Second)
	defer ping.Stop()
	msg := []byte("retry: 3000\n\n")
	for {
		// A phone that vanished mid-write must not hold this open forever.
		rc.SetWriteDeadline(time.Now().Add(30 * time.Second))
		if _, err := w.Write(msg); err != nil {
			return
		}
		if rc.Flush() != nil {
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-ping.C:
			msg = []byte(": ping\n\n")
		case m, ok := <-updates:
			if !ok {
				return
			}
			msg = fmt.Appendf(nil, "data: %s\n\n", m)
		}
	}
}

// importAll moves existing data in: only into an empty store, unless ?replace=1.
// Off unless PINO_IMPORT=1.
func (s *server) importAll(w http.ResponseWriter, r *http.Request) {
	if !s.imports {
		refuse(w, 404, "not_found", "import is off (PINO_IMPORT)")
		return
	}
	raw, ok := jsonBody(w, r, maxStore)
	if !ok {
		return
	}
	var in struct {
		Docs  map[string]json.RawMessage   `json:"docs"`
		Home  json.RawMessage              `json:"home"`
		Items []map[string]json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		refuse(w, 400, "invalid_argument", "not JSON, or not a Pino export")
		return
	}
	if in.Docs == nil { // the app's own backup
		in.Docs = map[string]json.RawMessage{"home/settings": in.Home}
		for _, it := range in.Items {
			var id string
			if json.Unmarshal(it["id"], &id) != nil {
				continue
			}
			delete(it, "id")
			if b, err := marshal(it); err == nil {
				in.Docs["items/"+id] = b
			}
		}
	}
	next := map[string]json.RawMessage{}
	for k, v := range in.Docs {
		if data, err := object(v); err == nil && validDoc(k) {
			next[k] = data
		}
	}
	if !s.store.replace(next, r.URL.Query().Get("replace") == "1") {
		refuse(w, 409, "invalid_argument", "store is not empty; add ?replace=1 to overwrite")
		return
	}
	sendJSON(w, 200, map[string]any{"ok": true, "imported": len(next)})
}

func (s *server) pushRoute(w http.ResponseWriter, r *http.Request, route string) {
	raw, ok := jsonBody(w, r, 8192)
	if !ok {
		return
	}
	var in struct {
		Endpoint     string        `json:"endpoint"`
		Subscription *subscription `json:"subscription"`
		Person       *string       `json:"person"`
		Prefs        *struct {
			Reminders *bool `json:"reminders"`
			Changes   *bool `json:"changes"`
		} `json:"prefs"`
	}
	if json.Unmarshal(raw, &in) != nil {
		refuse(w, 400, "invalid_argument", "not JSON")
		return
	}
	if in.Endpoint == "" && in.Subscription != nil {
		in.Endpoint = in.Subscription.Endpoint
	}
	switch route {
	case "subscribe":
		pr := prefs{true, true}
		if in.Prefs != nil {
			pr.Reminders = in.Prefs.Reminders == nil || *in.Prefs.Reminders
			pr.Changes = in.Prefs.Changes == nil || *in.Prefs.Changes
		}
		if in.Subscription == nil || !s.push.subscribe(*in.Subscription, in.Person, pr) {
			refuse(w, 400, "invalid_argument", "not a push subscription this server can use")
			return
		}
		sub, _ := s.push.find(in.Subscription.Endpoint)
		sendJSON(w, 200, map[string]any{"ok": true, "person": sub.Person, "prefs": sub.Prefs})
	case "unsubscribe":
		s.push.unsubscribe(in.Endpoint)
		sendJSON(w, 200, map[string]bool{"ok": true})
	case "status":
		if sub, ok := s.push.find(in.Endpoint); ok {
			sendJSON(w, 200, map[string]any{"subscribed": true, "person": sub.Person, "prefs": sub.Prefs})
		} else {
			sendJSON(w, 200, map[string]bool{"subscribed": false})
		}
	case "test":
		res := s.push.test(r.Context(), in.Endpoint)
		code := 200
		if res.Status < 200 || res.Status >= 300 {
			code = 502
		}
		sendJSON(w, code, res)
	default:
		refuse(w, 404, "not_found", "no such push route")
	}
}

func (s *server) upload(w http.ResponseWriter, r *http.Request) {
	ct := contentType(r)
	ext, ok := imageExt[ct]
	if !ok {
		refuse(w, 415, "unsupported_type", "Only JPEG, PNG, WebP or GIF photos")
		return
	}
	b, ok := body(w, r, maxAsset)
	if !ok {
		return
	}
	if len(b) == 0 {
		refuse(w, 400, "invalid_request", "empty")
		return
	}
	var rnd [16]byte
	rand.Read(rnd[:])
	id := hex.EncodeToString(rnd[:])
	err := os.MkdirAll(s.assets, 0o755)
	if err == nil {
		err = writeAtomic(filepath.Join(s.assets, id+ext), b, 0o644)
	}
	if err != nil {
		log.Println("photo not saved:", err)
		refuse(w, 500, "unavailable", "could not save the photo")
		return
	}
	sendJSON(w, 200, map[string]any{"id": id, "url": "/_blob/" + id, "sizeBytes": len(b), "contentType": ct})
}

func (s *server) blob(w http.ResponseWriter, id string) {
	if blobID.MatchString(id) {
		for ct, ext := range imageExt {
			b, err := os.ReadFile(filepath.Join(s.assets, id+ext))
			if err != nil {
				continue
			}
			h := w.Header()
			h.Set("Content-Type", ct)
			h.Set("Cache-Control", "private, max-age=31536000, immutable")
			h.Set("X-Content-Type-Options", "nosniff")
			w.Write(b)
			return
		}
	}
	text(w, 404, "Not found")
}

// static serves the app's own files. index.html gets the parts that only apply when
// self-hosted: the manifest, the Home Screen icon, the data layer and the push client.
func (s *server) static(w http.ResponseWriter, name string) {
	if name == "" {
		name = "index.html"
	}
	b, err := fs.ReadFile(s.app, name) // refuses "..", absolute and unclean paths
	if err != nil {
		text(w, 404, "Not found")
		return
	}
	ext := path.Ext(name)
	if ext == ".html" {
		b = bytes.Replace(b, []byte("</head>"), []byte(`<link rel="manifest" href="manifest.webmanifest">
<link rel="apple-touch-icon" href="icon-180.png">
<meta name="apple-mobile-web-app-capable" content="yes">
<meta name="apple-mobile-web-app-title" content="Pino">
</head>`), 1)
		b = bytes.Replace(b, []byte(`<script src="core.js"></script>`), []byte(`<script src="claude-shim.js"></script>
<script src="push-client.js"></script>
<script src="core.js"></script>`), 1)
	}
	ct := staticType[ext]
	if ct == "" {
		ct = "application/octet-stream"
	}
	h := w.Header()
	h.Set("Content-Type", ct)
	h.Set("Cache-Control", "no-cache")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Content-Security-Policy", csp)
	w.Write(b)
}
