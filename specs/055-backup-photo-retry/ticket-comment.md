The proposed fix keeps failed photo copies eligible for retry, including after restart.
Run `go test -race -count=3 -run '^TestPhotoRetry$' ./internal/backup` to verify all three cases.
PR: <PR_URL>
