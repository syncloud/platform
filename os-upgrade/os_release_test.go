package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOsRelease_Codename(t *testing.T) {
	path := filepath.Join(t.TempDir(), "os-release")
	must(t, os.WriteFile(path, []byte("PRETTY_NAME=\"Debian GNU/Linux 10 (buster)\"\nVERSION_CODENAME=\"buster\"\nID=debian\n"), 0644))
	codename, err := NewOsRelease(path).Codename()
	must(t, err)
	if codename != "buster" {
		t.Fatalf("codename %s", codename)
	}
}

func TestOsRelease_MissingCodename(t *testing.T) {
	path := filepath.Join(t.TempDir(), "os-release")
	must(t, os.WriteFile(path, []byte("ID=debian\nVERSION_CODENAME=\n"), 0644))
	_, err := NewOsRelease(path).Codename()
	if err == nil {
		t.Fatal("expected error")
	}
}
