package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type ExecutorStub struct {
	root         string
	calls        []string
	loaded       []string
	unavailable  string
	stuck        bool
	failOn       string
	installed    []string
	states       []string
	held         []string
	unmet        string
	pulled       []string
	auto         []string
	ran          []string
	keyringFrom  []string
	downloadIn   string
	downloadFrom string
	versions     map[string]string
	candidates   map[string]string
	releaseOf    map[string]string
	unpublished  []string
	depends      map[string]string
	verify       map[string]string
}

func (e *ExecutorStub) Run(name string, arg ...string) error {
	return e.RunIn("", name, arg...)
}

func (e *ExecutorStub) RunIn(dir string, name string, arg ...string) error {
	call := strings.Join(append([]string{name}, arg...), " ")
	e.calls = append(e.calls, call)
	e.ran = append(e.ran, call)
	if e.failOn != "" && strings.HasSuffix(call, e.failOn) {
		return errors.New("exit status 1")
	}
	if call == "dpkg --configure -a" && e.reinstRequired() {
		return errors.New("exit status 1")
	}
	if name == "dpkg" && arg[0] == "--unpack" {
		e.unpack(arg[1:])
		return nil
	}
	if name != "apt-get" {
		return nil
	}
	sources, err := os.ReadFile(filepath.Join(e.root, "etc/apt/sources.list"))
	if err != nil {
		return err
	}
	for i, value := range arg {
		if value == "download" {
			for _, target := range arg[i+1:] {
				name, _, _ := strings.Cut(target, "=")
				release, found := e.releaseOf[name]
				if found && release != suiteOf(string(sources)) || slices.Contains(e.unpublished, target) {
					return errors.New("exit status 100: Can't find a source to download version of '" + name + "'")
				}
			}
			e.downloadIn = dir
			e.downloadFrom = string(sources)
			return download(dir, arg[i+1:])
		}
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
	if name == "dpkg-query" && arg[1] == versionFormat {
		return []byte(e.version(arg[2]) + "\n"), nil
	}
	if name == "dpkg" && arg[0] == "--verify" {
		return []byte(e.verify[arg[1]]), nil
	}
	if name == "dpkg-deb" {
		pkg, _, _ := strings.Cut(filepath.Base(arg[1]), "_")
		return []byte(e.depends[pkg] + "\n"), nil
	}
	if name == "apt-cache" && arg[0] == "show" {
		pkg := arg[len(arg)-1]
		version, found := e.candidates[pkg]
		if !found {
			version = e.version(pkg)
		}
		return []byte("Package: " + pkg + "\nVersion: " + version + "\n"), nil
	}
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

func (e *ExecutorStub) version(name string) string {
	version, found := e.versions[name]
	if !found {
		return "1.0"
	}
	return version
}

func (e *ExecutorStub) reinstRequired() bool {
	for _, state := range e.states {
		fields := strings.Fields(state)
		if len(fields[0]) == 3 && fields[0][2] == 'R' {
			return true
		}
	}
	return false
}

func (e *ExecutorStub) unpack(debs []string) {
	unpacked := map[string]bool{}
	for _, deb := range debs {
		name, _, _ := strings.Cut(deb, "_")
		unpacked[name] = true
	}
	var states []string
	for _, state := range e.states {
		if !unpacked[strings.Fields(state)[1]] {
			states = append(states, state)
		}
	}
	e.states = states
}

func download(dir string, names []string) error {
	for _, target := range names {
		name, _, _ := strings.Cut(target, "=")
		err := os.WriteFile(filepath.Join(dir, name+"_1.0_all.deb"), nil, 0644)
		if err != nil {
			return err
		}
	}
	return nil
}

func suiteOf(sources string) string {
	return strings.Fields(sources)[2]
}

func writeRelease(root string, codename string) error {
	return os.WriteFile(filepath.Join(root, "etc/os-release"), []byte("ID=debian\nVERSION_CODENAME="+codename+"\n"), 0644)
}
