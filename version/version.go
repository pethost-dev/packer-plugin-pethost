// Copyright (c) Pethost
// SPDX-License-Identifier: MPL-2.0

// Package version is the plugin's release, which the release build stamps.
package version

import "github.com/hashicorp/packer-plugin-sdk/version"

var (
	Version           = "0.1.0"
	VersionPrerelease = "dev"
	VersionMetadata   = ""
	PluginVersion     = version.NewPluginVersion(Version, VersionPrerelease, VersionMetadata)
)
