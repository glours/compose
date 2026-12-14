//go:build e2e

package sdk

import "github.com/docker/cli/cli/flags"

func clientOptions() *flags.ClientOptions { return flags.NewClientOptions() }
