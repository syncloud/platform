package main

import (
	"strconv"
	"strings"
)

func compareVersions(a string, b string) int {
	epochA, restA := splitEpoch(a)
	epochB, restB := splitEpoch(b)
	if epochA != epochB {
		if epochA < epochB {
			return -1
		}
		return 1
	}
	upstreamA, revisionA := splitRevision(restA)
	upstreamB, revisionB := splitRevision(restB)
	result := compareFragment(upstreamA, upstreamB)
	if result != 0 {
		return result
	}
	return compareFragment(revisionA, revisionB)
}

func satisfiesVersion(installed string, operator string, required string) bool {
	result := compareVersions(installed, required)
	switch operator {
	case ">=", ">":
		return result >= 0
	case "<=", "<":
		return result <= 0
	case ">>":
		return result > 0
	case "<<":
		return result < 0
	case "=":
		return result == 0
	}
	return false
}

func splitEpoch(version string) (int, string) {
	epoch, rest, found := strings.Cut(version, ":")
	if !found {
		return 0, version
	}
	number, err := strconv.Atoi(epoch)
	if err != nil {
		return 0, version
	}
	return number, rest
}

func splitRevision(version string) (string, string) {
	index := strings.LastIndex(version, "-")
	if index < 0 {
		return version, ""
	}
	return version[:index], version[index+1:]
}

func compareFragment(a string, b string) int {
	for a != "" || b != "" {
		for (a != "" && !isDigit(a[0])) || (b != "" && !isDigit(b[0])) {
			orderA := order(a)
			orderB := order(b)
			if orderA != orderB {
				return sign(orderA - orderB)
			}
			a = a[1:]
			b = b[1:]
		}
		a = strings.TrimLeft(a, "0")
		b = strings.TrimLeft(b, "0")
		firstDifference := 0
		for a != "" && b != "" && isDigit(a[0]) && isDigit(b[0]) {
			if firstDifference == 0 {
				firstDifference = int(a[0]) - int(b[0])
			}
			a = a[1:]
			b = b[1:]
		}
		if a != "" && isDigit(a[0]) {
			return 1
		}
		if b != "" && isDigit(b[0]) {
			return -1
		}
		if firstDifference != 0 {
			return sign(firstDifference)
		}
	}
	return 0
}

func order(fragment string) int {
	if fragment == "" {
		return 0
	}
	c := fragment[0]
	switch {
	case isDigit(c):
		return 0
	case (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z'):
		return int(c)
	case c == '~':
		return -1
	}
	return int(c) + 256
}

func isDigit(c byte) bool {
	return c >= '0' && c <= '9'
}

func sign(value int) int {
	if value < 0 {
		return -1
	}
	if value > 0 {
		return 1
	}
	return 0
}
