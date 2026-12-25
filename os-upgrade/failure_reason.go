package main

import "strings"

func failureReason(output string) string {
	lines := strings.Split(output, "\n")
	for _, prefix := range []string{"dpkg: dependency problems prevent", "dpkg: error processing"} {
		for i, line := range lines {
			if strings.HasPrefix(line, prefix) && i+1 < len(lines) {
				return strings.TrimSpace(lines[i+1])
			}
		}
	}
	for _, line := range lines {
		if strings.HasPrefix(line, "E: ") {
			return strings.TrimPrefix(line, "E: ")
		}
	}
	return ""
}
