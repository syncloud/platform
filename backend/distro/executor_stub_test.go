package distro

import "strings"

type ExecutorStub struct {
	calls  []string
	output map[string]string
	err    error
}

func (e *ExecutorStub) CombinedOutput(name string, arg ...string) ([]byte, error) {
	call := strings.Join(append([]string{name}, arg...), " ")
	e.calls = append(e.calls, call)
	if e.err != nil {
		return nil, e.err
	}
	return []byte(e.output[name]), nil
}
