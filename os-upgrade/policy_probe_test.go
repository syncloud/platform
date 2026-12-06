package main

import "os"

type PolicyProbe struct {
	*ExecutorStub
	path string
	seen *string
}

func (p *PolicyProbe) Run(name string, arg ...string) error {
	content, err := os.ReadFile(p.path)
	if err == nil {
		*p.seen = string(content)
	}
	return p.ExecutorStub.Run(name, arg...)
}
