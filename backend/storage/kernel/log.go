package kernel

import (
	"github.com/syncloud/platform/cli"
	"os"
	"regexp"
	"strings"
)

var timestamped = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2})\S*\s+(.*)$`)

type Log struct {
	executor cli.Executor
	kmsg     string
}

func NewLog(executor cli.Executor) *Log {
	return &Log{executor: executor, kmsg: "/dev/kmsg"}
}

func (l *Log) Mark(text string) error {
	file, err := os.OpenFile(l.kmsg, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	defer file.Close()
	_, err = file.WriteString(text + "\n")
	return err
}

func (l *Log) Events() (*Events, error) {
	output, err := l.executor.CombinedOutput("dmesg", "--time-format", "iso")
	if err != nil {
		return nil, err
	}
	return NewEvents(ParseLines(string(output))), nil
}

func ParseLines(output string) []Line {
	var lines []Line
	for _, raw := range strings.Split(output, "\n") {
		match := timestamped.FindStringSubmatch(strings.TrimSpace(raw))
		if match == nil {
			continue
		}
		lines = append(lines, Line{Time: match[1], Text: match[2]})
	}
	return lines
}
