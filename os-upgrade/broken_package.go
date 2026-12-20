package main

type BrokenPackage struct {
	Name      string
	State     string
	Reinstall bool
}

func (p BrokenPackage) String() string {
	return p.Name + " (" + p.State + ")"
}
