package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	policy = "#!/bin/sh\ncase \"$1\" in\n  ssh|ssh.service) exit 0 ;;\nesac\nexit 101\n"
)

var sshPackages = []string{"openssh-server", "openssh-client", "openssh-sftp-server"}

var aptUnits = []string{"apt-daily.timer", "apt-daily-upgrade.timer", "apt-daily.service", "apt-daily-upgrade.service", "unattended-upgrades.service"}

const statusFormat = "-f=${db:Status-Abbrev} ${Package}\n"

const versionFormat = "-f=${Version}\n"

const presentFormat = "-f=${db:Status-Abbrev} ${Package} ${Version} ${Provides}\n"

const presentStates = "iUFWt"

var brokenStates = map[byte]string{
	'H': "half-installed",
	'U': "unpacked",
	'F': "half-configured",
	'W': "triggers-awaiting",
	't': "triggers-pending",
}

var aptOptions = []string{
	"-y",
	"-o", "Dpkg::Options::=--force-confdef",
	"-o", "Dpkg::Options::=--force-confold",
	"-o", "Acquire::Check-Valid-Until=false",
	"-o", "Acquire::Retries=5",
}

type Upgrade struct {
	root       string
	workDir    string
	marker     string
	target     string
	release    *OsRelease
	executor   Executor
	logger     *log.Logger
	original   []byte
	settled    []string
	installing bool
	disabled   []string
	stopped    []string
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
	u.original, err = os.ReadFile(u.sourcesPath())
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	err = u.installPolicy()
	if err != nil {
		return err
	}
	defer func() {
		err = errors.Join(err, u.restorePolicy())
	}()
	defer func() {
		if err != nil {
			err = errors.Join(err, u.restoreAfterFailure())
		}
	}()
	err = u.disableExtraSources()
	if err != nil {
		return err
	}
	err = u.stopAptUnits()
	if err != nil {
		return err
	}
	err = u.configure(from, path[0])
	if err != nil {
		return err
	}
	err = u.checkHolds()
	if err != nil {
		return err
	}
	err = u.checkDependencies()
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
	current, found := ReleaseSuite(from)
	if !found {
		return fmt.Errorf("no sources for %s", from)
	}
	lines, err := u.useSuite(current)
	if err != nil {
		return err
	}
	u.settled = lines
	err = u.apt("install", "--only-upgrade", "debian-archive-keyring")
	if err != nil {
		return err
	}
	lines, err = u.useSuite(suite)
	if err != nil {
		return err
	}
	err = u.apt("full-upgrade", "--download-only")
	if err != nil {
		return fmt.Errorf("unable to download %s: %w", suite.Codename, err)
	}
	u.settled = lines
	u.installing = true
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

func (u *Upgrade) useSuite(suite Suite) ([]string, error) {
	err := u.lists(suite.Codename, suite.Sources)
	if err == nil {
		return suite.Sources, nil
	}
	if len(suite.Archive) == 0 {
		return nil, fmt.Errorf("unable to download %s: %w", suite.Codename, err)
	}
	u.logger.Printf("unable to download %s (%v), trying the archive", suite.Codename, err)
	err = u.lists(suite.Codename, suite.Archive)
	if err != nil {
		return nil, fmt.Errorf("unable to download %s from the archive: %w", suite.Codename, err)
	}
	return suite.Archive, nil
}

func (u *Upgrade) lists(codename string, sources []string) error {
	err := os.WriteFile(u.sourcesPath(), []byte(strings.Join(sources, "\n")+"\n"), 0644)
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
	policy, err := u.output("apt-cache", "policy")
	if err != nil {
		return err
	}
	if !strings.Contains(string(policy), "n="+codename+",") {
		return fmt.Errorf("apt has no %s packages", codename)
	}
	return nil
}

func (u *Upgrade) restoreAfterFailure() error {
	var errs []error
	if u.settled != nil {
		errs = append(errs, os.WriteFile(u.sourcesPath(), []byte(strings.Join(u.settled, "\n")+"\n"), 0644))
	} else if u.original != nil {
		errs = append(errs, os.WriteFile(u.sourcesPath(), u.original, 0644))
	}
	if !u.installing {
		errs = append(errs, u.enableExtraSources())
	}
	for _, unit := range u.stopped {
		errs = append(errs, u.run("systemctl", "start", unit))
	}
	return errors.Join(errs...)
}

func (u *Upgrade) sourcesPath() string {
	return filepath.Join(u.root, "etc/apt/sources.list")
}

func (u *Upgrade) configure(from string, next Suite) error {
	err := u.run("dpkg", "--configure", "-a")
	broken, queryErr := u.brokenPackages()
	if queryErr != nil {
		return errors.Join(err, queryErr)
	}
	var reinstall []string
	for _, pkg := range broken {
		if pkg.Reinstall {
			reinstall = append(reinstall, pkg.Name)
		}
	}
	if len(reinstall) == 0 {
		return brokenError(err, broken)
	}
	u.logger.Printf("reinstalling %s", strings.Join(reinstall, " "))
	reinstallErr := u.reinstall(from, next, reinstall)
	if reinstallErr != nil {
		return fmt.Errorf("reinstall failed: %w; %w", reinstallErr, brokenError(err, broken))
	}
	err = u.run("dpkg", "--configure", "-a")
	if err == nil {
		return nil
	}
	broken, queryErr = u.brokenPackages()
	if queryErr != nil {
		return errors.Join(err, queryErr)
	}
	return brokenError(err, broken)
}

func (u *Upgrade) reinstall(from string, next Suite, names []string) error {
	current, found := ReleaseSuite(from)
	if !found {
		return fmt.Errorf("no sources for %s", from)
	}
	var packages []string
	for _, name := range names {
		version, err := u.recordedVersion(name)
		if err != nil {
			return err
		}
		if version == "" {
			packages = append(packages, name)
		} else {
			packages = append(packages, name+"="+version)
		}
	}
	dir, err := u.emptyDir("reinstall")
	if err != nil {
		return err
	}
	_, err = u.useSuite(current)
	if err != nil {
		return err
	}
	missing, err := u.downloadEach(dir, packages)
	if len(missing) > 0 {
		u.logger.Printf("%s not in %s, trying %s", strings.Join(missing, " "), current.Codename, next.Codename)
		err = u.refreshKeyring()
		if err != nil {
			return err
		}
		_, err = u.useSuite(next)
		if err != nil {
			return err
		}
		missing, err = u.downloadEach(dir, missing)
		if len(missing) > 0 {
			missing, err = u.downloadNewer(dir, next.Codename, missing, err)
			if len(missing) > 0 {
				return err
			}
		}
	}
	debs, err := debsIn(dir)
	if err != nil {
		return err
	}
	err = u.unpackMissingDependencies(dir, debs)
	if err != nil {
		return err
	}
	err = u.runIn(dir, "dpkg", append([]string{"--unpack"}, debs...)...)
	if err != nil {
		return err
	}
	err = u.apt("install", "-f", "--no-remove")
	if err != nil {
		return err
	}
	return os.RemoveAll(dir)
}

func (u *Upgrade) unpackMissingDependencies(dir string, debs []string) error {
	installed, provided, err := u.presentPackages()
	if err != nil {
		return err
	}
	var missing []string
	var dependencies []string
	for _, deb := range debs {
		depends, err := u.output("dpkg-deb", "-f", filepath.Join(dir, deb), "Depends")
		if err != nil {
			return err
		}
		for _, name := range missingDependencies(string(depends), installed, provided) {
			if !slices.Contains(missing, name) {
				missing = append(missing, name)
			}
		}
		for _, name := range installedDependencies(string(depends), installed) {
			if !slices.Contains(dependencies, name) {
				dependencies = append(dependencies, name)
			}
		}
	}
	var damaged []string
	for _, name := range dependencies {
		if slices.Contains(missing, name) {
			continue
		}
		broken, err := u.damaged(name)
		if err != nil {
			return err
		}
		if broken {
			u.logger.Printf("%s is installed but its files are damaged", name)
			damaged = append(damaged, name)
		}
	}
	if len(missing) == 0 && len(damaged) == 0 {
		return nil
	}
	unpackDir, err := u.emptyDir("dependencies")
	if err != nil {
		return err
	}
	failed, err := u.downloadEach(unpackDir, missing)
	if len(failed) > 0 {
		return err
	}
	unavailable, err := u.downloadEach(unpackDir, damaged)
	if len(unavailable) > 0 {
		u.logger.Printf("leaving damaged %s to the upgrade, their installed versions cannot be downloaded: %v", strings.Join(unavailable, " "), err)
	}
	unpacking := append(missing, slices.DeleteFunc(damaged, func(name string) bool { return slices.Contains(unavailable, name) })...)
	if len(unpacking) == 0 {
		return os.RemoveAll(unpackDir)
	}
	u.logger.Printf("unpacking missing dependencies %s", strings.Join(unpacking, " "))
	dependencyDebs, err := debsIn(unpackDir)
	if err != nil {
		return err
	}
	err = u.runIn(unpackDir, "dpkg", append([]string{"--unpack"}, dependencyDebs...)...)
	if err != nil {
		return err
	}
	return os.RemoveAll(unpackDir)
}

func (u *Upgrade) damaged(name string) (bool, error) {
	output, err := u.output("dpkg", "--verify", name)
	if err != nil {
		return false, err
	}
	for _, line := range strings.Split(string(output), "\n") {
		if strings.TrimSpace(line) == "" || len(line) > 10 && line[10] == 'c' {
			continue
		}
		return true, nil
	}
	return false, nil
}

func (u *Upgrade) presentPackages() (map[string]string, map[string]string, error) {
	output, err := u.output("dpkg-query", "-W", presentFormat)
	if err != nil {
		return nil, nil, err
	}
	installed := map[string]string{}
	provided := map[string]string{}
	for _, line := range strings.Split(string(output), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 || len(fields[0]) < 2 || !strings.ContainsRune(presentStates, rune(fields[0][1])) {
			continue
		}
		installed[fields[1]] = fields[2]
		for _, provides := range strings.Split(strings.Join(fields[3:], " "), ",") {
			name, operator, version := parseRelation(provides)
			if name != "" && (operator == "" || operator == "=") {
				provided[name] = version
			}
		}
	}
	return installed, provided, nil
}

func installedDependencies(depends string, installed map[string]string) []string {
	var names []string
	for _, clause := range strings.Split(depends, ",") {
		for _, alternative := range strings.Split(clause, "|") {
			name, _, _ := parseRelation(alternative)
			_, found := installed[name]
			if found && !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
	}
	return names
}

func missingDependencies(depends string, installed map[string]string, provided map[string]string) []string {
	var missing []string
	for _, clause := range strings.Split(depends, ",") {
		first := ""
		satisfied := false
		for _, alternative := range strings.Split(clause, "|") {
			name, operator, required := parseRelation(alternative)
			if name == "" {
				continue
			}
			if first == "" {
				first = name
			}
			version, found := installed[name]
			if !found {
				version, found = provided[name]
			}
			if found && (operator == "" || version != "" && satisfiesVersion(version, operator, required)) {
				satisfied = true
			}
		}
		if first != "" && !satisfied {
			missing = append(missing, first)
		}
	}
	return missing
}

func parseRelation(relation string) (string, string, string) {
	name, constraint, _ := strings.Cut(relation, "(")
	name, _, _ = strings.Cut(strings.TrimSpace(name), ":")
	constraint = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(constraint), ")"))
	version := strings.TrimLeft(constraint, "<>=")
	operator := constraint[:len(constraint)-len(version)]
	return name, operator, strings.TrimSpace(version)
}

