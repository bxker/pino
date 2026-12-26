# Verify backup retries

Verified 2026-12-25T22:39:26Z on a4c9cfecf65d323a1455f2386a1b2120d0055e5e with disposable data.

All three TestPhotoRetry cases failed before the fix. Each passed three times with go test -race -count=3 -run '^TestPhotoRetry$' ./internal/backup.

| Criterion | TestPhotoRetry case | Result |
|---|---|---|
| AC1 | nightly | Failure preserved prior status and archive. No new archive appeared. |
| AC2 | nightly, restart | Repaired retries succeeded with matching photo bytes. |
| AC3 | before_update | Retry completed once and remained separate from nightly status. |

- make test passed, including Go race tests, JS checks, 17 JS tests and the version script.
- go vet ./..., go build ./..., go mod tidy -diff, gofmt -l . and git diff --check passed.
- make lint reported zero issues with Go 1.25.1, golangci-lint 2.5.0 and CI's GOFLAGS=-buildvcs=false. Default VCS stamping failed in this worktree.

No live data or deployed service was tested.
