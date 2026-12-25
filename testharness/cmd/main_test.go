package main

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/journeys"
)

func TestVerdict(t *testing.T) {
	for _, tc := range []struct {
		err           error
		failed, known []string
		want          string
	}{
		{nil, nil, nil, statusPass},
		{nil, nil, []string{"deviates"}, statusKnown},
		{nil, []string{"breaks"}, nil, statusFail},
		{nil, []string{"breaks"}, []string{"deviates"}, statusFail},
		{errors.New("boom"), nil, nil, statusFail},
	} {
		if got, _ := verdict(tc.err, tc.failed, tc.known); got != tc.want {
			t.Errorf("verdict(%v, %v, %v) = %s, want %s", tc.err, tc.failed, tc.known, got, tc.want)
		}
	}
}

func TestGuardedWaitsForTimedOutJourney(t *testing.T) {
	var stopped atomic.Bool
	j := journeys.Journey{ID: 1, Run: func(ctx context.Context, _ cosmosclient.Client) error {
		<-ctx.Done()
		time.Sleep(50 * time.Millisecond)
		stopped.Store(true)
		return ctx.Err()
	}}
	err := guarded(context.Background(), cosmosclient.Client{}, j, 20*time.Millisecond)
	if !stopped.Load() {
		t.Fatal("guarded returned before the timed-out journey stopped")
	}
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("got %v, want a timeout", err)
	}
}

func TestGuardedRecoversPanic(t *testing.T) {
	j := journeys.Journey{ID: 1, Run: func(context.Context, cosmosclient.Client) error { panic("bad") }}
	if err := guarded(context.Background(), cosmosclient.Client{}, j, time.Minute); err == nil || !strings.Contains(err.Error(), "panic: bad") {
		t.Fatalf("got %v, want the panic as an error", err)
	}
}
