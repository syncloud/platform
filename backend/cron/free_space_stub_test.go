package cron

type FreeSpaceStub struct {
	free uint64
}

func (f *FreeSpaceStub) Free(_ string) (uint64, error) {
	return f.free, nil
}
