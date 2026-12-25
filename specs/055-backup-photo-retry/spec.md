# Spec: Retry incomplete Vesta backups

Ticket: gh:55 · Size: small · Status: approved

## Problem
Vesta can publish a nightly archive before its photos finish copying. If the copy fails, a retry can report success with missing photos. A pre-update archive can also suppress the next attempt.

## Goals
- Make backup completion consistent across retries, restarts, status and retention.

## Non-goals
- Redesign restore, repair historical archives, change scheduling or modify off-site backup jobs.

## Acceptance criteria
- **AC1**: Given an older valid backup and a blocked photo destination, when the nightly backup fails, then the failure is reported, the last successful backup stays unchanged, no new archive is offered for restore and no old backup is pruned.
- **AC2**: Given that failure, when the destination is repaired and the same night is retried with or without an intervening restart, then every fixture photo matches its original bytes, status reports success and later runs recognize the completed backup.
- **AC3**: Given a failed photo copy before an update, when Vesta starts again for that version after repair, then the backup is retried and succeeds exactly once. Completed pre-update backups do not count as nightly backups.

## Success measures
| Measure | Baseline | Target | Source | Check |
|---|---|---|---|---|
| Retries reporting success with a missing photo in three isolated trials | 3 of 3 (issue #55) | = 0 false successes in 3 trials | manual: repeat the blocked-destination test with synthetic data against the released revision | 7 days after deploy |

## Constraints
Keep existing Vesta and Pino archives restorable. Preserve the shared photo directory, retention period and standard-library-only build. Use disposable data for all tests.

## Requirement changes
### Area: backups
Purpose: Keep restorable household snapshots and their photos together.
#### ADDED: Incomplete nightly backups
A failed photo copy SHALL leave the previous successful backup visible and prevent pruning. (AC1)
#### ADDED: Nightly retry
A repaired destination SHALL allow the same night's backup to complete across restarts with all required photos intact. (AC2)
#### ADDED: Pre-update retry
Only completed pre-update backups SHALL suppress another attempt for the same version. (AC3)

## Open questions
None.
