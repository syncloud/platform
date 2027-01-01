package main

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newUpgrade(t *testing.T, codename string) (*Upgrade, *ExecutorStub, string) {
	return newUpgradeTo(t, codename, "bookworm")
}

func newUpgradeTo(t *testing.T, codename string, target string) (*Upgrade, *ExecutorStub, string) {
	root := t.TempDir()
	for _, dir := range []string{"etc/apt/sources.list.d", "usr/sbin", "var/lib/apt/lists/partial"} {
		must(t, os.MkdirAll(filepath.Join(root, dir), 0755))
	}
	must(t, writeRelease(root, codename))
	must(t, os.WriteFile(filepath.Join(root, "etc/apt/sources.list"), []byte("deb http://deb.debian.org/debian "+codename+" main\n"), 0644))
	must(t, os.WriteFile(filepath.Join(root, "var/lib/apt/lists/old_Packages"), nil, 0644))
	executor := &ExecutorStub{root: root}
	marker := filepath.Join(root, "var/snap/platform/current/os-upgrade/reboot-pending")
	return NewUpgrade(root, marker, target, executor, log.New(io.Discard, "", 0)), executor, root
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	must(t, err)
	return string(content)
}

func exists(t *testing.T, path string) bool {
	t.Helper()
	_, err := os.Lstat(path)
	if err == nil {
		return true
	}
	if !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return false
}

func index(calls []string, suffix string) int {
	for i, call := range calls {
		if strings.HasSuffix(call, suffix) {
			return i
		}
	}
	return -1
}

func has(calls []string, part string) bool {
	for _, call := range calls {
		if strings.Contains(call, part) {
			return true
		}
	}
	return false
}

func count(calls []string, suffix string) int {
	n := 0
	for _, call := range calls {
		if strings.HasSuffix(call, suffix) {
			n++
		}
	}
	return n
}

func TestRun_BusterToBookworm(t *testing.T) {
	upgrade, executor, root := newUpgrade(t, "buster")
	must(t, upgrade.Run())
	codename, err := upgrade.release.Codename()
	must(t, err)
	if codename != "bookworm" {
		t.Fatalf("codename %s", codename)
	}
	if !exists(t, upgrade.marker) {
		t.Fatal("no reboot marker")
	}
	sources := read(t, filepath.Join(root, "etc/apt/sources.list"))
	if !strings.Contains(sources, "bookworm-security") || strings.Contains(sources, "bullseye") {
		t.Fatalf("sources %s", sources)
	}
	if exists(t, filepath.Join(root, "usr/sbin/policy-rc.d")) {
		t.Fatal("policy-rc.d left behind")
	}
	if exists(t, filepath.Join(root, "var/lib/apt/lists/old_Packages")) {
		t.Fatal("apt lists not cleared")
	}
	if count(executor.calls, " full-upgrade") != 2 || count(executor.calls, " full-upgrade --download-only") != 2 {
		t.Fatalf("calls %v", executor.calls)
	}
	configure := index(executor.calls, "dpkg --configure -a")
	if configure < 0 || configure > index(executor.calls, " update") {
		t.Fatalf("dpkg --configure -a must run before the first update: %v", executor.calls)
	}
	if has(executor.calls, " download ") || has(executor.calls, "dpkg --unpack") {
		t.Fatalf("reinstalled with nothing broken: %v", executor.calls)
	}
}

func TestRun_DownloadsBeforeInstalling(t *testing.T) {
	upgrade, executor, _ := newUpgrade(t, "bullseye")
	must(t, upgrade.Run())
	download := index(executor.calls, " full-upgrade --download-only")
	install := index(executor.calls, " upgrade --without-new-pkgs")
	if download < 0 || install < download {
		t.Fatalf("calls %v", executor.calls)
	}
	if count(executor.calls, " full-upgrade --download-only") != 1 {
		t.Fatalf("bullseye should take a single hop: %v", executor.calls)
	}
}

func TestRun_KeepsConfigFiles(t *testing.T) {
	upgrade, executor, _ := newUpgrade(t, "bullseye")
	must(t, upgrade.Run())
	for _, call := range executor.ran {
		if strings.HasPrefix(call, "apt-get ") && !strings.Contains(call, "-y -o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold") {
			t.Fatalf("apt-get without conffile options: %s", call)
		}
	}
}

func TestRun_FallsBackToArchive(t *testing.T) {
	upgrade, _, root := newUpgrade(t, "buster")
	upgrade.executor.(*ExecutorStub).unavailable = "deb.debian.org/debian bullseye"
	must(t, upgrade.Run())
	codename, err := upgrade.release.Codename()
	must(t, err)
	if codename != "bookworm" {
		t.Fatalf("codename %s", codename)
	}
	if !strings.Contains(read(t, filepath.Join(root, "etc/apt/sources.list")), "bookworm") {
		t.Fatal("not on bookworm sources")
	}
}

func TestRun_StopsWhenBookwormIsUnavailable(t *testing.T) {
	upgrade, executor, root := newUpgrade(t, "bullseye")
	executor.unavailable = "bookworm"
	err := upgrade.Run()
	if err == nil || !strings.Contains(err.Error(), "unable to download bookworm") {
		t.Fatalf("error %v", err)
	}
	if index(executor.calls, " upgrade --without-new-pkgs") >= 0 {
		t.Fatalf("installed without a complete download: %v", executor.calls)
	}
	if exists(t, upgrade.marker) || exists(t, filepath.Join(root, "usr/sbin/policy-rc.d")) {
		t.Fatal("marker or policy-rc.d left after failure")
	}
}

