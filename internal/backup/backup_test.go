package backup_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bxker/vesta/internal/account"
	"github.com/bxker/vesta/internal/backup"
	"github.com/bxker/vesta/internal/testkit"
)

func backupsFor(f *testkit.Kit) *backup.Backups {
	b := backup.New(f.T.TempDir(), f.Dir)
	b.Flush = func() error { return errors.Join(f.Accounts.Flush(), f.Homes.Flush(), f.Push.Flush()) }
	return b
}

func on(s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04", s, time.Local)
	if err != nil {
		panic(err)
	}
	return t
}

func sameList(t *testing.T, what string, got, want []string) {
	t.Helper()
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("%s: %v, want %v", what, got, want)
	}
}

func TestNightlyBackups(t *testing.T) {
	f := testkit.Setup(t)
	b := backupsFor(f)
	for _, when := range []string{"2027-01-04 22:00", "2027-01-05 02:59", "2027-01-05 03:00", "2027-01-05 03:01", "2027-01-08 09:00"} {
		f.OK(b.Nightly(on(when))) // the first at once, and a missed night when Vesta is back
	}
	sameList(t, "kept", b.Labels(), []string{"2027-01-04", "2027-01-05", "2027-01-08"})
	f.OK(b.Nightly(on("2027-02-04 03:00")))
	sameList(t, "after 30 days", b.Labels(), []string{"2027-01-05", "2027-01-08", "2027-02-04"})
	if s := b.Status(); !s.On || s.Last == 0 || s.Failed || s.Days != 30 {
		t.Error(s)
	}
	if left, _ := filepath.Glob(filepath.Join(b.Dir(), "*.tmp")); len(left) > 0 {
		t.Error(left)
	}
	if st, err := os.Stat(b.Path("2027-02-04")); err != nil || st.Mode().Perm() != 0o600 {
		t.Error("readable by others:", st.Mode(), err)
	}
}

// A backup that can't be written must not cost the ones that exist.

func TestFailedBackupKeepsTheOldOnes(t *testing.T) {
	f := testkit.Setup(t)
	b := backupsFor(f)
	f.OK(b.Nightly(on("2027-01-04 03:00")))
	f.OK(os.Mkdir(b.Path("2027-03-01")+".tmp", 0o755)) // in the way
	if b.Nightly(on("2027-03-01 03:00")) == nil {
		t.Fatal("no error")
	}
	sameList(t, "kept", b.Labels(), []string{"2027-01-04"})
	if !b.Status().Failed {
		t.Error("the failure isn't shown")
	}
	if (*backup.Backups)(nil).Status().On {
		t.Error("on without a folder")
	}
}

// The whole way round: back up, lose and change things, restore, and sign in again.

func TestRestore(t *testing.T) {
	f := testkit.Setup(t)
	photo := filepath.Join(f.Dir, "assets", strings.Repeat("a", 32)+".png")
	f.Want(200, f.Do("PUT", f.API(testkit.Doc), testkit.JSON, `{"x":"old"}`))
	first := f.HID
	second, err := f.Accounts.AddHousehold(account.Session{Account: f.AccountID("ana@example.com")}, account.NewHousehold{Key: testkit.Sealed, Label: testkit.Sealed})
	f.OK(err)
	f.HID = second.ID
	f.Want(200, f.Do("PUT", f.API(testkit.Doc), testkit.JSON, `{"x":"cabin"}`))
	f.HID = first
	f.OK(os.MkdirAll(filepath.Dir(photo), 0o755))
	f.OK(os.WriteFile(photo, []byte("png"), 0o644))
	b := backupsFor(f)
	f.OK(b.Nightly(on("2027-01-04 03:00")))

	f.Want(200, f.Do("PUT", f.API(testkit.Doc), testkit.JSON, `{"x":"new"}`))
	third, err := f.Accounts.AddHousehold(account.Session{Account: f.AccountID("ana@example.com")}, account.NewHousehold{Key: testkit.Sealed, Label: testkit.Sealed})
	f.OK(err)
	f.HID = third.ID
	f.Want(200, f.Do("PUT", f.API(testkit.Doc), testkit.JSON, `{"x":"later"}`))
	f.OK(b.Flush())
	f.OK(os.Remove(photo))

	b.Flush = nil // as at start
	if err := b.Restore("2027-01-03", on("2027-01-05 12:00")); err == nil || !strings.Contains(err.Error(), "2027-01-04") {
		t.Error("should name the backups there are:", err)
	}
	for _, bad := range []string{"../../etc/passwd", "2027-01-04/..", "x"} {
		if b.Restore(bad, on("2027-01-05 12:00")) == nil {
			t.Error("accepted", bad)
		}
	}
	// A backup from when the app was called Pino counts like any other.
	f.OK(os.Rename(filepath.Join(b.Dir(), "vesta-2027-01-04.tar.gz"), filepath.Join(b.Dir(), "pino-2027-01-04.tar.gz")))
	f.OK(b.Restore("2027-01-04", on("2027-01-05 12:00")))

	again := testkit.Start(t, f.Dir)
	again.Cookie = f.Cookie // the sign-in was in the backup too
	for hid, want := range map[string]string{first: `{"docs":{"items/a":{"x":"old"}}}`, second.ID: `{"docs":{"items/a":{"x":"cabin"}}}`} {
		again.HID = hid
		if got := again.Want(200, again.Do("GET", again.API("all"), "", "")); got != want {
			t.Errorf("got %s, want %s", got, want)
		}
	}
	if raw, err := os.ReadFile(photo); err != nil || string(raw) != "png" {
		t.Error("photo not restored:", err)
	}
	if _, err := os.Stat(filepath.Join(f.Dir, third.Dir, "db.json")); err == nil {
		t.Error("a later household's data is still there")
	}

	// A restart with the same setting must not undo what happened since.
	again.HID = first
	again.Want(200, again.Do("PUT", again.API(testkit.Doc), testkit.JSON, `{"x":"since"}`))
	again.OK(again.Homes.Flush())
	f.OK(b.Restore("2027-01-04", on("2027-01-06 12:00")))
	if raw, _ := os.ReadFile(filepath.Join(f.Dir, "db.json")); !strings.Contains(string(raw), "since") {
		t.Error("restored twice")
	}

	// And what the restore replaced can itself be restored.
	f.OK(b.Restore("2027-01-05-before-restore-120000", on("2027-01-07 12:00")))
	if raw, _ := os.ReadFile(filepath.Join(f.Dir, "db.json")); !strings.Contains(string(raw), "new") {
		t.Error("the data from before the restore is gone")
	}
	f.OK(b.Restore("", on("2027-01-07 12:00")))
	f.OK(b.Restore("2027-01-04", on("2027-01-08 12:00"))) // cleared, so this may run again
	if raw, _ := os.ReadFile(filepath.Join(f.Dir, "db.json")); !strings.Contains(string(raw), "old") {
		t.Error("not restored after clearing the setting")
	}
}

