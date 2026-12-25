# backups

Keep restorable household snapshots and their photos together.

### Incomplete nightly backups
A failed photo copy SHALL leave the previous successful backup visible and prevent pruning. (AC1)
_Last changed by 055-backup-photo-retry._

### Nightly retry
A repaired destination SHALL allow the same night's backup to complete across restarts with all required photos intact. (AC2)
_Last changed by 055-backup-photo-retry._

### Pre-update retry
Only completed pre-update backups SHALL suppress another attempt for the same version. (AC3)
_Last changed by 055-backup-photo-retry._
