package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	maxDoc   = 256 << 10
	maxStore = 50 << 20
)

// doc is one document as stored: its JSON untouched, and when it was written (ms).
type doc struct {
	Data json.RawMessage `json:"data"`
	T    int64           `json:"t"`
}

func (d doc) size() int { return len(d.Data) + 28 } // {"data":…,"t":1234567890123}

// store keeps every document in memory and in one file, db.json, replaced atomically
// shortly after a change. The format is {"v":1,"savedAt":…,"docs":{path:{data,t}}}.
type store struct {
	file    *stateFile
	mu      sync.RWMutex
	docs    map[string]doc
	size    int
	clients map[chan []byte]struct{}
}

var errFull = errors.New("store is full")

func openStore(dir string) (*store, error) {
	s := &store{docs: map[string]doc{}, clients: map[chan []byte]struct{}{}}
	s.file = newStateFile(filepath.Join(dir, "db.json"), 0o644, s.encode)
	raw, err := os.ReadFile(s.file.path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	var f struct {
		Docs map[string]doc `json:"docs"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, fmt.Errorf("db.json unreadable, refusing to start so nothing is overwritten: %w", err)
	}
	for k, d := range f.Docs {
		s.docs[k] = d
		s.size += d.size()
	}
	return s, nil
}

func (s *store) encode() ([]byte, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return marshal(map[string]any{"v": 1, "savedAt": time.Now().UTC().Format("2006-01-02T15:04:05.000Z"), "docs": s.docs})
}

func (s *store) flush() error { return s.file.flush() }

func (s *store) count() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.docs)
}

func (s *store) all() map[string]json.RawMessage {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make(map[string]json.RawMessage, len(s.docs))
	for k, d := range s.docs {
		out[k] = d.Data
	}
	return out
}

func (s *store) get(path string) json.RawMessage {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.docs[path].Data
}

// put writes a document and returns what was there before.
func (s *store) put(path string, data json.RawMessage) (before json.RawMessage, t int64, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := doc{Data: data, T: time.Now().UnixMilli()}
	old, had := s.docs[path]
	size := s.size + d.size()
	if had {
		size -= old.size()
	}
	if size > maxStore {
		return nil, 0, errFull
	}
	s.docs[path], s.size = d, size
	s.file.changed()
	s.broadcast(path, data, d.T)
	return old.Data, d.T, nil
}

func (s *store) remove(path string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	old, had := s.docs[path]
	if !had {
		return
	}
	delete(s.docs, path)
	s.size -= old.size()
	s.file.changed()
	s.broadcast(path, nil, time.Now().UnixMilli())
}

// replace swaps the whole store (import). Without force it only fills an empty one.
func (s *store) replace(next map[string]json.RawMessage, force bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.docs) > 0 && !force {
		return false
	}
	t := time.Now().UnixMilli()
	s.docs, s.size = make(map[string]doc, len(next)), 0
	for k, v := range next {
		d := doc{Data: v, T: t}
		s.docs[k] = d
		s.size += d.size()
		s.broadcast(k, v, t)
	}
	s.file.changed()
	return true
}

// items returns every items/<id> document with its id, in a stable order.
func (s *store) items() []item {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []item
	for k, d := range s.docs {
		id, ok := strings.CutPrefix(k, "items/")
		if !ok {
			continue
		}
		var it item
		if json.Unmarshal(d.Data, &it) == nil && it != nil {
			it["id"] = id
			out = append(out, it)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].str("id") < out[j].str("id") })
	return out
}

/* ---------- live updates ---------- */

func (s *store) subscribe() (chan []byte, func()) {
	c := make(chan []byte, 256)
	s.mu.Lock()
	s.clients[c] = struct{}{}
	s.mu.Unlock()
	return c, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if _, ok := s.clients[c]; ok {
			delete(s.clients, c)
			close(c)
		}
	}
}

// broadcast runs under the write lock, so every client sees changes in order. A client
// too slow to keep up is dropped: its browser reconnects and loads everything again.
func (s *store) broadcast(path string, data json.RawMessage, t int64) {
	msg, err := marshal(struct {
		Path string          `json:"path"`
		Data json.RawMessage `json:"data"`
		T    int64           `json:"t"`
	}{path, data, t})
	if err != nil {
		log.Println("broadcast:", err)
		return
	}
	for c := range s.clients {
		select {
		case c <- msg:
		default:
			delete(s.clients, c)
			close(c)
		}
	}
}

/* ---------- paths and JSON ---------- */

var segment = regexp.MustCompile(`^[A-Za-z0-9_\-.~:@+]{1,200}$`)

// validDoc: collection/document pairs, two to sixteen segments.
func validDoc(path string) bool {
	segs := strings.Split(path, "/")
	if len(segs) < 2 || len(segs) > 16 || len(segs)%2 != 0 {
		return false
	}
	for _, s := range segs {
		if !segment.MatchString(s) || s == "." || s == ".." {
			return false
		}
	}
	return true
}

// object returns raw as a compact JSON object, or an error if it is anything else.
func object(raw []byte) (json.RawMessage, error) {
	raw = bytes.ToValidUTF8(raw, []byte("\uFFFD"))
	var b bytes.Buffer
	if err := json.Compact(&b, raw); err != nil {
		return nil, errors.New("body is not JSON")
	}
	if b.Len() == 0 || b.Bytes()[0] != '{' {
		return nil, errors.New("body must be an object")
	}
	return b.Bytes(), nil
}

// marshal is json.Marshal without rewriting <, > and & as escapes.
func marshal(v any) ([]byte, error) {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	if err := e.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(b.Bytes(), []byte("\n")), nil
}

/* ---------- a file that follows a value in memory ---------- */

type stateFile struct {
	path   string
	mode   fs.FileMode
	encode func() ([]byte, error)
	mu     sync.Mutex // guards dirty and timer
	dirty  bool
	timer  *time.Timer
	write  sync.Mutex // one writer at a time
}

func newStateFile(path string, mode fs.FileMode, encode func() ([]byte, error)) *stateFile {
	return &stateFile{path: path, mode: mode, encode: encode}
}

// changed saves soon, together with whatever else changes in the meantime.
func (f *stateFile) changed() { f.after(200 * time.Millisecond) }

func (f *stateFile) after(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.dirty = true
	if f.timer == nil {
		f.timer = time.AfterFunc(d, func() {
			if err := f.flush(); err != nil {
				log.Println("save failed, trying again:", err)
				f.after(5 * time.Second)
			}
		})
	}
}

func (f *stateFile) flush() error {
	f.write.Lock()
	defer f.write.Unlock()
	f.mu.Lock()
	dirty := f.dirty
	f.dirty = false
	if f.timer != nil {
		f.timer.Stop()
		f.timer = nil
	}
	f.mu.Unlock()
	if !dirty {
		return nil
	}
	b, err := f.encode()
	if err == nil {
		err = writeAtomic(f.path, b, f.mode)
	}
	if err != nil {
		f.mu.Lock()
		f.dirty = true
		f.mu.Unlock()
	}
	return err
}

// writeAtomic replaces path in one step, so a crash leaves the old or the new file whole.
func writeAtomic(path string, b []byte, mode fs.FileMode) error {
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err = f.Write(b); err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
