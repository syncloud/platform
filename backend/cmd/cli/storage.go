package main

import (
	"github.com/spf13/cobra"
	"github.com/syncloud/platform/storage"
)

func storageCmd(userConfig *string, systemConfig *string) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "storage",
		Short: "Manage the data storage",
	}
	cmd.AddCommand(storageActivateCmd(userConfig, systemConfig))
	return cmd
}

func storageActivateCmd(userConfig *string, systemConfig *string) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "activate <disk>...",
		Short: "Use these disks as the data storage, like Save on the Storage page",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			format, _ := cmd.Flags().GetBool("format")
			c, err := Init(*userConfig, *systemConfig)
			if err != nil {
				return err
			}
			var activateErr error
			err = c.Call(func(disks *storage.Disks) {
				activateErr = disks.ActivateDisks(args, format)
			})
			if err != nil {
				return err
			}
			return activateErr
		},
	}
	cmd.Flags().Bool("format", false, "Initialize the disks, removing all data on them")
	return cmd
}
