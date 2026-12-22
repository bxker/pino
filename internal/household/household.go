// Package household opens the data of each household.
package household

import (
	"errors"
	"os"
	"path/filepath"
	"sync"

	"github.com/bxker/vesta/internal/account"
	"github.com/bxker/vesta/internal/store"
)

// Home is one household's data: its documents and its photos.
type Home struct {
	*store.Store
	Assets string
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
	hm := &Home{st, filepath.Join(dir, "assets")}
	hs.open[h.Dir] = hm
	return hm, nil
}

func (hs *Homes) Flush() error {
	hs.mu.Lock()
	defer hs.mu.Unlock()
	var err error
	for _, hm := range hs.open {
		err = errors.Join(err, hm.Flush())
	}
	return err
}
