package rest

type AdminCheckerResultStub struct {
	isAdmin bool
	err     error
}

func (a *AdminCheckerResultStub) IsAdmin(_ string) (bool, error) {
	return a.isAdmin, a.err
}
