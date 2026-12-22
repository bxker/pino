// Package statefile keeps a value in memory and saves it to a file, whole, soon after it changes.
package statefile

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"log"
	"os"
	"sync"
	"time"
)

// Marshal is json.Marshal without rewriting <, > and & as escapes.
func Marshal(v any) ([]byte, error) {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	if err := e.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(b.Bytes(), []byte("\n")), nil
}

type File struct {
	path   string
	mode   fs.FileMode
	encode func() ([]byte, error)
	mu     sync.Mutex // guards dirty and timer
	dirty  bool
	timer  *time.Timer
	write  sync.Mutex // one writer at a time
}

func New(path string, mode fs.FileMode, encode func() ([]byte, error)) *File {
	return &File{path: path, mode: mode, encode: encode}
}

// Read returns what is in the file now.
func (f *File) Read() ([]byte, error) { return os.ReadFile(f.path) }

// Changed saves soon, together with whatever else changes in the meantime.
func (f *File) Changed() { f.after(200 * time.Millisecond) }

func (f *File) after(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.dirty = true
	if f.timer == nil {
		f.timer = time.AfterFunc(d, func() {
			if err := f.Flush(); err != nil {
				log.Println("save failed, trying again:", err)
				f.after(5 * time.Second)
			}
		})
	}
}

func (f *File) Flush() error {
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
		err = WriteAtomic(f.path, b, f.mode)
	}
	if err != nil {
		f.mu.Lock()
		f.dirty = true
		f.mu.Unlock()
	}
	return err
}

// WriteAtomic replaces path in one step, so a crash leaves the old or the new file whole.
func WriteAtomic(path string, b []byte, mode fs.FileMode) error {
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
