// Package household opens the data of each household.
package household

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"github.com/bxker/vesta/internal/account"
	"github.com/bxker/vesta/internal/statefile"
	"github.com/bxker/vesta/internal/store"
)

// Home is one household's data: its documents and its photos.
type Home struct {
	*store.Store
	Assets string
	Dir    string
	// Staging holds a copy of the documents while the household moves to encryption or back.
	Staging *store.Store

	mu   sync.Mutex
	move Move
}

// Move is where a household is in moving to encryption (or back), kept in move.json.
type Move struct {
	Phase    string `json:"phase"` // "", "copying" (to encryption) or "back" (to readable)
	Started  int64  `json:"started,omitempty"`
	By       string `json:"by,omitempty"`
	Switched int64  `json:"switched,omitempty"` // when it became encrypted
}

func (hm *Home) Move() Move {
	hm.mu.Lock()
	defer hm.mu.Unlock()
	return hm.move
}

// SetMove saves at once, so a restart never forgets that writes are paused.
func (hm *Home) SetMove(m Move) error {
	b, err := statefile.Marshal(m)
	if err == nil {
		err = statefile.WriteAtomic(filepath.Join(hm.Dir, "move.json"), b, 0o644)
	}
	if err != nil {
		return err
	}
	hm.mu.Lock()
	hm.move = m
	hm.mu.Unlock()
	return nil
}

// Homes opens each household's data. The first household lives directly in DATA_DIR, where
// all data was before there were accounts; the others live in households/<id>.
type Homes struct {
	dir      string
	Accounts *account.Accounts
	mu       sync.Mutex
	open     map[string]*Home // by household.Dir
}

// Open opens everything now, so a damaged file stops the start.
func Open(dir string, a *account.Accounts) (*Homes, error) {
	hs := &Homes{dir: dir, Accounts: a, open: map[string]*Home{}}
	for _, h := range append(a.All(), account.Household{}) {
		if _, err := hs.Get(h); err != nil {
			return nil, err
		}
	}
	return hs, nil
}

func (hs *Homes) Get(h account.Household) (*Home, error) {
	hs.mu.Lock()
	defer hs.mu.Unlock()
	if hm := hs.open[h.Dir]; hm != nil {
		return hm, nil
	}
	dir := filepath.Join(hs.dir, h.Dir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	st, err := store.Open(dir)
	if err != nil {
		return nil, err
	}
	staging := filepath.Join(dir, "moving")
	if err := os.MkdirAll(staging, 0o755); err != nil {
		return nil, err
	}
	sg, err := store.Open(staging)
	if err != nil {
		return nil, err
	}
	hm := &Home{Store: st, Assets: filepath.Join(dir, "assets"), Dir: dir, Staging: sg}
	if raw, err := os.ReadFile(filepath.Join(dir, "move.json")); err == nil {
		if err := json.Unmarshal(raw, &hm.move); err != nil {
			return nil, errors.New("move.json unreadable: " + err.Error())
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	hs.open[h.Dir] = hm
	return hm, nil
}

func (hs *Homes) Flush() error {
	hs.mu.Lock()
	defer hs.mu.Unlock()
	var err error
	for _, hm := range hs.open {
		err = errors.Join(err, hm.Flush(), hm.Staging.Flush())
	}
	return err
}
