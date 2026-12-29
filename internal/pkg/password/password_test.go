package password

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/go-sphere/httpx"
	"github.com/go-sphere/sphere/utils/secure"
)

func TestAcquireRefusesWhenBusy(t *testing.T) {
	releases := make([]func(), 0, cap(slots))
	for range cap(slots) {
		release, err := Acquire(t.Context())
		if err != nil {
			t.Fatalf("acquire a free slot: %v", err)
		}
		releases = append(releases, release)
	}

	_, err := Acquire(t.Context())
	if _, status, _ := httpx.ParseError(err); err == nil || status != http.StatusServiceUnavailable {
		t.Errorf("acquire while busy: status = %d, err = %v, want 503", status, err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Acquire(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("acquire for a client that left: err = %v, want context.Canceled", err)
	}

	for _, release := range releases {
		release()
	}
	release, err := Acquire(t.Context())
	if err != nil {
		t.Fatalf("acquire after the release: %v", err)
	}
	release()
}

func TestMatch(t *testing.T) {
	hash, err := secure.CryptPassword("secret")
	if err != nil {
		t.Fatal(err)
	}
	if !Match("secret", hash) || Match("wrong", hash) || Match("secret", "") || Match("", "") {
		t.Error("Match must accept the right password of an existing account only")
	}
	// The prefix is the version and the cost, which set the time a check takes.
	const prefix = len("$2a$10$")
	if hash[:prefix] != dummyHash[:prefix] {
		t.Errorf("dummyHash starts with %s and new hashes with %s: an unknown account takes another time", dummyHash[:prefix], hash[:prefix])
	}
}
