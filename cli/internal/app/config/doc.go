// Package config bootstraps the CLI configuration with viper and decodes it into
// Configuration. The environment prefix is the application's name in upper case, so a
// binary built with -X main.AppName=acme reads ACME_*.
package config