func TestRun_CleanFailureIsFatal(t *testing.T) {
	upgrade, executor, _ := newUpgrade(t, "bullseye")
	executor.failOn = " clean"
	if upgrade.Run() == nil {
		t.Fatal("expected failure")
	}
	if index(executor.calls, " update") >= 0 {
		t.Fatalf("continued after clean failed: %v", executor.calls)
	}
}

func TestRun_FailureNamesTheCommand(t *testing.T) {
	upgrade, executor, _ := newUpgrade(t, "bullseye")
	executor.failOn = "dpkg --configure -a"
	err := upgrade.Run()
	if err == nil || err.Error() != "dpkg --configure -a: exit status 1" {
		t.Fatalf("error %v", err)
	}
}

func TestRun_AptFailureNamesTheCommandWithoutOptions(t *testing.T) {
	upgrade, executor, _ := newUpgrade(t, "bullseye")
	executor.failOn = " full-upgrade --download-only"
	err := upgrade.Run()
	if err == nil || err.Error() != "unable to download bookworm: apt-get full-upgrade --download-only: exit status 1" {
		t.Fatalf("error %v", err)
	}
}

func TestRun_ConfigureFailureNamesBrokenPackages(t *testing.T) {
	upgrade, executor, _ := newUpgrade(t, "bullseye")
	executor.failOn = "dpkg --configure -a"
	executor.states = []string{"iF  nextcloud-client", "iU  libfoo1", "iW  baz", "it  qux"}
	err := upgrade.Run()
	expected := "dpkg --configure -a: exit status 1; broken packages: nextcloud-client (half-configured), libfoo1 (unpacked), baz (triggers-awaiting), qux (triggers-pending)"
	if err == nil || err.Error() != expected {
		t.Fatalf("error %v", err)
	}
	if has(executor.calls, " download ") {
		t.Fatalf("reinstalled packages dpkg can configure: %v", executor.calls)
	}
}

func TestRun_ReinstallsPackagesDpkgCannotConfigure(t *testing.T) {
	upgrade, executor, root := newUpgrade(t, "buster")
	executor.unavailable = "deb.debian.org/debian buster"
	executor.states = []string{"iUR openssh-server", "iF  libfoo1"}
	must(t, upgrade.Run())
	failed := index(executor.ran, "dpkg --configure -a")
	download := index(executor.ran, " download openssh-server=1.0")
	unpack := index(executor.ran, "dpkg --unpack openssh-server_1.0_all.deb")
	fix := index(executor.ran, " install -f --no-remove")
	configured := failed + 1 + index(executor.ran[failed+1:], "dpkg --configure -a")
	hop := index(executor.ran, " full-upgrade --download-only")
	if !(failed < download && download < unpack && unpack < fix && fix < configured && configured < hop) {
		t.Fatalf("calls %v", executor.ran)
	}
	if executor.downloadIn != filepath.Join(upgrade.workDir, "reinstall") || exists(t, executor.downloadIn) {
		t.Fatalf("downloaded in %s", executor.downloadIn)
	}
	if !strings.Contains(executor.downloadFrom, "deb http://archive.debian.org/debian-security buster/updates main") {
		t.Fatalf("downloaded from %q", executor.downloadFrom)
	}
	codename, err := upgrade.release.Codename()
	must(t, err)
	if codename != "bookworm" || !exists(t, upgrade.marker) {
		t.Fatalf("codename %s", codename)
	}
	if !strings.Contains(read(t, filepath.Join(root, "etc/apt/sources.list")), "bookworm-security") {
		t.Fatal("not on bookworm sources")
	}
}

func TestRun_ReinstallsTheRecordedVersionFromTheNextReleaseWhenOnlyItHasIt(t *testing.T) {
	upgrade, executor, root := newUpgrade(t, "buster")
	executor.states = []string{"iUR openssh-server"}
	executor.versions = map[string]string{"openssh-server": "1:8.4p1-5+deb11u3", "debian-archive-keyring": "2019.1"}
	executor.candidates = map[string]string{"debian-archive-keyring": "2019.1+deb10u2"}
	executor.releaseOf = map[string]string{"openssh-server": "bullseye"}
	must(t, upgrade.Run())
	first := index(executor.ran, " download openssh-server=1:8.4p1-5+deb11u3")
	second := first + 1 + index(executor.ran[first+1:], " download openssh-server=1:8.4p1-5+deb11u3")
	keyringDownload := index(executor.ran, " download debian-archive-keyring=2019.1+deb10u2")
	keyring := index(executor.ran, "dpkg --install debian-archive-keyring_1.0_all.deb")
	unpack := index(executor.ran, "dpkg --unpack openssh-server_1.0_all.deb")
	hop := index(executor.ran, " full-upgrade --download-only")
	if !(0 <= first && first < keyringDownload && keyringDownload < keyring && keyring < second && second < unpack && unpack < hop) {
		t.Fatalf("calls %v", executor.ran)
	}
	if !strings.Contains(executor.downloadFrom, " bullseye ") {
		t.Fatalf("downloaded from %q", executor.downloadFrom)
	}
	codename, err := upgrade.release.Codename()
	must(t, err)
	if codename != "bookworm" || exists(t, filepath.Join(upgrade.workDir, "keyring")) || exists(t, filepath.Join(upgrade.workDir, "reinstall")) {
		t.Fatalf("codename %s", codename)
	}
	if !strings.Contains(read(t, filepath.Join(root, "etc/apt/sources.list")), "bookworm-security") {
		t.Fatal("not on bookworm sources")
	}
}

