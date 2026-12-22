package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func backupsFor(f *fixture) *backups {
	return &backups{dir: f.T.TempDir(), data: f.dir, flush: func() error {
		return firstOf(f.accounts.flush(), f.homes.flush(), f.push.flush())
	}}
}

func firstOf(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

func on(s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04", s, time.Local)
	if err != nil {
		panic(err)
	}
	return t
}

func (f *fixture) ok(err error) {
	f.Helper()
	if err != nil {
		f.Fatal(err)
	}
}

func sameList(t *testing.T, what string, got, want []string) {
	t.Helper()
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("%s: %v, want %v", what, got, want)
	}
}

func TestNightlyBackups(t *testing.T) {
	f := setup(t)
	b := backupsFor(f)
	for _, when := range []string{"2027-01-04 22:00", "2027-01-05 02:59", "2027-01-05 03:00", "2027-01-05 03:01", "2027-01-08 09:00"} {
		f.ok(b.nightly(on(when))) // the first at once, and a missed night when Pino is back
	}
	sameList(t, "kept", b.labels(), []string{"2027-01-04", "2027-01-05", "2027-01-08"})
	f.ok(b.nightly(on("2027-02-04 03:00")))
	sameList(t, "after 30 days", b.labels(), []string{"2027-01-05", "2027-01-08", "2027-02-04"})
	if s := b.status(); !s.On || s.Last == 0 || s.Failed || s.Days != 30 {
		t.Error(s)
	}
	if left, _ := filepath.Glob(filepath.Join(b.dir, "*.tmp")); len(left) > 0 {
		t.Error(left)
	}
	if st, err := os.Stat(b.path("2027-02-04")); err != nil || st.Mode().Perm() != 0o600 {
		t.Error("readable by others:", st.Mode(), err)
	}
}

// A backup that can't be written must not cost the ones that exist.
func TestFailedBackupKeepsTheOldOnes(t *testing.T) {
	f := setup(t)
	b := backupsFor(f)
	f.ok(b.nightly(on("2027-01-04 03:00")))
	f.ok(os.Mkdir(b.path("2027-03-01")+".tmp", 0o755)) // in the way
	if b.nightly(on("2027-03-01 03:00")) == nil {
		t.Fatal("no error")
	}
	sameList(t, "kept", b.labels(), []string{"2027-01-04"})
	if !b.status().Failed {
		t.Error("the failure isn't shown")
	}
	if (*backups)(nil).status().On {
		t.Error("on without a folder")
	}
}

