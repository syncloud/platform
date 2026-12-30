package snap

import "time"

type StallTimer interface {
	Reset(d time.Duration) bool
	Stop() bool
}
