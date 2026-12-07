package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
)

const (
	policy = "#!/bin/sh\ncase \"$1\" in\n  ssh|ssh.service) exit 0 ;;\nesac\nexit 101\n"
)

var sshPackages = []string{"openssh-server", "openssh-client", "openssh-sftp-server"}

var aptUnits = []string{"apt-daily.timer", "apt-daily-upgrade.timer", "apt-daily.service", "apt-daily-upgrade.service", "unattended-upgrades.service"}

var aptOptions = []string{
	"-y",
	"-o", "Dpkg::Options::=--force-confdef",
	"-o", "Dpkg::Options::=--force-confold",
	"-o", "Acquire::Check-Valid-Until=false",
	"-o", "Acquire::Retries=5",
}

type Upgrade struct {
	root     string
	workDir  string
	marker   string
	target   string
	release  *OsRelease
	executor Executor
	logger   *log.Logger
}

func NewUpgrade(root string, marker string, target string, executor Executor, logger *log.Logger) *Upgrade {
	return &Upgrade{
		root:     root,
		workDir:  filepath.Dir(marker),
		marker:   marker,
		target:   target,
		release:  NewOsRelease(filepath.Join(root, "etc/os-release")),
		executor: executor,
		logger:   logger,
	}
}

func (u *Upgrade) Run() (err error) {
	from, err := u.release.Codename()
	if err != nil {
		return err
	}
	path, err := PathTo(from, u.target)
	if err != nil {
		return err
	}
	err = os.MkdirAll(u.workDir, 0700)
	if err != nil {
		return err
	}
	err = u.installPolicy()
	if err != nil {
		return err
	}
	defer func() {
		err = errors.Join(err, u.restorePolicy())
	}()
	err = u.disableExtraSources()
	if err != nil {
		return err
	}
	err = u.stopAptUnits()
	if err != nil {
		return err
	}
	err = u.executor.Run("dpkg", "--configure", "-a")
	if err != nil {
		return err
	}
	for _, suite := range path {
		err = u.hop(from, suite)
		if err != nil {
			return err
		}
		from = suite.Codename
	}
	return os.WriteFile(u.marker, nil, 0600)
}

func (u *Upgrade) hop(from string, suite Suite) error {
	u.logger.Printf("=== %s -> %s", from, suite.Codename)
	err := u.download(suite.Codename, suite.Sources)
	if err != nil {
		if len(suite.Archive) == 0 {
			return fmt.Errorf("unable to download %s: %w", suite.Codename, err)
		}
		u.logger.Printf("unable to download %s (%v), trying the archive", suite.Codename, err)
		err = u.download(suite.Codename, suite.Archive)
		if err != nil {
			return fmt.Errorf("unable to download %s from the archive: %w", suite.Codename, err)
		}
	}
	err = u.upgradeSsh()
	if err != nil {
		return err
	}
	err = u.apt("upgrade", "--without-new-pkgs")
	if err != nil {
		return err
	}
	err = u.apt("full-upgrade")
	if err != nil {
		return err
	}
	codename, err := u.release.Codename()
	if err != nil {
		return err
	}
	if codename != suite.Codename {
		return fmt.Errorf("still on %s after upgrading to %s", codename, suite.Codename)
	}
	u.logger.Printf("=== now %s", codename)
	return nil
}

func (u *Upgrade) download(codename string, sources []string) error {
	err := os.WriteFile(filepath.Join(u.root, "etc/apt/sources.list"), []byte(strings.Join(sources, "\n")+"\n"), 0644)
	if err != nil {
		return err
	}
	err = u.apt("clean")
	if err != nil {
		return err
	}
	err = removeContents(filepath.Join(u.root, "var/lib/apt/lists"))
	if err != nil {
		return err
	}
	err = u.apt("update")
	if err != nil {
		return err
	}
	policy, err := u.executor.Output("apt-cache", "policy")
	if err != nil {
		return err
	}
	if !strings.Contains(string(policy), "n="+codename+",") {
		return fmt.Errorf("apt has no %s packages", codename)
	}
	return u.apt("full-upgrade", "--download-only")
}