func (u *Upgrade) recordedVersion(name string) (string, error) {
	output, err := u.output("dpkg-query", "-W", versionFormat, name)
	if err != nil {
		return "", err
	}
	version, _, _ := strings.Cut(string(output), "\n")
	return strings.TrimSpace(version), nil
}

func (u *Upgrade) candidateVersion(name string) (string, error) {
	output, err := u.output("apt-cache", "show", "--no-all-versions", name)
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(output), "\n") {
		version, found := strings.CutPrefix(line, "Version: ")
		if found {
			return strings.TrimSpace(version), nil
		}
	}
	return "", fmt.Errorf("apt has no candidate for %s", name)
}

func (u *Upgrade) downloadEach(dir string, packages []string) ([]string, error) {
	var missing []string
	var errs []error
	for _, pkg := range packages {
		err := u.aptIn(dir, "download", pkg)
		if err != nil {
			missing = append(missing, pkg)
			errs = append(errs, err)
		}
	}
	return missing, errors.Join(errs...)
}

func (u *Upgrade) downloadNewer(dir string, codename string, packages []string, notFound error) ([]string, error) {
	var newer []string
	for _, pkg := range packages {
		name, recorded, _ := strings.Cut(pkg, "=")
		candidate, err := u.candidateVersion(name)
		if err != nil {
			return packages, err
		}
		if candidate == recorded {
			return packages, notFound
		}
		u.logger.Printf("%s not in %s, reinstalling its newer version %s", pkg, codename, candidate)
		newer = append(newer, name+"="+candidate)
	}
	return u.downloadEach(dir, newer)
}

