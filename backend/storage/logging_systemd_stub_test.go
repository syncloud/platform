package storage

type LoggingSystemdStub struct {
	steps *StepLog
}

func (s *LoggingSystemdStub) AddMount(device string) error {
	s.steps.add("mount " + device)
	return nil
}

func (s *LoggingSystemdStub) RemoveMount() error {
	s.steps.add("unmount")
	return nil
}
