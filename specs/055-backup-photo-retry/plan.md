# Plan: Make publication the backup completion signal

Ticket: gh:55 · Size: small · Plan gate skipped by size.

## Callouts
Go only. No public contract, dependency, permission, migration or deployment changes.

## Approach
Keep the JSON archive under its temporary name during photo copying. Publish by the existing rename after both steps succeed. This keeps status, restore, retention and pre-update checks on one signal without a second file to synchronize. Preserve the order of capture so a later document cannot introduce a photo after enumeration.

## Risks
A failed attempt may already have copied immutable photos. Reuse them on retry. Do not change the contents of prior archives.

## Test strategy
Use temporary directories, force a photo write failure, then repair the destination. Exercise the same instance, a restart, and a pre-update retry.

## Tasks
- [x] **T1** [agent: brainrc-implementer] Publish only after copying photos
  - files: `internal/backup/backup.go`, `internal/backup/backup_test.go`
  - criteria: AC1, AC2, AC3