func TestRun_ReinstallsFromTheNextReleaseWithAKeyringNewerThanTheCurrentRelease(t *testing.T) {
	upgrade, executor, _ := newUpgrade(t, "buster")
	executor.states = []string{"iUR openssh-server"}
	executor.versions = map[string]string{"openssh-server": "1:8.4p1-5+deb11u3", "debian-archive-keyring": "2021.1.1"}
	executor.releaseOf = map[string]string{"openssh-server": "bullseye", "debian-archive-keyring": "bullseye"}
	must(t, upgrade.Run())
	if has(executor.ran, " download debian-archive-keyring") || has(executor.ran, "dpkg --install") {
		t.Fatalf("calls %v", executor.ran)
	}
	second := index(executor.ran[index(executor.ran, " download openssh-server=1:8.4p1-5+deb11u3")+1:], " download openssh-server=1:8.4p1-5+deb11u3")
	if second < 0 || !strings.Contains(executor.downloadFrom, " bullseye ") {
		t.Fatalf("downloaded from %q, calls %v", executor.downloadFrom, executor.ran)
	}
	codename, err := upgrade.release.Codename()
	must(t, err)
	if codename != "bookworm" {
		t.Fatalf("codename %s", codename)
	}
}

func TestRun_ReinstallsTheNextReleasesNewerVersionWhenNoReleaseHasTheRecordedOne(t *testing.T) {
	upgrade, executor, _ := newUpgrade(t, "buster")
	executor.states = []string{"iUR openssh-server"}
	executor.versions = map[string]string{"openssh-server": "1:8.4p1-5+deb11u1", "debian-archive-keyring": "2021.1.1"}
	executor.candidates = map[string]string{"openssh-server": "1:8.4p1-5+deb11u3"}
	executor.unpublished = []string{"openssh-server=1:8.4p1-5+deb11u1"}
	must(t, upgrade.Run())
	if count(executor.ran, " download openssh-server=1:8.4p1-5+deb11u1") != 2 {
		t.Fatalf("calls %v", executor.ran)
	}
	newer := index(executor.ran, " download openssh-server=1:8.4p1-5+deb11u3")
	unpack := index(executor.ran, "dpkg --unpack openssh-server_1.0_all.deb")
	if newer < 0 || unpack < newer || !strings.Contains(executor.downloadFrom, " bullseye ") {
		t.Fatalf("downloaded from %q, calls %v", executor.downloadFrom, executor.ran)
	}
	codename, err := upgrade.release.Codename()
	must(t, err)
	if codename != "bookworm" {
		t.Fatalf("codename %s", codename)
	}
}

func TestRun_UnpacksMissingDependenciesBeforeTheReinstall(t *testing.T) {
	upgrade, executor, _ := newUpgrade(t, "buster")
	executor.states = []string{"iFR openssh-server"}
	executor.installed = []string{"adduser 3.118", "cdebconf 0.249", "libc6 2.28-10+deb10u3"}
	executor.versions = map[string]string{"openssh-server": "1:8.4p1-5+deb11u1", "debian-archive-keyring": "2021.1.1"}
	executor.candidates = map[string]string{"openssh-server": "1:8.4p1-5+deb11u3"}
	executor.unpublished = []string{"openssh-server=1:8.4p1-5+deb11u1"}
	executor.depends = map[string]string{"openssh-server": "adduser (>= 3.9), debconf (>= 0.5) | cdebconf, runit-helper (>= 2.10.0~), libc6:any (>= 2.26)"}
	must(t, upgrade.Run())
	download := index(executor.ran, " download runit-helper")
	dependency := index(executor.ran, "dpkg --unpack runit-helper_1.0_all.deb")
	unpack := index(executor.ran, "dpkg --unpack openssh-server_1.0_all.deb")
	if download < 0 || dependency < download || unpack < dependency {
		t.Fatalf("calls %v", executor.ran)
	}
	if has(executor.ran, " download adduser") || has(executor.ran, " download debconf") || has(executor.ran, " download libc6") {
		t.Fatalf("downloaded a dependency that is present: %v", executor.ran)
	}
	if !strings.Contains(executor.downloadFrom, " bullseye ") {
		t.Fatalf("dependency downloaded from %q", executor.downloadFrom)
	}
}

func TestRun_ProvidedDependencyIsPresent(t *testing.T) {
	upgrade, executor, _ := newUpgrade(t, "buster")
	executor.states = []string{"iUR libfoo1"}
	executor.installed = []string{"mawk 1.3.3-17 awk, mawk-awk (= 1.3)"}
	executor.depends = map[string]string{"libfoo1": "awk"}
	must(t, upgrade.Run())
	if has(executor.ran, " download awk") || has(executor.ran, "dpkg --unpack awk") {
		t.Fatalf("calls %v", executor.ran)
	}
	if index(executor.ran, "dpkg --unpack libfoo1_1.0_all.deb") < 0 {
		t.Fatalf("calls %v", executor.ran)
	}
}

func TestRun_ReinstallFailsWhenAMissingDependencyCannotBeDownloaded(t *testing.T) {
	upgrade, executor, _ := newUpgrade(t, "buster")
	executor.states = []string{"iUR libfoo1"}
	executor.depends = map[string]string{"libfoo1": "libbar2"}
	executor.failOn = " download libbar2"
	err := upgrade.Run()
	if err == nil || !strings.HasPrefix(err.Error(), "reinstall failed: apt-get download libbar2: exit status 1;") {
		t.Fatalf("error %v", err)
	}
	if has(executor.calls, "dpkg --unpack") {
		t.Fatalf("unpacked without its dependency: %v", executor.calls)
	}
}

