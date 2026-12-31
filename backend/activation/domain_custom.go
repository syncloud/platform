package activation

import (
	"github.com/syncloud/platform/cert"
	"github.com/syncloud/platform/connection"
	"go.uber.org/zap"
	"strings"
)

type CustomActivateRequest struct {
	Domain         string `json:"domain"`
	DeviceUsername string `json:"device_username"`
	DevicePassword string `json:"device_password"`
	Timezone       string `json:"timezone,omitempty"`
}

type CustomPlatformUserConfig interface {
	SetRedirectEnabled(enabled bool) error
	SetCustomDomain(domain string) error
}

type CustomRedirect interface {
	SetUserEmail(email string) error
}

type CustomActivation interface {
	Activate(requestDomain string, deviceUsername string, devicePassword string) error
}

type Custom struct {
	internet connection.InternetChecker
	config   CustomPlatformUserConfig
	redirect CustomRedirect
	device   DeviceActivation
	cert     cert.Generator
	logger   *zap.Logger
}

func NewCustom(internet connection.InternetChecker, config CustomPlatformUserConfig, redirect CustomRedirect, device DeviceActivation,
	cert cert.Generator, logger *zap.Logger) *Custom {
	return &Custom{
		internet: internet,
		config:   config,
		redirect: redirect,
		device:   device,
		cert:     cert,
		logger:   logger,
	}
}

func (c *Custom) Activate(requestDomain string, deviceUsername string, devicePassword string) error {
	c.logger.Info("activate custom", zap.String("requestDomain", requestDomain), zap.String("deviceUsername", deviceUsername))
	domain := strings.ToLower(requestDomain)

	err := c.internet.Check()
	if err != nil {
		return err
	}

	err = c.config.SetRedirectEnabled(false)
	if err != nil {
		return err
	}
	err = c.config.SetCustomDomain(domain)
	if err != nil {
		return err
	}
	name, email := ParseUsername(deviceUsername, domain)
	err = c.redirect.SetUserEmail(email)
	if err != nil {
		return err
	}

	err = c.cert.Generate()
	if err != nil {
		return err
	}

	return c.device.ActivateDevice(deviceUsername, devicePassword, name, email)
}
