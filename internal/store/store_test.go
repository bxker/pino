package store

import (
	"encoding/json"
	"testing"
)

func TestFullStore(t *testing.T) {
	s := open(t, t.TempDir())
	s.size = maxStore
	if _, _, err := s.Put("items/a", json.RawMessage(`{"x":1}`)); err == nil {
		t.Error("a full store took more")
	}
}

// What a store says it holds has to survive a restart, or the limit drifts.
func TestSizeSurvivesARestart(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	for _, p := range []string{"items/a", "items/b", "items/a"} {
		if _, _, err := s.Put(p, json.RawMessage(`{"title":"<b>& 日本","n":1.50}`)); err != nil {
			t.Fatal(err)
		}
	}
	s.Remove("items/b")
	if err := s.Flush(); err != nil {
		t.Fatal(err)
	}
	if again := open(t, dir); again.size != s.size || again.Count() != 1 {
		t.Errorf("size %d after a restart, %d before; %d documents", again.size, s.size, again.Count())
	}
}

// A phone that stops reading must not slow everyone else down.
func TestSlowClientsAreDropped(t *testing.T) {
	s := open(t, t.TempDir())
	updates, stop := s.Subscribe()
	defer stop()
	for range cap(updates) + 1 {
		if _, _, err := s.Put("items/a", json.RawMessage(`{}`)); err != nil {
			t.Fatal(err)
		}
	}
	for range updates { // ends only when the store closed it
	}
	if len(s.clients) != 0 {
		t.Error("still subscribed")
	}
}

func open(t *testing.T, dir string) *Store {
	t.Helper()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return s
}
