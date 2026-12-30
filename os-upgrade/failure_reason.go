package main

import "strings"

func failureReason(output string) string {
	lines := strings.Split(output, "\n")
	reason := toolReason(lines)
	missing := missingCommand(lines)
	if missing == "" {
		return reason
	}
	if reason == "" {
		return missing
	}
	return missing + "; " + reason
}

func toolReason(lines []string) string {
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

func missingCommand(lines []string) string {
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasSuffix(line, ": not found") || strings.HasSuffix(line, ": command not found") {
			return line
		}
	}
	return ""
}
