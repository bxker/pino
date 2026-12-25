Verify Vesta backup retries seven days after deployment

Seven days after #55 goes live, run `go test -count=3 -run '^TestPhotoRetry$' ./internal/backup` on the released revision with synthetic data. Record the revision and result. Target zero false successes in three trials, down from three.