func (u *Upgrade) refreshKeyring() error {
	installed, err := u.recordedVersion("debian-archive-keyring")
	if err != nil {
		return err
	}
	candidate, err := u.candidateVersion("debian-archive-keyring")
	if err != nil {
		return err
	}
	if candidate == installed {
		u.logger.Printf("debian-archive-keyring %s is already the newest version", installed)
		return nil
	}
	dir, err := u.emptyDir("keyring")
	if err != nil {
		return err
	}
	err = u.aptIn(dir, "download", "debian-archive-keyring="+candidate)
	if err != nil {
		return err
	}
	debs, err := debsIn(dir)
	if err != nil {
		return err
	}
	err = u.runIn(dir, "dpkg", append([]string{"--install"}, debs...)...)
	if err != nil {
		return err
	}
	return os.RemoveAll(dir)
}

func (u *Upgrade) emptyDir(name string) (string, error) {
	dir := filepath.Join(u.workDir, name)
	err := os.RemoveAll(dir)
	if err != nil {
		return "", err
	}
	return dir, os.MkdirAll(dir, 0700)
}

func debsIn(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var debs []string
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".deb") {
			debs = append(debs, entry.Name())
		}
	}
	return debs, nil
}

func brokenError(err error, broken []BrokenPackage) error {
	if len(broken) == 0 {
		return err
	}
	var described []string
	for _, pkg := range broken {
		described = append(described, pkg.String())
	}
	if err == nil {
		return fmt.Errorf("broken packages: %s", strings.Join(described, ", "))
	}
	return fmt.Errorf("%w; broken packages: %s", err, strings.Join(described, ", "))
}