func TestRun_UnpacksADependencyThatIsTooOld(t *testing.T) {
	upgrade, executor, _ := newUpgrade(t, "buster")
	executor.states = []string{"iFR openssh-server"}
	executor.installed = []string{"runit-helper 2.8.6"}
	executor.versions = map[string]string{"openssh-server": "1:8.4p1-5+deb11u1", "debian-archive-keyring": "2021.1.1"}
	executor.candidates = map[string]string{"openssh-server": "1:8.4p1-5+deb11u3"}
	executor.unpublished = []string{"openssh-server=1:8.4p1-5+deb11u1"}
	executor.depends = map[string]string{"openssh-server": "runit-helper (>= 2.10.0~)"}
	must(t, upgrade.Run())
	download := index(executor.ran, " download runit-helper")
	dependency := index(executor.ran, "dpkg --unpack runit-helper_1.0_all.deb")
	unpack := index(executor.ran, "dpkg --unpack openssh-server_1.0_all.deb")
	if download < 0 || dependency < download || unpack < dependency {
		t.Fatalf("calls %v", executor.ran)
	}
}

func TestRun_ReinstallsADependencyWithDamagedFiles(t *testing.T) {
	upgrade, executor, _ := newUpgrade(t, "buster")
	executor.states = []string{"iFR openssh-server"}
	executor.installed = []string{"runit-helper 2.10.3", "adduser 3.118"}
	executor.versions = map[string]string{"openssh-server": "1:8.4p1-5+deb11u1", "debian-archive-keyring": "2021.1.1"}
	executor.candidates = map[string]string{"openssh-server": "1:8.4p1-5+deb11u3"}
	executor.unpublished = []string{"openssh-server=1:8.4p1-5+deb11u1"}
	executor.depends = map[string]string{"openssh-server": "adduser (>= 3.9), runit-helper (>= 2.10.0~)"}
	executor.verify = map[string]string{
		"runit-helper": "??5??????   /lib/runit-helper/runit-helper\n",
		"adduser":      "??5?????? c /etc/adduser.conf\n",
	}
	must(t, upgrade.Run())
	download := index(executor.ran, " download runit-helper")
	dependency := index(executor.ran, "dpkg --unpack runit-helper_1.0_all.deb")
	unpack := index(executor.ran, "dpkg --unpack openssh-server_1.0_all.deb")
	if download < 0 || dependency < download || unpack < dependency {
		t.Fatalf("calls %v", executor.ran)
	}
	if has(executor.ran, " download adduser") {
		t.Fatalf("reinstalled a dependency whose only change is a conffile: %v", executor.ran)
	}
}

func TestRun_LeavesADamagedDependencyThatCannotBeDownloadedToTheUpgrade(t *testing.T) {
	upgrade, executor, _ := newUpgrade(t, "buster")
	executor.states = []string{"iFR openssh-server"}
	executor.installed = []string{"runit-helper 2.10.3", "libpam-modules 1.4.0-9+deb11u1+rpt2"}
	executor.versions = map[string]string{"openssh-server": "1:8.4p1-5+deb11u1", "debian-archive-keyring": "2021.1.1"}
	executor.candidates = map[string]string{"openssh-server": "1:8.4p1-5+deb11u3"}
	executor.unpublished = []string{"openssh-server=1:8.4p1-5+deb11u1", "libpam-modules"}
	executor.depends = map[string]string{"openssh-server": "libpam-modules (>= 0.72-9), runit-helper (>= 2.10.0~)"}
	executor.verify = map[string]string{
		"runit-helper":   "??5??????   /lib/runit-helper/runit-helper\n",
		"libpam-modules": "??5??????   /lib/aarch64-linux-gnu/security/pam_unix.so\n",
	}
	must(t, upgrade.Run())
	dependency := index(executor.ran, "dpkg --unpack runit-helper_1.0_all.deb")
	unpack := index(executor.ran, "dpkg --unpack openssh-server_1.0_all.deb")
	if dependency < 0 || unpack < dependency || has(executor.ran, "dpkg --unpack libpam-modules") {
		t.Fatalf("calls %v", executor.ran)
	}
}

func TestRun_NothingToUnpackWhenNoDamagedDependencyCanBeDownloaded(t *testing.T) {
	upgrade, executor, _ := newUpgrade(t, "buster")
	executor.states = []string{"iFR openssh-server"}
	executor.installed = []string{"libpam-modules 1.4.0-9+deb11u1+rpt2"}
	executor.versions = map[string]string{"openssh-server": "1:8.4p1-5+deb11u1", "debian-archive-keyring": "2021.1.1"}
	executor.candidates = map[string]string{"openssh-server": "1:8.4p1-5+deb11u3"}
	executor.unpublished = []string{"openssh-server=1:8.4p1-5+deb11u1", "libpam-modules"}
	executor.depends = map[string]string{"openssh-server": "libpam-modules (>= 0.72-9)"}
	executor.verify = map[string]string{"libpam-modules": "??5??????   /lib/aarch64-linux-gnu/security/pam_unix.so\n"}
	must(t, upgrade.Run())
	if has(executor.ran, "dpkg --unpack libpam-modules") || index(executor.ran, "dpkg --unpack openssh-server_1.0_all.deb") < 0 {
		t.Fatalf("calls %v", executor.ran)
	}
}

