// Copyright (c) Pethost
// SPDX-License-Identifier: MPL-2.0

// Command packer-plugin-pethost is the Pethost plugin for Packer: a post-processor that deploys
// the image a build pushed to a project on Pethost.
package main

import (
	"fmt"
	"os"

	"github.com/hashicorp/packer-plugin-sdk/plugin"

	"github.com/pethost-dev/packer-plugin-pethost/post-processor/pethost"
	"github.com/pethost-dev/packer-plugin-pethost/version"
)

func main() {
	set := plugin.NewSet()
	set.RegisterPostProcessor(plugin.DEFAULT_NAME, new(pethost.PostProcessor))
	set.SetVersion(version.PluginVersion)
	if err := set.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		os.Exit(1)
	}
}
