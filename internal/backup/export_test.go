package backup

import "time"

// What the tests need besides what the other packages use.

func (b *Backups) Dir() string                 { return b.dir }
func (b *Backups) Path(label string) string    { return b.path(label) }
func (b *Backups) Labels() []string            { return b.labels() }
func (b *Backups) Nightly(now time.Time) error { return b.nightly(now) }
