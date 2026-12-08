package main

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
)

// countingSecretsManager wraps fakeSecretsManager, counting PutSecretValue
// calls.
type countingSecretsManager struct {
	fakeSecretsManager

	puts atomic.Int32
}

func (sm *countingSecretsManager) PutSecretValue(ctx context.Context, params *secretsmanager.PutSecretValueInput, optFns ...func(*secretsmanager.Options)) (*secretsmanager.PutSecretValueOutput, error) {
	sm.puts.Add(1)

	return sm.fakeSecretsManager.PutSecretValue(ctx, params, optFns...)
}

func TestInceptionCheck(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 4, 13, 0, 0, 0, time.UTC)

	err := inceptionCheck("2026-12-04", now)()
	if err != nil {
		t.Errorf("inceptionCheck() on the Inception date = %q, but want no error", err)
	}

	for _, inception := range []string{"2026-12-03", "2026-12-05", ""} {
		err := inceptionCheck(inception, now)()
		if err == nil || !strings.Contains(err.Error(), "today is not the Inception date") {
			t.Errorf("inceptionCheck(%q) = %v, but want Inception date error", inception, err)
		}
	}
}

func TestGetOrCreateSeed(t *testing.T) {
	t.Parallel()

	errNotAllowed := errors.New("not allowed")

	for _, tc := range []struct {
		name      string
		id        string
		mayCreate func() error
		want      []byte
		wantPuts  int32
		wantErr   string
	}{
		{
			name:     "fetch error",
			id:       "missing",
			wantPuts: 0,
			wantErr:  "error fetching seed",
		},
		{
			name:      "existing seed, creation not allowed",
			id:        "real",
			mayCreate: func() error { return errNotAllowed },
			want:      []byte("hello world"),
			wantPuts:  0,
		},
		{
			name:     "existing seed, no check",
			id:       "real",
			want:     []byte("hello world"),
			wantPuts: 0,
		},
		{
			name:      "empty seed, creation not allowed",
			id:        "empty",
			mayCreate: func() error { return errNotAllowed },
			wantPuts:  0,
			wantErr:   "not allowed",
		},
		{
			name:      "empty seed, creation allowed",
			id:        "empty",
			mayCreate: func() error { return nil },
			wantPuts:  1,
		},
		{
			name:     "empty seed, no check",
			id:       "empty",
			wantPuts: 1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			testSM := &countingSecretsManager{}

			got, err := getOrCreateSeed(t.Context(), testSM, tc.id, tc.mayCreate)

			puts := testSM.puts.Load()
			if puts != tc.wantPuts {
				t.Errorf("getOrCreateSeed(%q) made %d PutSecretValue calls, but want %d", tc.id, puts, tc.wantPuts)
			}

			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Errorf("getOrCreateSeed(%q) = %#v, %v, but want error %q", tc.id, got, err, tc.wantErr)
				}

				return
			}

			if err != nil {
				t.Fatalf("getOrCreateSeed(%q) = %q, but want no error", tc.id, err)
			}

			checkSeed(t, tc.id, got, tc.want)
		})
	}
}

// checkSeed checks that got equals want or, if want is nil, that got is a
// newly created seed.
func checkSeed(t *testing.T, id string, got, want []byte) {
	t.Helper()

	switch {
	case want != nil && !bytes.Equal(got, want):
		t.Errorf("getOrCreateSeed(%q) = %#v, but want %#v", id, got, want)
	case want == nil && len(got) != seedLen:
		t.Errorf("getOrCreateSeed(%q) returned a %d-byte seed, but want a new %d-byte seed", id, len(got), seedLen)
	}
}
