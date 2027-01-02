package main

import "testing"

func TestTailWriter_KeepsTheEnd(t *testing.T) {
	writer := NewTailWriter(8)
	_, _ = writer.Write([]byte("first line\n"))
	_, _ = writer.Write([]byte("abc\nlast\n\n"))
	if got := writer.LastLine(); got != "last" {
		t.Fatalf("last line %q", got)
	}
}

func TestTailWriter_Empty(t *testing.T) {
	if got := NewTailWriter(8).LastLine(); got != "" {
		t.Fatalf("last line %q", got)
	}
}
