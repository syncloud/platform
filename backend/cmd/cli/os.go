package main

import (
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"
	"github.com/syncloud/platform/distro"
	"github.com/syncloud/platform/update"
)

func osCmd(userConfig *string, systemConfig *string) *cobra.Command {
	var cmdOs = &cobra.Command{
		Use:   "os",
		Short: "Operating system release",
	}
	cmdOs.AddCommand(&cobra.Command{
		Use:   "status",
		Short: "Show the Debian release and any upgrade in progress",
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := Init(*userConfig, *systemConfig)
			if err != nil {
				return err
			}
			return c.Call(func(upgrader *distro.Upgrader) error {
				status, err := upgrader.Status()
				if err != nil {
					return err
				}
				output, err := json.Marshal(status)
				if err != nil {
					return err
				}
				fmt.Println(string(output))
				return nil
			})
		},
	})
	cmdOs.AddCommand(&cobra.Command{
		Use:   "upgrade",
		Short: "Upgrade the Debian release now instead of at night",
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := Init(*userConfig, *systemConfig)
			if err != nil {
				return err
			}
			return c.Call(func(upgrader *distro.Upgrader, guard *update.Guard) error {
				status, err := upgrader.Status()
				if err != nil {
					return err
				}
				if status.Target == "" {
					return fmt.Errorf("%s has no upgrade", status.Release.PrettyName)
				}
				err = guard.Idle()
				if err != nil {
					return err
				}
				return upgrader.Start(status.Target)
			})
		},
	})
	return cmdOs
}
