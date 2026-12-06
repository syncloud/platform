package main

import (
	"fmt"
	"os"
	"strings"
)

type OsRelease struct {
	path string
}

func NewOsRelease(path string) *OsRelease {
	return &OsRelease{path: path}
}

func (r *OsRelease) Codename() (string, error) {
	content, err := os.ReadFile(r.path)
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(content), "\n") {
		value, found := strings.CutPrefix(strings.TrimSpace(line), "VERSION_CODENAME=")
		if found {
			codename := strings.Trim(value, `"'`)
			if codename != "" {
				return codename, nil
			}
		}
	}
	return "", fmt.Errorf("no VERSION_CODENAME in %s", r.path)
}
