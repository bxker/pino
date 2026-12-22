package main

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
)

// home is one household's data: its documents and its photos.
type home struct {
	*store
	assets string
}

// homes opens each household's data. The first household lives directly in DATA_DIR, where
// all data was before there were accounts; the others live in households/<id>.
type homes struct {
	dir      string
	accounts *accounts
	mu       sync.Mutex
	open     map[string]*home // by household.Dir
}

// openHomes opens everything now, so a damaged file stops the start.
func openHomes(dir string, a *accounts) (*homes, error) {
	hs := &homes{dir: dir, accounts: a, open: map[string]*home{}}
	for _, h := range append(a.all(), household{}) {
		if _, err := hs.get(h); err != nil {
			return nil, err
		}
	}
	return hs, nil
}

func (hs *homes) get(h household) (*home, error) {
	hs.mu.Lock()
	defer hs.mu.Unlock()
	if hm := hs.open[h.Dir]; hm != nil {
		return hm, nil
	}
	dir := filepath.Join(hs.dir, h.Dir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	st, err := openStore(dir)
	if err != nil {
		return nil, err
	}
	hm := &home{st, filepath.Join(dir, "assets")}
	hs.open[h.Dir] = hm
	return hm, nil
}

func (hs *homes) flush() error {
	hs.mu.Lock()
	defer hs.mu.Unlock()
	var err error
	for _, hm := range hs.open {
		err = errors.Join(err, hm.flush())
	}
	return err
}
