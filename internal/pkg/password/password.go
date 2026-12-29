// Package password checks and limits passwords for endpoints that need no token.
//
// A bcrypt hash takes tens of milliseconds of CPU, and the rate limits are per
// client IP, so enough clients together could keep every core busy with logins
// and stall the rest of the service. Take a slot with [Acquire] before hashing.
package password

import (
	"context"
	"net/http"
	"runtime"
	"time"

	"github.com/go-sphere/httpx"
	"github.com/go-sphere/sphere/utils/secure"
)

// maxWait lets a few people log in at the same moment without an error.
const maxWait = time.Second

// slots leaves half of the cores to other requests.
var slots = make(chan struct{}, max(1, runtime.GOMAXPROCS(0)/2))

var errBusy = httpx.NewWithStatus(http.StatusServiceUnavailable, "too many logins at the moment, try again later")

// Acquire waits up to a second for one of the slots that all password
// endpoints share, and fails with a 503 when none is free by then. Call release
// once the hashing is done. Acquire before opening a transaction, so that
// waiting requests hold no database connection.
func Acquire(ctx context.Context) (release func(), err error) {
	timer := time.NewTimer(maxWait)
	defer timer.Stop()
	select {
	case slots <- struct{}{}:
		return func() { <-slots }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-timer.C:
		return nil, errBusy
	}
}

// dummyHash is the hash of a random string nobody kept.
const dummyHash = "$2a$10$gbOJpsnIp/l2F2CUPe50I.crBq.NDz94DPFFK3OjUDJVoUPeUBVhi"

// Match reports whether plain is the password behind hash. For an account that
// does not exist, call it with an empty hash: it returns false after the same
// time, so the response does not tell which accounts exist.
func Match(plain, hash string) bool {
	if hash == "" {
		secure.IsPasswordMatch(plain, dummyHash)
		return false
	}
	return secure.IsPasswordMatch(plain, hash)
}
