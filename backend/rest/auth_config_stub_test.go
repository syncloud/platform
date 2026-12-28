package rest

import "slices"

type authConfigStub struct {
	config      *defaultAppConfigStub
	clients     []string
	renderedFor []string
	waits       int
}

func (s *authConfigStub) IsOIDCClient(id string) (bool, error) {
	return slices.Contains(s.clients, id), nil
}

func (s *authConfigStub) WaitForReady() error {
	s.waits++
	return nil
}

func (s *authConfigStub) InitConfig() error {
	s.renderedFor = append(s.renderedFor, s.config.app)
	return nil
}
