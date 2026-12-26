package server_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bxker/vesta/internal/backup"
	"github.com/bxker/vesta/internal/testkit"
)

type moveStatus struct {
	Phase        string   `json:"phase"`
	Docs         int      `json:"docs"`
	Photos       []string `json:"photos"`
	Staged       int      `json:"staged"`
	StagedPhotos []string `json:"sealedPhotos"`
	BackUntil    int64    `json:"backUntil"`
}

func move(f *testkit.Kit) moveStatus {
	f.Helper()
	var s moveStatus
	f.OK(json.Unmarshal([]byte(f.Want(200, f.Do("GET", f.API("move"), "", ""))), &s))
	return s
}

func names(n int) []string {
	out := []string{}
	for i := range n {
		out = append(out, strings.Repeat(string(rune('a'+i)), 22))
	}
	return out
}

func list(xs ...string) string { b, _ := json.Marshal(xs); return string(b) }

// Moving a readable household to encryption: a backup first, nothing written meanwhile, a
// sealed copy the device has checked, then one switch. And back again, with what was added.
func TestMoveToEncryptionAndBack(t *testing.T) {
	f := testkit.Setup(t)
	f.Want(200, f.Do("PUT", f.API("doc?path=items/a"), testkit.JSON, `{"title":"Milk"}`))
	f.Want(200, f.Do("PUT", f.API("doc?path=home/settings"), testkit.JSON, `{"people":[]}`))
	var up struct{ ID string }
	f.OK(json.Unmarshal([]byte(f.Want(200, f.Do("POST", f.API("assets"), "image/jpeg", "\xff\xd8 a photo"))), &up))
	if s := move(f); s.Phase != "" || s.Docs != 2 || len(s.Photos) != 1 || s.Photos[0] != up.ID {
		t.Fatalf("%+v", s)
	}

	f.Want(409, f.Do("POST", f.API("move/start"), testkit.JSON, `{}`)) // no backups set up
	backups := t.TempDir()
	f.Server.Backups = backup.New(backups, f.Dir)
	f.Want(200, f.Do("POST", f.API("move/start"), testkit.JSON, `{}`))
	if made, _ := filepath.Glob(filepath.Join(backups, "vesta-*-before-encryption.tar.gz")); len(made) != 1 {
		t.Error("no backup first:", made)
	}
	f.Want(423, f.Do("PUT", f.API("doc?path=items/b"), testkit.JSON, `{"title":"Late"}`))
	f.Want(423, f.Do("POST", f.API("assets"), "image/jpeg", "\xff\xd8 late"))

	n := names(2)
	for _, x := range n {
		f.Want(200, f.Do("PUT", f.API("move/doc?name="+x), testkit.JSON, `{"text":"c2VhbGVk"}`))
	}
	f.Want(400, f.Do("PUT", f.API("move/doc?name="+n[0]), testkit.JSON, `{"text":"Milk, readable"}`))
	f.Want(200, f.Do("POST", f.API("move/photo?id="+up.ID), "application/octet-stream", "sealed photo"))
	if w := f.Do("GET", f.API("move/photo?id="+up.ID), "", ""); w.Body.String() != "sealed photo" {
		t.Error("the sealed copy of the photo:", w.Code, w.Body)
	}
	if s := move(f); s.Phase != "copying" || s.Staged != 2 || len(s.StagedPhotos) != 1 {
		t.Errorf("%+v", s)
	}
	var staged struct{ Docs map[string]json.RawMessage }
	f.OK(json.Unmarshal([]byte(f.Want(200, f.Do("GET", f.API("move/all"), "", ""))), &staged))
	if len(staged.Docs) != 2 {
		t.Error(staged)
	}
	f.Want(409, f.Do("POST", f.API("move/switch"), testkit.JSON, `{"names":`+list(n[0])+`,"photos":`+list(up.ID)+`}`))
	f.Want(409, f.Do("POST", f.API("move/switch"), testkit.JSON, `{"names":`+list(n...)+`,"photos":[]}`))
	f.Want(200, f.Do("POST", f.API("move/switch"), testkit.JSON, `{"names":`+list(n...)+`,"photos":`+list(up.ID)+`}`))

	if !households(f)[f.HID] {
		t.Fatal("not encrypted after the switch")
	}
	var all struct{ Docs map[string]json.RawMessage }
	f.OK(json.Unmarshal([]byte(f.Want(200, f.Do("GET", f.API("all"), "", ""))), &all))
	if len(all.Docs) != 2 || string(all.Docs["sealed/"+n[0]]) != `{"v":1,"text":"c2VhbGVk"}` {
		t.Error(all.Docs)
	}
	f.Want(403, f.Do("PUT", f.API("doc?path=items/a"), testkit.JSON, `{"title":"An old tab"}`))
	if w := f.Do("GET", "/_blob/"+up.ID, "", ""); w.Body.String() != "sealed photo" {
		t.Error("photo:", w.Body)
	}
	if b, err := os.ReadFile(filepath.Join(f.Dir, "readable-before-encryption.json")); err != nil || !bytes.Contains(b, []byte("Milk")) {
		t.Error("no readable copy kept:", err)
	}
	if s := move(f); s.Phase != "" || s.BackUntil == 0 {
		t.Errorf("%+v", s)
	}

	// The way back, with what was added since.
	f.Want(200, f.Do("POST", f.API("move/back/start"), testkit.JSON, `{}`))
	f.Want(423, f.Do("PUT", f.API("sealed?name="+n[0]), testkit.JSON, sealedDoc(2, "dHdv")))
	f.Want(200, f.Do("PUT", f.API("move/doc?path=items/a"), testkit.JSON, `{"title":"Milk","done":true}`))
	f.Want(200, f.Do("PUT", f.API("move/doc?path=items/c"), testkit.JSON, `{"title":"Added since"}`))
	added := strings.Repeat("cd", 16)
	f.Want(200, f.Do("POST", f.API("move/photo?id="+added), "image/png", "\x89PNG added"))
	f.Want(409, f.Do("POST", f.API("move/back/switch"), testkit.JSON, `{"paths":["items/a"],"photos":`+list(up.ID, added)+`}`))
	f.Want(200, f.Do("POST", f.API("move/back/switch"), testkit.JSON, `{"paths":["items/a","items/c"],"photos":`+list(up.ID, added)+`}`))
	if households(f)[f.HID] {
		t.Fatal("still encrypted")
	}
	all.Docs = nil
	f.OK(json.Unmarshal([]byte(f.Want(200, f.Do("GET", f.API("all"), "", ""))), &all))
	if len(all.Docs) != 2 || string(all.Docs["items/a"]) != `{"title":"Milk","done":true}` {
		t.Error(all.Docs)
	}
	if w := f.Do("GET", "/_blob/"+up.ID, "", ""); w.Body.String() != "\xff\xd8 a photo" || w.Header().Get("Content-Type") != "image/jpeg" {
		t.Error("photo:", w.Body)
	}
	f.Want(200, f.Do("PUT", f.API("doc?path=items/d"), testkit.JSON, `{"title":"Readable again"}`))
}

