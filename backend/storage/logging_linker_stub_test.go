package storage

type LoggingLinkerStub struct {
	steps *StepLog
}

func (l *LoggingLinkerStub) RelinkDisk(_ string, target string) error {
	l.steps.add("relink " + target)
	return nil
}