func (u *Upgrade) brokenPackages() ([]BrokenPackage, error) {
	packages, err := u.output("dpkg-query", "-W", statusFormat)
	if err != nil {
		return nil, err
	}
	var broken []BrokenPackage
	for _, line := range strings.Split(string(packages), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 || len(fields[0]) < 2 {
			continue
		}
		if len(fields[0]) == 3 && fields[0][2] == 'R' {
			broken = append(broken, BrokenPackage{Name: fields[1], State: "reinst-required", Reinstall: true})
			continue
		}
		state, found := brokenStates[fields[0][1]]
		if found {
			broken = append(broken, BrokenPackage{Name: fields[1], State: state, Reinstall: fields[0][1] == 'H'})
		}
	}
	return broken, nil
}

func (u *Upgrade) checkHolds() error {
	held, err := u.output("apt-mark", "showhold")
	if err != nil {
		return err
	}
	names := strings.Fields(string(held))
	if len(names) > 0 {
		return fmt.Errorf("held packages: %s", strings.Join(names, " "))
	}
	return nil
}

func (u *Upgrade) checkDependencies() error {
	report, err := u.output("apt-get", "check")
	if err == nil {
		return nil
	}
	var unmet []string
	for _, line := range strings.Split(string(report), "\n") {
		name, _, found := strings.Cut(line, " : ")
		name = strings.TrimSpace(name)
		if found && name != "" && !strings.Contains(name, " ") {
			unmet = append(unmet, name)
		}
	}
	if len(unmet) == 0 {
		return err
	}
	return fmt.Errorf("%w; unmet dependencies: %s", err, strings.Join(unmet, " "))
}

func (u *Upgrade) upgradeSsh() error {
	packages, err := u.output("dpkg-query", "-W", statusFormat)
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
	simulation, err := u.output("apt-get", append([]string{"-s", "install", "--only-upgrade", "--no-remove"}, installed...)...)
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
	marked, err := u.output("apt-mark", "showauto")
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
	return u.run("apt-mark", append([]string{"auto"}, restore...)...)
}

func (u *Upgrade) apt(arg ...string) error {
	return commandError(u.executor.Run("apt-get", append(append([]string{}, aptOptions...), arg...)...), "apt-get", arg...)
}

func (u *Upgrade) aptIn(dir string, arg ...string) error {
	return commandError(u.executor.RunIn(dir, "apt-get", append(append([]string{}, aptOptions...), arg...)...), "apt-get", arg...)
}

func (u *Upgrade) run(name string, arg ...string) error {
	return commandError(u.executor.Run(name, arg...), name, arg...)
}

func (u *Upgrade) runIn(dir string, name string, arg ...string) error {
	return commandError(u.executor.RunIn(dir, name, arg...), name, arg...)
}

func (u *Upgrade) output(name string, arg ...string) ([]byte, error) {
	out, err := u.executor.Output(name, arg...)
	return out, commandError(err, name, arg...)
}

func commandError(err error, name string, arg ...string) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s: %w", strings.Join(append([]string{name}, arg...), " "), err)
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
		u.disabled = append(u.disabled, filepath.Join(disabled, entry.Name()))
	}
	return nil
}

func (u *Upgrade) enableExtraSources() error {
	dir := filepath.Join(u.root, "etc/apt/sources.list.d")
	for _, path := range u.disabled {
		err := move(path, filepath.Join(dir, filepath.Base(path)))
		if err != nil {
			return err
		}
	}
	return nil
}

func (u *Upgrade) stopAptUnits() error {
	for _, unit := range aptUnits {
		state, err := u.output("systemctl", "show", "--property=LoadState", "--value", unit)
		if err != nil {
			return err
		}
		if strings.TrimSpace(string(state)) != "loaded" {
			continue
		}
		err = u.run("systemctl", "stop", unit)
		if err != nil {
			return err
		}
		if strings.HasSuffix(unit, ".timer") {
			u.stopped = append(u.stopped, unit)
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
