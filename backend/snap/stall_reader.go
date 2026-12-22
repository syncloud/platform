package snap

import (
	"io"
	"time"
)

type StallReader struct {
	reader  io.Reader
	timer   *time.Timer
	timeout time.Duration
}

func NewStallReader(reader io.Reader, timer *time.Timer, timeout time.Duration) *StallReader {
	return &StallReader{reader: reader, timer: timer, timeout: timeout}
}

func (r *StallReader) Read(p []byte) (int, error) {
	n, err := r.reader.Read(p)
	if n > 0 {
		r.timer.Reset(r.timeout)
	}
	return n, err
}