func TestRun_MissingDependencyThatCannotBeDownloadedStillFails(t *testing.T) {
	upgrade, executor, _ := newUpgrade(t, "buster")
	executor.states = []string{"iUR libfoo1"}
	executor.depends = map[string]string{"libfoo1": "libbar2"}
	executor.unpublished = []string{"libbar2"}
	err := upgrade.Run()
	if err == nil || !strings.Contains(err.Error(), "apt-get download libbar2") {
		t.Fatalf("error %v", err)
	}
}

func TestMissingDependencies_Versions(t *testing.T) {
	installed := map[string]string{"runit-helper": "2.8.6", "libc6": "2.28-10+deb10u3", "foo": "2.0", "bar": "1.0-1"}
	provided := map[string]string{"awk": ""}
	missing := missingDependencies("runit-helper (>= 2.10.0~), libc6 (>= 2.26), foo (<< 2.0), bar (= 1.0-1), awk (>= 1.3), baz (>>1.0)", installed, provided)
	if strings.Join(missing, " ") != "runit-helper foo awk baz" {
		t.Fatalf("missing %v", missing)
	}
	installed["runit-helper"] = "2.10.3"
	missing = missingDependencies("runit-helper (>= 2.10.0~)", installed, provided)
	if len(missing) != 0 {
		t.Fatalf("missing %v", missing)
	}
}

func TestMissingDependencies(t *testing.T) {
	installed := map[string]string{"libc6": "2.31-13", "cdebconf": "0.260"}
	missing := missingDependencies("libc6 (>= 2.26), debconf (>= 0.5) | cdebconf, runit-helper (>= 2.10.0~), libssl1.1:any (>= 1.1.1) | libssl3, \n", installed, map[string]string{})
	if strings.Join(missing, " ") != "runit-helper libssl1.1" {
		t.Fatalf("missing %v", missing)
	}
}

func TestRun_ReinstallsFromTheCurrentReleaseWhenItHasTheRecordedVersion(t *testing.T) {
	upgrade, executor, _ := newUpgrade(t, "buster")
	executor.states = []string{"iUR openssh-server"}
	executor.versions = map[string]string{"openssh-server": "1:7.9p1-10+deb10u4"}
	executor.releaseOf = map[string]string{"openssh-server": "buster"}
	must(t, upgrade.Run())
	if count(executor.ran, " download openssh-server=1:7.9p1-10+deb10u4") != 1 || has(executor.ran, "dpkg --install") {
		t.Fatalf("calls %v", executor.ran)
	}
	if !strings.Contains(executor.downloadFrom, " buster ") {
		t.Fatalf("downloaded from %q", executor.downloadFrom)
	}
}

func TestRun_ReinstallFailsWhenNoReleaseHasTheRecordedVersion(t *testing.T) {
	upgrade, executor, root := newUpgrade(t, "buster")
	executor.states = []string{"iUR openssh-server"}
	executor.versions = map[string]string{"openssh-server": "1:9.2p1-2"}
	executor.releaseOf = map[string]string{"openssh-server": "bookworm"}
	err := upgrade.Run()
	expected := "reinstall failed: apt-get download openssh-server=1:9.2p1-2: exit status 100: Can't find a source to download version of 'openssh-server'; dpkg --configure -a: exit status 1; broken packages: openssh-server (reinst-required)"
	if err == nil || err.Error() != expected {
		t.Fatalf("error %v", err)
	}
	if has(executor.calls, "dpkg --unpack") || has(executor.calls, " full-upgrade") {
		t.Fatalf("continued after the reinstall failed: %v", executor.calls)
	}
	if read(t, filepath.Join(root, "etc/apt/sources.list")) != "deb http://deb.debian.org/debian buster main\n" {
		t.Fatal("sources not restored")
	}
}

func TestRun_ReinstallsHalfInstalledPackages(t *testing.T) {
	upgrade, executor, _ := newUpgrade(t, "bullseye")
	executor.states = []string{"iH  libfoo1"}
	must(t, upgrade.Run())
	if index(executor.ran, " download libfoo1=1.0") < 0 || index(executor.ran, "dpkg --unpack libfoo1_1.0_all.deb") < 0 {
		t.Fatalf("calls %v", executor.ran)
	}
}

func TestRun_ReinstallFailureNamesBrokenPackages(t *testing.T) {
	upgrade, executor, root := newUpgrade(t, "buster")
	executor.states = []string{"iUR openssh-server", "iF  libfoo1"}
	executor.failOn = " download openssh-server=1.0"
	err := upgrade.Run()
	expected := "reinstall failed: apt-get download openssh-server=1.0: exit status 1; dpkg --configure -a: exit status 1; broken packages: openssh-server (reinst-required), libfoo1 (half-configured)"
	if err == nil || err.Error() != expected {
		t.Fatalf("error %v", err)
	}
	if has(executor.calls, "dpkg --unpack") || has(executor.calls, " full-upgrade") {
		t.Fatalf("continued after the reinstall failed: %v", executor.calls)
	}
	if read(t, filepath.Join(root, "etc/apt/sources.list")) != "deb http://deb.debian.org/debian buster main\n" {
		t.Fatal("sources not restored")
	}
}

func TestRun_ConfigureFailureAfterReinstallNamesBrokenPackages(t *testing.T) {
	upgrade, executor, _ := newUpgrade(t, "bullseye")
	executor.states = []string{"iH  libfoo1", "iF  libbar2"}
	executor.failOn = "dpkg --configure -a"
	err := upgrade.Run()
	if err == nil || err.Error() != "dpkg --configure -a: exit status 1; broken packages: libbar2 (half-configured)" {
		t.Fatalf("error %v", err)
	}
	if count(executor.ran, "dpkg --configure -a") != 2 {
		t.Fatalf("calls %v", executor.ran)
	}
}

