package main

import (
	"os"

	"github.com/delfimarime/hecate/cli/internal/cmd"
)

var (
	AppHash    = "master"
	AppName    = "hecate"
	AppVersion = "1.0.0"
)

func main() {
	if err := cmd.New(AppName, AppVersion, AppHash).Execute(); err != nil {
		os.Exit(1)
	}
}
