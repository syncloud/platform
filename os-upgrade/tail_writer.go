package main

import "strings"

type TailWriter struct {
	limit int
	data  []byte
}

func NewTailWriter(limit int) *TailWriter {
	return &TailWriter{limit: limit}
}

func (w *TailWriter) Write(p []byte) (int, error) {
	w.data = append(w.data, p...)
	if len(w.data) > w.limit {
		w.data = w.data[len(w.data)-w.limit:]
	}
	return len(p), nil
}

func (w *TailWriter) LastLine() string {
	return lastLine(string(w.data))
}

func lastLine(output string) string {
	lines := strings.Split(output, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if line != "" {
			return line
		}
	}
	return ""
}
