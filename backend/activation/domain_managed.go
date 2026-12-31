package activation

import (
	"github.com/syncloud/platform/cert"
	"github.com/syncloud/platform/connection"
	"github.com/syncloud/platform/redirect"
	"go.uber.org/zap"
	"strings"
)

type ManagedActivateRequest struct {
	RedirectEmail    string `json:"redirect_email"`
	RedirectPassword string `json:"redirect_password"`
	Domain           string `json:"domain"`
	DeviceUsername   string `json:"device_username"`
	DevicePassword   string `json:"device_password"`
	Timezone         string `json:"timezone,omitempty"`
}

type ManagedPlatformUserConfig interface {
	SetRedirectEnabled(enabled bool) error
	SetDomain(domain string) error
	UpdateDomainToken(token string) error
}

type ManagedRedirectConfig interface {
	SetUserUpdateToken(token string) error
	SetUserEmail(email string) error
}

type ManagedRedirect interface {
	Authenticate(email string, password string) (*redirect.User, error)
	Acquire(email string, password string, domain string) (*redirect.Domain, error)
	Reset() error
}

type ManagedActivation interface {
	Activate(redirectEmail string, redirectPassword string, requestDomain string, deviceUsername string, devicePassword string) error
}

type Managed struct {
	internet       connection.InternetChecker
	config         ManagedPlatformUserConfig
	redirectConfig ManagedRedirectConfig
	redirect       ManagedRedirect
	device         DeviceActivation
	cert           cert.Generator
	logger         *zap.Logger
}

func NewManaged(internet connection.InternetChecker, config ManagedPlatformUserConfig, redirectConfig ManagedRedirectConfig, redirect ManagedRedirect, device DeviceActivation, cert cert.Generator, logger *zap.Logger) *Managed {
	return &Managed{
		internet:       internet,
		config:         config,
		redirectConfig: redirectConfig,
		redirect:       redirect,
		device:         device,
		cert:           cert,
		logger:         logger,
	}
}

func (f *Managed) Activate(redirectEmail string, redirectPassword string, requestDomainName string, deviceUsername string, devicePassword string) error {
	f.logger.Info("activate", zap.String("domainName", requestDomainName))
	domainName := strings.ToLower(requestDomainName)

	err := f.internet.Check()
	if err != nil {
		return err
	}

	err = f.redirectConfig.SetUserEmail(redirectEmail)
	if err != nil {
		return err
	}
	user, err := f.redirect.Authenticate(redirectEmail, redirectPassword)
	if err != nil {
		return err
	}

	err = f.redirectConfig.SetUserUpdateToken(user.UpdateToken)
	if err != nil {
		return err
	}
	domain, err := f.redirect.Acquire(redirectEmail, redirectPassword, domainName)
	if err != nil {
		return err
	}

	err = f.config.SetDomain(domain.Name)
	if err != nil {
		return err
	}
	err = f.config.UpdateDomainToken(domain.UpdateToken)
	if err != nil {
		return err
	}
	err = f.redirect.Reset()
	if err != nil {
		return err
	}

	name, email := ParseUsername(deviceUsername, domain.Name)
	err = f.config.SetRedirectEnabled(true)
	if err != nil {
		return err
	}
	err = f.cert.Generate()
	if err != nil {
		return err
	}

	return f.device.ActivateDevice(deviceUsername, devicePassword, name, email)
}
