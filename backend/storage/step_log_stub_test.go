package storage

type StepLog struct {
	steps []string
}

func (l *StepLog) add(step string) {
	l.steps = append(l.steps, step)
}