func TestRun_StopsOnHeldPackages(t *testing.T) {
	upgrade, executor, root := newUpgrade(t, "bullseye")
	executor.held = []string{"libc6", "raspberrypi-kernel"}
	err := upgrade.Run()
	if err == nil || err.Error() != "held packages: libc6 raspberrypi-kernel" {
		t.Fatalf("error %v", err)
	}
	if index(executor.calls, " update") >= 0 {
		t.Fatalf("continued with held packages: %v", executor.calls)
	}
	if !strings.Contains(read(t, filepath.Join(root, "etc/apt/sources.list")), "bullseye") {
		t.Fatal("sources not restored")
	}
}

func TestRun_StopsOnUnmetDependencies(t *testing.T) {
	upgrade, executor, _ := newUpgrade(t, "bullseye")
	executor.unmet = "Reading package lists...\nYou might want to run 'apt --fix-broken install' to correct these.\nThe following packages have unmet dependencies:\n libfoo1 : Depends: libbar2 (>= 2.0) but 1.0 is installed\n            Depends: libbaz3 but it is not installed\n php-fpm:armhf : Depends: php7.3-fpm but it is not installed\n"
	err := upgrade.Run()
	if err == nil || err.Error() != "apt-get check: exit status 100; unmet dependencies: libfoo1 php-fpm:armhf" {
		t.Fatalf("error %v", err)
	}
	if index(executor.calls, " update") >= 0 {
		t.Fatalf("continued with unmet dependencies: %v", executor.calls)
	}
}

func TestRun_FailsWhenReleaseDoesNotChange(t *testing.T) {
	upgrade, executor, _ := newUpgrade(t, "buster")
	executor.stuck = true
	err := upgrade.Run()
	if err == nil || !strings.Contains(err.Error(), "still on buster") {
		t.Fatalf("error %v", err)
	}
	if exists(t, upgrade.marker) {
		t.Fatal("marker written")
	}
}

func TestRun_RefusesUnknownRelease(t *testing.T) {
	upgrade, executor, _ := newUpgrade(t, "stretch")
	err := upgrade.Run()
	if err == nil || !strings.Contains(err.Error(), "no upgrade path from stretch to bookworm") {
		t.Fatalf("error %v", err)
	}
	if len(executor.calls) != 0 {
		t.Fatalf("calls %v", executor.calls)
	}
}

func TestRun_StopsAtTarget(t *testing.T) {
	upgrade, executor, root := newUpgradeTo(t, "buster", "bullseye")
	must(t, upgrade.Run())
	codename, err := upgrade.release.Codename()
	must(t, err)
	if codename != "bullseye" {
		t.Fatalf("codename %s", codename)
	}
	if count(executor.calls, " full-upgrade --download-only") != 1 || !exists(t, upgrade.marker) {
		t.Fatalf("calls %v", executor.calls)
	}
	if strings.Contains(read(t, filepath.Join(root, "etc/apt/sources.list")), "bookworm") {
		t.Fatal("went past the target")
	}
}

func TestRun_RefusesTargetWithoutPath(t *testing.T) {
	upgrade, executor, root := newUpgradeTo(t, "buster", "trixie")
	err := upgrade.Run()
	if err == nil || !strings.Contains(err.Error(), "no upgrade path from buster to trixie") {
		t.Fatalf("error %v", err)
	}
	if len(executor.calls) != 0 || exists(t, filepath.Join(root, "usr/sbin/policy-rc.d")) || exists(t, upgrade.workDir) {
		t.Fatalf("touched the system: %v", executor.calls)
	}
}

func TestRun_RefusesOlderTarget(t *testing.T) {
	upgrade, executor, _ := newUpgradeTo(t, "bookworm", "bullseye")
	if upgrade.Run() == nil || len(executor.calls) != 0 {
		t.Fatalf("calls %v", executor.calls)
	}
}

func TestRun_AlreadyOnTarget(t *testing.T) {
	upgrade, executor, _ := newUpgrade(t, "bookworm")
	err := upgrade.Run()
	if err == nil || !strings.Contains(err.Error(), "already on bookworm") || len(executor.calls) != 0 {
		t.Fatalf("error %v calls %v", err, executor.calls)
	}
}

func TestRun_RestoresExistingPolicy(t *testing.T) {
	upgrade, executor, root := newUpgrade(t, "bullseye")
	installed := filepath.Join(root, "usr/sbin/policy-rc.d")
	must(t, os.WriteFile(installed, []byte("#!/bin/sh\nexit 0\n"), 0755))
	executor.failOn = "dpkg --configure -a"
	if upgrade.Run() == nil {
		t.Fatal("expected failure")
	}
	if read(t, installed) != "#!/bin/sh\nexit 0\n" {
		t.Fatal("original policy-rc.d not restored")
	}
	executor.failOn = ""
	must(t, upgrade.Run())
	if read(t, installed) != "#!/bin/sh\nexit 0\n" {
		t.Fatal("original policy-rc.d not restored")
	}
}

func TestRun_KeepsPolicySavedByInterruptedRun(t *testing.T) {
	upgrade, _, root := newUpgrade(t, "bullseye")
	installed := filepath.Join(root, "usr/sbin/policy-rc.d")
	must(t, os.MkdirAll(upgrade.workDir, 0700))
	must(t, os.WriteFile(filepath.Join(upgrade.workDir, "policy-rc.d"), []byte("original\n"), 0755))
	must(t, os.WriteFile(installed, []byte(policy), 0755))
	must(t, upgrade.Run())
	if read(t, installed) != "original\n" {
		t.Fatal("original policy-rc.d lost")
	}
}

