fix: publish backups only after photos are copied

## Why
A failed photo copy left an archive that made retries skip missing photos.

## What changed
- Keep the verified archive temporary until photo copying succeeds.
- Reject non-regular photo destinations and report lookup errors.

## Acceptance criteria
- [x] AC1 Preserve prior status and backups on failure (`TestPhotoRetry/nightly`).
- [x] AC2 Retry with matching photos across restarts (`TestPhotoRetry/restart`).
- [x] AC3 Complete each pre-update backup once (`TestPhotoRetry/before_update`).

## How to verify
```sh
go test -race -count=3 -run '^TestPhotoRetry$' ./internal/backup
make test
```

## Follow-ups
Existing archives remain unchanged. Vesta still trusts previously copied regular files.

Spec: `specs/055-backup-photo-retry/spec.md` · Plan: `specs/055-backup-photo-retry/plan.md`
Closes #55
