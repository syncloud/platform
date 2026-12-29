package main

import (
	"fmt"
	"github.com/spf13/cobra"
	"github.com/syncloud/platform/config"
	"os"
)

func main() {
	var rootCmd = &cobra.Command{Use: "cli"}
	userConfig := rootCmd.PersistentFlags().String("user-config", config.DefaultConfigDb, "user config sqlite db")
	systemConfig := rootCmd.PersistentFlags().String("system-config", config.DefaultSystemConfig, "system config file")

	rootCmd.AddCommand(
		ipv4Cmd(userConfig, systemConfig),
		ipv6Cmd(userConfig, systemConfig),
		configCmd(userConfig, systemConfig),
		cronCmd(userConfig, systemConfig),
		certCmd(userConfig, systemConfig),
		btrfsCmd(userConfig, systemConfig),
		backupCmd(userConfig, systemConfig),
		disable2faCmd(userConfig, systemConfig),
		resetTotpCmd(userConfig, systemConfig),
		loginCmd(userConfig, systemConfig),
		proxyCmd(userConfig, systemConfig),
		userCmd(userConfig, systemConfig),
		osCmd(userConfig, systemConfig),
		storageCmd(userConfig, systemConfig),
	)

	err := rootCmd.Execute()
	if err != nil {
		fmt.Print(err)
		os.Exit(1)
	}
}