func TestRun_BlocksServiceRestartsExceptSsh(t *testing.T) {
	upgrade, executor, root := newUpgrade(t, "bullseye")
	executor.failOn = "dpkg --configure -a"
	installed := ""
	upgrade.executor = &PolicyProbe{ExecutorStub: executor, path: filepath.Join(root, "usr/sbin/policy-rc.d"), seen: &installed}
	if upgrade.Run() == nil {
		t.Fatal("expected failure")
	}
	if installed != policy {
		t.Fatalf("policy during upgrade %q", installed)
	}
}

func TestRun_DisablesExtraSources(t *testing.T) {
	upgrade, _, root := newUpgrade(t, "buster")
	must(t, os.WriteFile(filepath.Join(root, "etc/apt/sources.list.d/docker.list"), []byte("deb x buster stable\n"), 0644))
	must(t, upgrade.Run())
	if exists(t, filepath.Join(root, "etc/apt/sources.list.d/docker.list")) {
		t.Fatal("extra source still enabled")
	}
	if read(t, filepath.Join(upgrade.workDir, "sources.list.d.buster/docker.list")) != "deb x buster stable\n" {
		t.Fatal("extra source not kept")
	}
}

func TestRun_StopsLoadedAptUnits(t *testing.T) {
	upgrade, executor, _ := newUpgrade(t, "bullseye")
	executor.loaded = []string{"apt-daily.timer", "unattended-upgrades.service"}
	must(t, upgrade.Run())
	if index(executor.calls, "systemctl stop apt-daily.timer") < 0 || index(executor.calls, "systemctl stop unattended-upgrades.service") < 0 {
		t.Fatalf("calls %v", executor.calls)
	}
	if index(executor.calls, "systemctl stop apt-daily-upgrade.timer") >= 0 {
		t.Fatalf("stopped a unit that is not loaded: %v", executor.calls)
	}
}

func TestRun_UpgradesSshOnItsOwnFirst(t *testing.T) {
	upgrade, executor, _ := newUpgrade(t, "buster")
	executor.installed = []string{"openssh-client", "openssh-server", "libc6"}
	must(t, upgrade.Run())
	if count(executor.ran, " install --only-upgrade --no-remove openssh-server openssh-client") != 2 {
		t.Fatalf("calls %v", executor.ran)
	}
	download := index(executor.ran, " full-upgrade --download-only")
	ssh := index(executor.ran, " install --only-upgrade --no-remove openssh-server openssh-client")
	upgradeIndex := index(executor.ran, " upgrade --without-new-pkgs")
	if !(download < ssh && ssh < upgradeIndex) {
		t.Fatalf("ssh must be upgraded after the download and before everything else: %v", executor.ran)
	}
}

func TestRun_NoSshInstalled(t *testing.T) {
	upgrade, executor, _ := newUpgrade(t, "bullseye")
	must(t, upgrade.Run())
	if index(executor.ran, " install --only-upgrade --no-remove") >= 0 {
		t.Fatalf("calls %v", executor.ran)
	}
}

func TestRun_SshUpgradeFailureIsFatal(t *testing.T) {
	upgrade, executor, _ := newUpgrade(t, "bullseye")
	executor.installed = []string{"openssh-server"}
	executor.failOn = " install --only-upgrade --no-remove openssh-server"
	if upgrade.Run() == nil {
		t.Fatal("expected failure")
	}
	if index(executor.calls, " upgrade --without-new-pkgs") >= 0 {
		t.Fatalf("calls %v", executor.calls)
	}
}

func TestRun_UpgradesSshDependenciesBeforeSsh(t *testing.T) {
	upgrade, executor, _ := newUpgrade(t, "bullseye")
	executor.installed = []string{"openssh-server", "libc6", "locales"}
	executor.pulled = []string{"libc6", "locales", "libssl3"}
	executor.auto = []string{"libc6", "libfoo"}
	must(t, upgrade.Run())
	dependencies := index(executor.ran, " install --no-remove libc6 locales libssl3")
	marks := index(executor.ran, "apt-mark auto libc6 libssl3")
	ssh := index(executor.ran, " install --only-upgrade --no-remove openssh-server")
	if dependencies < 0 || marks < 0 || ssh < 0 || !(dependencies < marks && marks < ssh) {
		t.Fatalf("calls %v", executor.ran)
	}
}

func TestRun_SshWithoutNewDependencies(t *testing.T) {
	upgrade, executor, _ := newUpgrade(t, "bullseye")
	executor.installed = []string{"openssh-server"}
	must(t, upgrade.Run())
	if index(executor.ran, " install --only-upgrade --no-remove openssh-server") < 0 {
		t.Fatalf("calls %v", executor.ran)
	}
	for _, call := range executor.ran {
		if strings.HasPrefix(call, "apt-mark") || strings.Contains(call, " install --no-remove ") {
			t.Fatalf("calls %v", executor.ran)
		}
	}
}

func TestRun_KeepsManualMarkOfSshDependencies(t *testing.T) {
	upgrade, executor, _ := newUpgrade(t, "bullseye")
	executor.installed = []string{"openssh-server", "locales"}
	executor.pulled = []string{"locales"}
	must(t, upgrade.Run())
	for _, call := range executor.ran {
		if strings.HasPrefix(call, "apt-mark") {
			t.Fatalf("calls %v", executor.ran)
		}
	}
}

