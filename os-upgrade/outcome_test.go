package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func newOutcome(path string) *Outcome {
	return NewOutcome(path, func() time.Time {
		return time.Date(2026, 12, 30, 3, 1, 0, 0, time.FixedZone("CET", 3600))
	})
}

func readOutcome(t *testing.T, path string) string {
	content, err := os.ReadFile(path)
	must(t, err)
	return string(content)
}

func TestOutcome_StartedUntilItFinishes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "outcome")
	must(t, newOutcome(path).Started())
	if got := readOutcome(t, path); got != "os upgrade started at 2026-12-30 02:01 UTC did not finish" {
		t.Fatalf("outcome %q", got)
	}
}

func TestOutcome_FailedOnOneLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "outcome")
	outcome := newOutcome(path)
	must(t, outcome.Started())
	must(t, outcome.Failed(errors.Join(errors.New("unable to download bullseye"), errors.New("restore failed"))))
	if got := readOutcome(t, path); got != "os upgrade failed at 2026-12-30 02:01 UTC: unable to download bullseye; restore failed" {
		t.Fatalf("outcome %q", got)
	}
}

func TestOutcome_SucceededRemovesIt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "outcome")
	outcome := newOutcome(path)
	must(t, outcome.Started())
	must(t, outcome.Succeeded())
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("outcome still there: %v", err)
	}
}

func TestOutcome_SucceededWithoutStart(t *testing.T) {
	must(t, newOutcome(filepath.Join(t.TempDir(), "outcome")).Succeeded())
}
