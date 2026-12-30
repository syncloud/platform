package main

import "testing"

func TestFailureReason_DpkgArchive(t *testing.T) {
	output := "dpkg: error processing archive openssh-server_1%3a8.4p1-5+deb11u3_arm64.deb (--unpack):\n trying to overwrite '/usr/sbin/sshd', which is also in package foo 1.0\nErrors were encountered while processing:\n openssh-server_1%3a8.4p1-5+deb11u3_arm64.deb\n"
	reason := failureReason(output)
	if reason != "trying to overwrite '/usr/sbin/sshd', which is also in package foo 1.0" {
		t.Fatalf("reason %q", reason)
	}
}

func TestFailureReason_DpkgDependencies(t *testing.T) {
	output := "dpkg: dependency problems prevent configuration of openssh-server:\n openssh-server depends on openssh-client (= 1:7.9p1-10+deb10u4); however:\n  Version of openssh-client on system is 1:8.4p1-5+deb11u3.\n\ndpkg: error processing package openssh-server (--configure):\n dependency problems - leaving unconfigured\n"
	reason := failureReason(output)
	if reason != "openssh-server depends on openssh-client (= 1:7.9p1-10+deb10u4); however:" {
		t.Fatalf("reason %q", reason)
	}
}

func TestFailureReason_DpkgBeforeApt(t *testing.T) {
	output := "W: some warning\ndpkg: error processing archive x.deb (--unpack):\n cannot copy extracted data for './usr/sbin/sshd' to '/usr/sbin/sshd.dpkg-new': failed to write (No space left on device)\nE: Sub-process /usr/bin/dpkg returned an error code (1)\n"
	reason := failureReason(output)
	if reason != "cannot copy extracted data for './usr/sbin/sshd' to '/usr/sbin/sshd.dpkg-new': failed to write (No space left on device)" {
		t.Fatalf("reason %q", reason)
	}
}

func TestFailureReason_Apt(t *testing.T) {
	output := "W: some warning\nE: Can't find a source to download version '1:8.4p1-5+deb11u3' of 'openssh-server:arm64'\n"
	reason := failureReason(output)
	if reason != "Can't find a source to download version '1:8.4p1-5+deb11u3' of 'openssh-server:arm64'" {
		t.Fatalf("reason %q", reason)
	}
}

func TestFailureReason_MissingCommandFirst(t *testing.T) {
	output := "Preparing to unpack openssh-server_1%3a8.4p1-5+deb11u3_arm64.deb ...\n/var/lib/dpkg/info/openssh-server.prerm: 21: /lib/runit-helper/runit-helper: not found\ndpkg: warning: old openssh-server package pre-removal script subprocess returned error exit status 127\ndpkg: trying script from the new package instead ...\n/var/lib/dpkg/tmp.ci/prerm: 21: /lib/runit-helper/runit-helper: not found\ndpkg: error processing archive openssh-server_1%3a8.4p1-5+deb11u3_arm64.deb (--unpack):\n new openssh-server package pre-removal script subprocess returned error exit status 127\n"
	reason := failureReason(output)
	if reason != "/var/lib/dpkg/info/openssh-server.prerm: 21: /lib/runit-helper/runit-helper: not found; new openssh-server package pre-removal script subprocess returned error exit status 127" {
		t.Fatalf("reason %q", reason)
	}
}

func TestFailureReason_MissingCommandAlone(t *testing.T) {
	if reason := failureReason("bash: foo: command not found\n"); reason != "bash: foo: command not found" {
		t.Fatalf("reason %q", reason)
	}
}

func TestFailureReason_Nothing(t *testing.T) {
	if failureReason("W: some warning\n") != "" {
		t.Fatal("expected no reason")
	}
}