func (u *Upgrade) upgradeSsh() error {
	packages, err := u.executor.Output("dpkg-query", "-W", "-f=${db:Status-Abbrev} ${Package}\n")
	if err != nil {
		return err
	}
	present := map[string]bool{}
	for _, line := range strings.Split(string(packages), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[0] == "ii" {
			present[fields[1]] = true
		}
	}
	var installed []string
	for _, name := range sshPackages {
		if present[name] {
			installed = append(installed, name)
		}
	}
	if len(installed) == 0 {
		return nil
	}
	err = u.upgradeSshDependencies(installed, present)
	if err != nil {
		return err
	}
	u.logger.Printf("upgrading %s on its own", strings.Join(installed, " "))
	return u.apt(append([]string{"install", "--only-upgrade", "--no-remove"}, installed...)...)
}

func (u *Upgrade) upgradeSshDependencies(installed []string, present map[string]bool) error {
	simulation, err := u.executor.Output("apt-get", append([]string{"-s", "install", "--only-upgrade", "--no-remove"}, installed...)...)
	if err != nil {
		return err
	}
	ssh := map[string]bool{}
	for _, name := range sshPackages {
		ssh[name] = true
	}
	var dependencies []string
	for _, line := range strings.Split(string(simulation), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == "Inst" && !ssh[fields[1]] {
			dependencies = append(dependencies, fields[1])
		}
	}
	if len(dependencies) == 0 {
		return nil
	}
	marked, err := u.executor.Output("apt-mark", "showauto")
	if err != nil {
		return err
	}
	auto := map[string]bool{}
	for _, name := range strings.Fields(string(marked)) {
		auto[name] = true
	}
	u.logger.Printf("upgrading ssh dependencies %s first", strings.Join(dependencies, " "))
	err = u.apt(append([]string{"install", "--no-remove"}, dependencies...)...)
	if err != nil {
		return err
	}
	var restore []string
	for _, name := range dependencies {
		if auto[name] || !present[name] {
			restore = append(restore, name)
		}
	}
	if len(restore) == 0 {
		return nil
	}
	return u.executor.Run("apt-mark", append([]string{"auto"}, restore...)...)
}

func (u *Upgrade) apt(arg ...string) error {
	return u.executor.Run("apt-get", append(append([]string{}, aptOptions...), arg...)...)
}

func (u *Upgrade) installPolicy() error {
	installed := u.policyPath()
	saved := filepath.Join(u.workDir, "policy-rc.d")
	_, err := os.Lstat(saved)
	if errors.Is(err, os.ErrNotExist) {
		_, err = os.Lstat(installed)
		if err == nil {
			err = move(installed, saved)
			if err != nil {
				return err
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	} else if err != nil {
		return err
	}
	return os.WriteFile(installed, []byte(policy), 0755)
}

func (u *Upgrade) restorePolicy() error {
	installed := u.policyPath()
	err := os.Remove(installed)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	saved := filepath.Join(u.workDir, "policy-rc.d")
	_, err = os.Lstat(saved)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return move(saved, installed)
}

func (u *Upgrade) policyPath() string {
	return filepath.Join(u.root, "usr/sbin/policy-rc.d")
}

func (u *Upgrade) disableExtraSources() error {
	dir := filepath.Join(u.root, "etc/apt/sources.list.d")
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if len(entries) == 0 {
		return nil
	}
	codename, err := u.release.Codename()
	if err != nil {
		return err
	}
	disabled := filepath.Join(u.workDir, "sources.list.d."+codename)
	err = os.MkdirAll(disabled, 0700)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		u.logger.Printf("disabling apt source %s, kept in %s", entry.Name(), disabled)
		err = move(filepath.Join(dir, entry.Name()), filepath.Join(disabled, entry.Name()))
		if err != nil {
			return err
		}
	}
	return nil
}

func (u *Upgrade) stopAptUnits() error {
	for _, unit := range aptUnits {
		state, err := u.executor.Output("systemctl", "show", "--property=LoadState", "--value", unit)
		if err != nil {
			return err
		}
		if strings.TrimSpace(string(state)) != "loaded" {
			continue
		}
		err = u.executor.Run("systemctl", "stop", unit)
		if err != nil {
			return err
		}
	}
	return nil
}

func removeContents(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	for _, entry := range entries {
		err = os.RemoveAll(filepath.Join(dir, entry.Name()))
		if err != nil {
			return err
		}
	}
	return nil
}
