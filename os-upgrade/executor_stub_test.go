package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

type ExecutorStub struct {
	root        string
	calls       []string
	loaded      []string
	unavailable string
	stuck       bool
	failOn      string
	installed   []string
	states      []string
	held        []string
	unmet       string
	pulled      []string
	auto        []string
	ran         []string
	keyringFrom []string
}

func (e *ExecutorStub) Run(name string, arg ...string) error {
	call := strings.Join(append([]string{name}, arg...), " ")
	e.calls = append(e.calls, call)
	e.ran = append(e.ran, call)
	if e.failOn != "" && strings.HasSuffix(call, e.failOn) {
		return errors.New("exit status 1")
	}
	if name != "apt-get" {
		return nil
	}
	sources, err := os.ReadFile(filepath.Join(e.root, "etc/apt/sources.list"))
	if err != nil {
		return err
	}
	last := arg[len(arg)-1]
	if last == "debian-archive-keyring" {
		e.keyringFrom = append(e.keyringFrom, suiteOf(string(sources)))
	}
	if last == "update" && e.unavailable != "" && strings.Contains(string(sources), e.unavailable) {
		return errors.New("404 " + e.unavailable)
	}
	if last == "full-upgrade" && !e.stuck {
		return writeRelease(e.root, suiteOf(string(sources)))
	}
	return nil
}

func (e *ExecutorStub) Output(name string, arg ...string) ([]byte, error) {
	e.calls = append(e.calls, strings.Join(append([]string{name}, arg...), " "))
	if name == "dpkg-query" {
		var lines []string
		for _, pkg := range e.installed {
			lines = append(lines, "ii  "+pkg)
		}
		lines = append(lines, "rc  openssh-sftp-server")
		lines = append(lines, e.states...)
		return []byte(strings.Join(lines, "\n") + "\n"), nil
	}
	if name == "apt-get" && arg[0] == "check" {
		if e.unmet != "" {
			return []byte(e.unmet), errors.New("exit status 100")
		}
		return []byte("Reading package lists...\n"), nil
	}
	if name == "apt-get" && arg[0] == "-s" {
		var lines []string
		for _, pkg := range append(append([]string{}, e.pulled...), arg[4:]...) {
			lines = append(lines, "Inst "+pkg+" [1.0] (2.0 Debian:12/stable [amd64])")
		}
		return []byte(strings.Join(lines, "\n") + "\n"), nil
	}
	if name == "apt-mark" && arg[0] == "showhold" {
		return []byte(strings.Join(e.held, "\n") + "\n"), nil
	}
	if name == "apt-mark" {
		return []byte(strings.Join(e.auto, "\n") + "\n"), nil
	}
	if name == "systemctl" {
		unit := arg[len(arg)-1]
		for _, loaded := range e.loaded {
			if loaded == unit {
				return []byte("loaded\n"), nil
			}
		}
		return []byte("not-found\n"), nil
	}
	sources, err := os.ReadFile(filepath.Join(e.root, "etc/apt/sources.list"))
	if err != nil {
		return nil, err
	}
	return []byte(" release v=1,o=Debian,a=stable,n=" + suiteOf(string(sources)) + ",l=Debian,c=main,b=amd64\n"), nil
}

func suiteOf(sources string) string {
	return strings.Fields(sources)[2]
}

func writeRelease(root string, codename string) error {
	return os.WriteFile(filepath.Join(root, "etc/os-release"), []byte("ID=debian\nVERSION_CODENAME="+codename+"\n"), 0644)
}
