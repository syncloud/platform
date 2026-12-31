package activation

import (
	"fmt"
	"github.com/google/uuid"
	"github.com/syncloud/platform/auth"
	"github.com/syncloud/platform/caddy"
	"github.com/syncloud/platform/cert"
	"github.com/syncloud/platform/event"
	"log"
	"strings"
)

type Device struct {
	config               DevicePlatformUserConfig
	certificateGenerator *cert.Generator
	auth                 *auth.Initializer
	proxy                *caddy.Caddy
	web                  auth.Web
	trigger              *event.Trigger
	cookies              Cookies
	internalMemory       InternalMemory
}

type Cookies interface {
	Reset()
}

type DevicePlatformUserConfig interface {
	SetActivated() error
	SetWebSecretKey(key string) error
	SetIpv4Public(enabled bool) error
	SetPublicPort(port *int) error
	SetPublicIp(publicIp *string) error
}

type DeviceActivation interface {
	ActivateDevice(username string, password string, name string, email string) error
}

type InternalMemory interface {
	BootExtend() error
}

func NewDevice(
	config DevicePlatformUserConfig,
	auth *auth.Initializer,
	proxy *caddy.Caddy,
	trigger *event.Trigger,
	cookies Cookies,
	internalMemory InternalMemory,
	web auth.Web,
) *Device {
	return &Device{
		config:         config,
		auth:           auth,
		proxy:          proxy,
		trigger:        trigger,
		cookies:        cookies,
		internalMemory: internalMemory,
		web:            web,
	}
}

func (d *Device) ActivateDevice(username string, password string, name string, email string) error {

	err := d.internalMemory.BootExtend()
	if err != nil {
		return err
	}

	err = d.resetAccess()
	if err != nil {
		return err
	}

	err = d.config.SetWebSecretKey(uuid.New().String())
	if err != nil {
		return err
	}
	d.cookies.Reset()

	err = d.auth.Reset(name, username, password, email)
	if err != nil {
		return err
	}

	err = d.proxy.InitConfig()
	if err != nil {
		return err
	}
	err = d.proxy.ReloadPublic()
	if err != nil {
		return err
	}
	err = d.config.SetActivated()
	if err != nil {
		return err
	}

	err = d.web.InitConfig()
	if err != nil {
		return err
	}

	err = d.web.WaitForReady()
	if err != nil {
		return err
	}

	log.Println("activation completed")

	return nil
}

func (d *Device) resetAccess() error {
	log.Println("reset access")
	err := d.config.SetIpv4Public(false)
	if err != nil {
		return err
	}
	err = d.config.SetPublicIp(nil)
	if err != nil {
		return err
	}
	err = d.config.SetPublicPort(nil)
	if err != nil {
		return err
	}
	return d.trigger.RunAccessChangeEvent()
}

func ParseUsername(username string, domain string) (string, string) {
	if strings.Contains(username, "@") {
		return strings.Split(username, "@")[0], username
	}
	email := fmt.Sprintf("%s@%s", username, domain)
	return username, email
}
