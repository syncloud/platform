package main

type Executor interface {
	Run(name string, arg ...string) error
	RunIn(dir string, name string, arg ...string) error
	Output(name string, arg ...string) ([]byte, error)
}
