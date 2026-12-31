package activation

import (
	"fmt"
	"github.com/stretchr/testify/assert"
	"github.com/syncloud/platform/log"
	"github.com/syncloud/platform/redirect"
	"testing"
)

type InternetCheckerStub struct{}

func (i *InternetCheckerStub) Check() error {
	return nil
}

type ManagedPlatformUserConfigStub struct {
	domain string
}

func (f *ManagedPlatformUserConfigStub) SetRedirectEnabled(enabled bool) error {
	return nil
}

func (f *ManagedPlatformUserConfigStub) SetDomain(domain string) error {
	f.domain = domain
	return nil
}

func (f *ManagedPlatformUserConfigStub) UpdateDomainToken(token string) error {
	return nil
}

type ManagedRedirectConfigStub struct{}

func (r *ManagedRedirectConfigStub) SetUserUpdateToken(token string) error { return nil }
func (r *ManagedRedirectConfigStub) SetUserEmail(email string) error       { return nil }

type ManagedRedirectStub struct {
	email    string
	password string
	domain   string
}

func (f *ManagedRedirectStub) Authenticate(email string, password string) (*redirect.User, error) {
	return &redirect.User{UpdateToken: "user_token"}, nil
}

func (f *ManagedRedirectStub) Acquire(email string, password string, domain string) (*redirect.Domain, error) {
	f.email = email
	f.password = password
	f.domain = domain
	return &redirect.Domain{
		Name:        domain,
		UpdateToken: "domain_token",
	}, nil
}

func (f *ManagedRedirectStub) Reset() error {
	return nil
}

type DeviceActivationStub struct {
}

func (d *DeviceActivationStub) ActivateDevice(username string, password string, name string, email string) error {
	return nil
}

type CertbotStub struct {
	attempted int
	generated int
	fail      bool
}

func (c *CertbotStub) Generate() error {
	c.attempted += 1
	if c.fail {
		return fmt.Errorf("error")
	}
	c.generated++
	return nil
}

func TestManaged_Activate_Cert(t *testing.T) {
	logger := log.Default()

	managedRedirect := &ManagedRedirectStub{}
	realCert := &CertbotStub{}
	config := &ManagedPlatformUserConfigStub{}
	managed := NewManaged(&InternetCheckerStub{}, config, &ManagedRedirectConfigStub{}, managedRedirect, &DeviceActivationStub{}, realCert, logger)
	err := managed.Activate("mail", "password", "test.syncloud.it", "username", "password")
	assert.Nil(t, err)

	assert.Equal(t, "test.syncloud.it", managedRedirect.domain)
	assert.Equal(t, 1, realCert.generated)
}

func TestManaged_Activate_FixDomainName(t *testing.T) {
	logger := log.Default()

	managedRedirect := &ManagedRedirectStub{}
	realCert := &CertbotStub{}
	config := &ManagedPlatformUserConfigStub{}
	managed := NewManaged(&InternetCheckerStub{}, config, &ManagedRedirectConfigStub{}, managedRedirect, &DeviceActivationStub{}, realCert, logger)
	err := managed.Activate("mail", "password", "TeSt.syncloud.it", "username", "password")
	assert.Nil(t, err)

	assert.Equal(t, "test.syncloud.it", managedRedirect.domain)
	assert.Equal(t, "test.syncloud.it", config.domain)
	assert.Equal(t, 1, realCert.generated)
}
