package redirect

type KernelStub struct {
}

func (k *KernelStub) Read() (string, error) {
	return "4.19.0-8-amd64", nil
}