func TestRun_SshDependencyFailureIsFatal(t *testing.T) {
	upgrade, executor, _ := newUpgrade(t, "bullseye")
	executor.installed = []string{"openssh-server", "libc6"}
	executor.pulled = []string{"libc6"}
	executor.failOn = " install --no-remove libc6"
	if upgrade.Run() == nil {
		t.Fatal("expected failure")
	}
	if index(executor.ran, " install --only-upgrade --no-remove openssh-server") >= 0 {
		t.Fatalf("calls %v", executor.ran)
	}
}

func TestRun_RefreshesKeyringFromCurrentReleaseBeforeEachHop(t *testing.T) {
	upgrade, executor, _ := newUpgrade(t, "buster")
	must(t, upgrade.Run())
	if strings.Join(executor.keyringFrom, " ") != "buster bullseye" {
		t.Fatalf("keyring refreshed from %v", executor.keyringFrom)
	}
	keyring := index(executor.ran, " install --only-upgrade debian-archive-keyring")
	download := index(executor.ran, " full-upgrade --download-only")
	if keyring < 0 || keyring > download {
		t.Fatalf("calls %v", executor.ran)
	}
}

func TestRun_KeyringFailureIsFatal(t *testing.T) {
	upgrade, executor, _ := newUpgrade(t, "buster")
	executor.failOn = " install --only-upgrade debian-archive-keyring"
	if upgrade.Run() == nil {
		t.Fatal("expected failure")
	}
	if index(executor.ran, " full-upgrade --download-only") >= 0 {
		t.Fatalf("calls %v", executor.ran)
	}
}

func TestRun_PutsCurrentSourcesBackWhenTargetIsUnavailable(t *testing.T) {
	upgrade, executor, root := newUpgrade(t, "buster")
	must(t, os.WriteFile(filepath.Join(root, "etc/apt/sources.list"), []byte("deb http://archive.debian.org/debian bullseye main\n"), 0644))
	executor.unavailable = "bullseye"
	if upgrade.Run() == nil {
		t.Fatal("expected failure")
	}
	sources := read(t, filepath.Join(root, "etc/apt/sources.list"))
	if sources != "deb http://deb.debian.org/debian buster main\ndeb http://deb.debian.org/debian-security buster/updates main\n" {
		t.Fatalf("sources %q", sources)
	}
}

func TestRun_PutsOriginalSourcesBackWhenOffline(t *testing.T) {
	upgrade, executor, root := newUpgrade(t, "bullseye")
	must(t, os.WriteFile(filepath.Join(root, "etc/apt/sources.list"), []byte("deb http://mirror.local/debian bullseye main\n"), 0644))
	executor.unavailable = "debian"
	if upgrade.Run() == nil {
		t.Fatal("expected failure")
	}
	sources := read(t, filepath.Join(root, "etc/apt/sources.list"))
	if sources != "deb http://mirror.local/debian bullseye main\n" {
		t.Fatalf("sources %q", sources)
	}
}

func TestRun_KeepsTargetSourcesOnceInstalling(t *testing.T) {
	upgrade, executor, root := newUpgrade(t, "bullseye")
	executor.failOn = " upgrade --without-new-pkgs"
	if upgrade.Run() == nil {
		t.Fatal("expected failure")
	}
	if !strings.Contains(read(t, filepath.Join(root, "etc/apt/sources.list")), "bookworm-security") {
		t.Fatal("not on bookworm sources")
	}
}

func TestRun_EnablesExtraSourcesAgainWhenNothingWasInstalled(t *testing.T) {
	upgrade, executor, root := newUpgrade(t, "bullseye")
	must(t, os.WriteFile(filepath.Join(root, "etc/apt/sources.list.d/docker.list"), []byte("deb x bullseye stable\n"), 0644))
	executor.unavailable = "bookworm"
	if upgrade.Run() == nil {
		t.Fatal("expected failure")
	}
	if read(t, filepath.Join(root, "etc/apt/sources.list.d/docker.list")) != "deb x bullseye stable\n" {
		t.Fatal("extra source not enabled again")
	}
}

func TestRun_KeepsExtraSourcesDisabledOnceInstalling(t *testing.T) {
	upgrade, executor, root := newUpgrade(t, "bullseye")
	must(t, os.WriteFile(filepath.Join(root, "etc/apt/sources.list.d/docker.list"), []byte("deb x bullseye stable\n"), 0644))
	executor.failOn = " upgrade --without-new-pkgs"
	if upgrade.Run() == nil {
		t.Fatal("expected failure")
	}
	if exists(t, filepath.Join(root, "etc/apt/sources.list.d/docker.list")) {
		t.Fatal("old release source enabled on a half upgraded system")
	}
}

func TestRun_StartsStoppedTimersAgainAfterFailure(t *testing.T) {
	upgrade, executor, _ := newUpgrade(t, "bullseye")
	executor.loaded = []string{"apt-daily.timer", "apt-daily.service"}
	executor.unavailable = "bookworm"
	if upgrade.Run() == nil {
		t.Fatal("expected failure")
	}
	if index(executor.ran, "systemctl start apt-daily.timer") < 0 || index(executor.ran, "systemctl start apt-daily.service") >= 0 {
		t.Fatalf("calls %v", executor.ran)
	}
}

func TestRun_LeavesTimersStoppedAfterSuccess(t *testing.T) {
	upgrade, executor, _ := newUpgrade(t, "bullseye")
	executor.loaded = []string{"apt-daily.timer"}
	must(t, upgrade.Run())
	if index(executor.ran, "systemctl start apt-daily.timer") >= 0 {
		t.Fatalf("calls %v", executor.ran)
	}
}
