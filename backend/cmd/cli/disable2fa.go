package main

import (
	"fmt"
	"github.com/spf13/cobra"
	"github.com/syncloud/platform/auth"
	"github.com/syncloud/platform/config"
)

func disable2faCmd(userConfig *string, systemConfig *string) *cobra.Command {
	return &cobra.Command{
		Use:   "disable-2fa",
		Short: "Disable two-factor authentication",
		Args:  cobra.ExactArgs(0),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := Init(*userConfig, *systemConfig)
			if err != nil {
				return err
			}
			return c.Call(func(configuration *config.UserConfig, authelia *auth.Authelia, totp *auth.TOTP) error {
				if err := configuration.SetTwoFactorEnabled(false); err != nil {
					return err
				}
				fmt.Println("2FA disabled in config")
				if err := totp.ResetAll(); err != nil {
					fmt.Printf("warning: unable to clear TOTP configurations: %v\n", err)
				}
				err := authelia.InitConfig()
				if err != nil {
					fmt.Printf("warning: unable to regenerate authelia config: %v\n", err)
				} else {
					fmt.Println("Authelia config regenerated and service restarted")
				}
				return nil
			})
		},
	}
}
