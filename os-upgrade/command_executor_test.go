package main

import (
	"context"
	"testing"
)

func TestCommandExecutor_FailureCarriesTheReason(t *testing.T) {
	executor := NewCommandExecutor(context.Background())
	err := executor.Run("sh", "-c", "echo 'dpkg: error processing archive x.deb (--unpack):' >&2; echo ' trying to overwrite y' >&2; exit 1")
	if err == nil || err.Error() != "exit status 1: trying to overwrite y" {
		t.Fatalf("error %v", err)
	}
}

func TestCommandExecutor_FailureWithoutReason(t *testing.T) {
	executor := NewCommandExecutor(context.Background())
	err := executor.Run("sh", "-c", "echo noise >&2; exit 2")
	if err == nil || err.Error() != "exit status 2" {
		t.Fatalf("error %v", err)
	}
}

func TestCommandExecutor_Success(t *testing.T) {
	executor := NewCommandExecutor(context.Background())
	err := executor.Run("sh", "-c", "echo 'E: not an error' >&2")
	if err != nil {
		t.Fatalf("error %v", err)
	}
}
