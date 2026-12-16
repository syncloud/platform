package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func readOutcome(t *testing.T, path string) string {
	content, err := os.ReadFile(path)
	must(t, err)
	return string(content)
}

func TestOutcome_StartedUntilItFinishes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "outcome")
	must(t, NewOutcome(path).Started())
	if got := readOutcome(t, path); got != "os upgrade did not finish" {
		t.Fatalf("outcome %q", got)
	}
}

func TestOutcome_FailedOnOneLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "outcome")
	outcome := NewOutcome(path)
	must(t, outcome.Started())
	must(t, outcome.Failed(errors.Join(errors.New("unable to download bullseye"), errors.New("restore failed"))))
	if got := readOutcome(t, path); got != "os upgrade failed: unable to download bullseye; restore failed" {
		t.Fatalf("outcome %q", got)
	}
}

func TestOutcome_SucceededRemovesIt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "outcome")
	outcome := NewOutcome(path)
	must(t, outcome.Started())
	must(t, outcome.Succeeded())
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("outcome still there: %v", err)
	}
}

func TestOutcome_SucceededWithoutStart(t *testing.T) {
	must(t, NewOutcome(filepath.Join(t.TempDir(), "outcome")).Succeeded())
}