func TestDamagedBackupChangesNothing(t *testing.T) {
	f := testkit.Setup(t)
	b := backupsFor(f)
	f.OK(b.Nightly(on("2027-01-04 03:00")))
	raw, err := os.ReadFile(b.Path("2027-01-04"))
	f.OK(err)
	f.OK(os.WriteFile(b.Path("2027-01-04"), raw[:len(raw)-20], 0o600))
	before, _ := os.ReadFile(filepath.Join(f.Dir, "accounts.json"))
	if b.Restore("2027-01-04", on("2027-01-05 12:00")) == nil {
		t.Error("no error")
	}
	if after, _ := os.ReadFile(filepath.Join(f.Dir, "accounts.json")); string(after) != string(before) {
		t.Error("changed by a damaged backup")
	}
}

func TestBackupBeforeUpdate(t *testing.T) {
	f := testkit.Setup(t)
	b := backupsFor(f)
	f.OK(b.Flush())
	for range 2 {
		f.OK(b.BeforeUpdate("1.2.0", on("2027-01-04 12:00")))
		f.OK(b.BeforeUpdate("", on("2027-01-04 12:00")))
	}
	f.OK(b.BeforeUpdate("1.2.0", on("2027-01-05 12:00")))
	f.OK(b.BeforeUpdate("1.3.0", on("2027-01-05 12:00")))
	sameList(t, "made", b.Labels(), []string{"2027-01-04-before-1.2.0", "2027-01-05-before-1.3.0"})
	if s := b.Status(); s.Last != 0 {
		t.Error("counts as a nightly one")
	}
	empty := backup.New(t.TempDir(), t.TempDir())
	f.OK(empty.BeforeUpdate("1.2.0", on("2027-01-04 12:00")))
	sameList(t, "new install", empty.Labels(), nil)
}

// A photo failure must leave the label available for another attempt.
func TestPhotoRetry(t *testing.T) {
	for _, scenario := range []string{"nightly", "restart", "before update"} {
		t.Run(scenario, func(t *testing.T) {
			f := testkit.Setup(t)
			b := backupsFor(f)
			const old = "2027-01-04"
			f.OK(b.Nightly(on(old + " 03:00")))
			last := b.Status().Last

			photo := filepath.Join("assets", strings.Repeat("b", 32)+".jpg")
			f.OK(os.MkdirAll(filepath.Join(f.Dir, "assets"), 0o755))
			f.OK(os.WriteFile(filepath.Join(f.Dir, photo), []byte("photo"), 0o644))
			dst := filepath.Join(b.Dir(), "photos", photo)
			block := filepath.Dir(dst)
			f.OK(os.MkdirAll(filepath.Dir(block), 0o755))
			if scenario == "restart" {
				block = dst // a directory is not a saved photo
				f.OK(os.MkdirAll(block, 0o755))
			} else {
				f.OK(os.WriteFile(block, nil, 0o600)) // a file where the directory belongs
			}

			const day = "2027-03-01" // old is now past retention
			update := scenario == "before update"
			label := day
			if update {
				label += "-before-1.2.0"
			}
			run := func() error {
				if update {
					return b.BeforeUpdate("1.2.0", on(day+" 03:00"))
				}
				return b.Nightly(on(day + " 03:00"))
			}
			if err := run(); err == nil {
				t.Fatal("expected photo copy to fail")
			}
			sameList(t, "after failure", b.Labels(), []string{old})
			if s := b.Status(); s.Last != last || (!update && !s.Failed) {
				t.Errorf("status after failure: %+v", s)
			}
			if _, err := os.Stat(b.Path(label) + ".tmp"); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("temporary archive left behind: %v", err)
			}

			f.OK(os.Remove(block))
			if scenario != "nightly" {
				b = backup.New(b.Dir(), f.Dir)
			}
			f.OK(run())
			sameList(t, "after retry", b.Labels(), []string{label})
			if raw, err := os.ReadFile(dst); err != nil || string(raw) != "photo" {
				t.Errorf("photo after retry: %q, %v", raw, err)
			}
			if s := b.Status(); s.Failed || (s.Last == 0) != update {
				t.Errorf("status after retry: %+v", s)
			}
			b = backup.New(b.Dir(), f.Dir)
			b.Flush = func() error { return errors.New("completed backup attempted again") }
			f.OK(run())
		})
	}
}
