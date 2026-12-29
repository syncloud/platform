package main

import "testing"

func assertCompare(t *testing.T, a string, b string, want int) {
	t.Helper()
	if got := compareVersions(a, b); got != want {
		t.Errorf("compareVersions(%q, %q) = %d, want %d", a, b, got, want)
	}
	if got := compareVersions(b, a); got != -want {
		t.Errorf("compareVersions(%q, %q) = %d, want %d", b, a, got, -want)
	}
}

func assertSatisfies(t *testing.T, installed string, operator string, required string, want bool) {
	t.Helper()
	if got := satisfiesVersion(installed, operator, required); got != want {
		t.Errorf("satisfiesVersion(%q, %q, %q) = %v, want %v", installed, operator, required, got, want)
	}
}

func TestCompareVersions(t *testing.T) {
	assertCompare(t, "2.8.6", "2.10.0~", -1)
	assertCompare(t, "2.10.3", "2.10.0~", 1)
	assertCompare(t, "2.10.0", "2.10.0~", 1)
	assertCompare(t, "1.0~rc1", "1.0", -1)
	assertCompare(t, "1.0", "1.0", 0)
	assertCompare(t, "1.0", "1.0-0", 0)
	assertCompare(t, "1.2.3", "1.2.10", -1)
	assertCompare(t, "1.0a", "1.0", 1)
	assertCompare(t, "1.0", "1.0+b1", -1)
	assertCompare(t, "1:1.0", "2.0", 1)
	assertCompare(t, "2:1", "1:9", 1)
	assertCompare(t, "1:8.4p1-5+deb11u3", "1:8.4p1-5+deb11u1", 1)
	assertCompare(t, "1:7.9p1-10+deb10u4", "1:8.4p1-5", -1)
	assertCompare(t, "2.28-10+deb10u3", "2.26", 1)
	assertCompare(t, "1.01", "1.1", 0)
}

func TestSatisfiesVersion(t *testing.T) {
	assertSatisfies(t, "2.10.3", ">=", "2.10.0~", true)
	assertSatisfies(t, "2.8.6", ">=", "2.10.0~", false)
	assertSatisfies(t, "2.0", "<<", "2.0", false)
	assertSatisfies(t, "1.9", "<<", "2.0", true)
	assertSatisfies(t, "2.1", ">>", "2.0", true)
	assertSatisfies(t, "1.0-1", "=", "1.0-1", true)
	assertSatisfies(t, "1.0-2", "<=", "1.0-1", false)
	assertSatisfies(t, "1.0", "~", "1.0", false)
}
