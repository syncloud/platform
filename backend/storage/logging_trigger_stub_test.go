package storage

type LoggingTriggerStub struct {
	steps *StepLog
}

func (t *LoggingTriggerStub) RunDiskChangeEvent() error {
	t.steps.add("event")
	return nil
}