// The whole way round: back up, lose and change things, restore, and sign in again.
func TestRestore(t *testing.T) {
	f := setup(t)
	photo := filepath.Join(f.dir, "assets", strings.Repeat("a", 32)+".png")
	f.want(200, f.do("PUT", f.api(docA), appJSON, `{"x":"old"}`))
	first := f.hid
	second, err := f.accounts.addHousehold(session{Account: f.accountID("ana@example.com")}, newHousehold{sealed, sealed})
	f.ok(err)
	f.hid = second.ID
	f.want(200, f.do("PUT", f.api(docA), appJSON, `{"x":"cabin"}`))
	f.hid = first
	f.ok(os.MkdirAll(filepath.Dir(photo), 0o755))
	f.ok(os.WriteFile(photo, []byte("png"), 0o644))
	b := backupsFor(f)
	f.ok(b.nightly(on("2027-01-04 03:00")))

	f.want(200, f.do("PUT", f.api(docA), appJSON, `{"x":"new"}`))
	third, err := f.accounts.addHousehold(session{Account: f.accountID("ana@example.com")}, newHousehold{sealed, sealed})
	f.ok(err)
	f.hid = third.ID
	f.want(200, f.do("PUT", f.api(docA), appJSON, `{"x":"later"}`))
	f.ok(b.flush())
	f.ok(os.Remove(photo))

	b.flush = nil // as at start
	if err := b.restore("2027-01-03", on("2027-01-05 12:00")); err == nil || !strings.Contains(err.Error(), "2027-01-04") {
		t.Error("should name the backups there are:", err)
	}
	for _, bad := range []string{"../../etc/passwd", "2027-01-04/..", "x"} {
		if b.restore(bad, on("2027-01-05 12:00")) == nil {
			t.Error("accepted", bad)
		}
	}
	f.ok(b.restore("2027-01-04", on("2027-01-05 12:00")))

	again := start(t, f.dir)
	again.cookie = f.cookie // the sign-in was in the backup too
	for hid, want := range map[string]string{first: `{"docs":{"items/a":{"x":"old"}}}`, second.ID: `{"docs":{"items/a":{"x":"cabin"}}}`} {
		again.hid = hid
		if got := again.want(200, again.do("GET", again.api("all"), "", "")); got != want {
			t.Errorf("got %s, want %s", got, want)
		}
	}
	if raw, err := os.ReadFile(photo); err != nil || string(raw) != "png" {
		t.Error("photo not restored:", err)
	}
	if _, err := os.Stat(filepath.Join(f.dir, third.Dir, "db.json")); err == nil {
		t.Error("a later household's data is still there")
	}

	// A restart with the same setting must not undo what happened since.
	again.hid = first
	again.want(200, again.do("PUT", again.api(docA), appJSON, `{"x":"since"}`))
	again.ok(again.homes.flush())
	f.ok(b.restore("2027-01-04", on("2027-01-06 12:00")))
	if raw, _ := os.ReadFile(filepath.Join(f.dir, "db.json")); !strings.Contains(string(raw), "since") {
		t.Error("restored twice")
	}

	// And what the restore replaced can itself be restored.
	f.ok(b.restore("2027-01-05-before-restore-120000", on("2027-01-07 12:00")))
	if raw, _ := os.ReadFile(filepath.Join(f.dir, "db.json")); !strings.Contains(string(raw), "new") {
		t.Error("the data from before the restore is gone")
	}
	f.ok(b.restore("", on("2027-01-07 12:00")))
	f.ok(b.restore("2027-01-04", on("2027-01-08 12:00"))) // cleared, so this may run again
	if raw, _ := os.ReadFile(filepath.Join(f.dir, "db.json")); !strings.Contains(string(raw), "old") {
		t.Error("not restored after clearing the setting")
	}
}

func TestDamagedBackupChangesNothing(t *testing.T) {
	f := setup(t)
	b := backupsFor(f)
	f.ok(b.nightly(on("2027-01-04 03:00")))
	raw, err := os.ReadFile(b.path("2027-01-04"))
	f.ok(err)
	f.ok(os.WriteFile(b.path("2027-01-04"), raw[:len(raw)-20], 0o600))
	before, _ := os.ReadFile(filepath.Join(f.dir, "accounts.json"))
	if b.restore("2027-01-04", on("2027-01-05 12:00")) == nil {
		t.Error("no error")
	}
	if after, _ := os.ReadFile(filepath.Join(f.dir, "accounts.json")); string(after) != string(before) {
		t.Error("changed by a damaged backup")
	}
}

func TestBackupBeforeUpdate(t *testing.T) {
	f := setup(t)
	b := backupsFor(f)
	f.ok(b.flush())
	for range 2 {
		f.ok(b.beforeUpdate("1.2.0", on("2027-01-04 12:00")))
		f.ok(b.beforeUpdate("", on("2027-01-04 12:00")))
	}
	f.ok(b.beforeUpdate("1.2.0", on("2027-01-05 12:00")))
	f.ok(b.beforeUpdate("1.3.0", on("2027-01-05 12:00")))
	sameList(t, "made", b.labels(), []string{"2027-01-04-before-1.2.0", "2027-01-05-before-1.3.0"})
	if s := b.status(); s.Last != 0 {
		t.Error("counts as a nightly one")
	}
	empty := &backups{dir: t.TempDir(), data: t.TempDir()}
	f.ok(empty.beforeUpdate("1.2.0", on("2027-01-04 12:00")))
	sameList(t, "new install", empty.labels(), nil)
}

func TestBackupStatusNeedsSignIn(t *testing.T) {
	f := setup(t)
	if got := f.want(200, f.do("GET", "/api/backup", "", "")); got != `{"on":false,"last":0,"failed":false,"days":0}` {
		t.Error(got)
	}
	f.as("", func() { f.want(401, f.do("GET", "/api/backup", "", "")) })
}
