package access

import "fmt"

type SaveFailingUserConfigStub struct {
	ExternalAddressUserConfigStub
}

func (u *SaveFailingUserConfigStub) SetPublicPort(_ *int) error {
	return fmt.Errorf("database is locked")
}
