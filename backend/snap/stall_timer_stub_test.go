package snap

import (
	"sync"
	"time"
)

type StallTimerStub struct {
	mutex  sync.Mutex
	resets []time.Duration
}

func (s *StallTimerStub) Reset(d time.Duration) bool {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.resets = append(s.resets, d)
	return true
}

func (s *StallTimerStub) Stop() bool {
	return true
}

func (s *StallTimerStub) Resets() []time.Duration {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return append([]time.Duration{}, s.resets...)
}
