package main

import "fmt"

type Suite struct {
	Codename string
	Sources  []string
	Archive  []string
}

var releases = []string{"buster", "bullseye", "bookworm"}

func ReleaseSuite(codename string) (Suite, bool) {
	switch codename {
	case "buster":
		return Suite{
			Codename: "buster",
			Sources: []string{
				"deb http://deb.debian.org/debian buster main",
				"deb http://deb.debian.org/debian-security buster/updates main",
			},
			Archive: []string{
				"deb http://archive.debian.org/debian buster main",
				"deb http://archive.debian.org/debian-security buster/updates main",
			},
		}, true
	case "bullseye":
		return Suite{
			Codename: "bullseye",
			Sources:  []string{"deb http://deb.debian.org/debian bullseye main"},
			Archive:  []string{"deb http://archive.debian.org/debian bullseye main"},
		}, true
	case "bookworm":
		return Suite{
			Codename: "bookworm",
			Sources: []string{
				"deb http://deb.debian.org/debian bookworm main",
				"deb http://deb.debian.org/debian bookworm-updates main",
				"deb http://deb.debian.org/debian-security bookworm-security main",
			},
		}, true
	}
	return Suite{}, false
}

func NextSuite(codename string) (Suite, bool) {
	for i := 0; i+1 < len(releases); i++ {
		if releases[i] == codename {
			return ReleaseSuite(releases[i+1])
		}
	}
	return Suite{}, false
}

func PathTo(from string, target string) ([]Suite, error) {
	var path []Suite
	codename := from
	for codename != target {
		suite, found := NextSuite(codename)
		if !found {
			return nil, fmt.Errorf("no upgrade path from %s to %s", from, target)
		}
		path = append(path, suite)
		codename = suite.Codename
	}
	if len(path) == 0 {
		return nil, fmt.Errorf("already on %s", target)
	}
	return path, nil
}