func TestMoveCanBeCancelledAndIsTheOwnersToStart(t *testing.T) {
	f := testkit.Setup(t)
	f.Server.Backups = backup.New(t.TempDir(), f.Dir)
	f.Want(200, f.Do("PUT", f.API("doc?path=items/a"), testkit.JSON, `{"title":"Milk"}`))
	f.As(f.Join("ben@example.com", "ben"), func() {
		f.Want(403, f.Do("POST", f.API("move/start"), testkit.JSON, `{}`))
	})
	f.Want(200, f.Do("POST", f.API("move/start"), testkit.JSON, `{}`))
	f.Want(409, f.Do("POST", f.API("move/start"), testkit.JSON, `{}`)) // started already: continue it
	f.Want(200, f.Do("PUT", f.API("move/doc?name="+names(1)[0]), testkit.JSON, `{"text":"c2VhbGVk"}`))
	f.Want(200, f.Do("POST", f.API("move/cancel"), testkit.JSON, `{}`))
	if s := move(f); s.Phase != "" || s.Staged != 0 {
		t.Errorf("%+v", s)
	}
	f.Want(200, f.Do("PUT", f.API("doc?path=items/b"), testkit.JSON, `{"title":"Writable again"}`))
	f.Want(409, f.Do("POST", f.API("move/back/start"), testkit.JSON, `{}`)) // never moved
}
