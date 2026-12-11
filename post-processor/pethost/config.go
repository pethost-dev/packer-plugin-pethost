// Copyright (c) Pethost
// SPDX-License-Identifier: MPL-2.0

//go:generate packer-sdc mapstructure-to-hcl2 -type Config
//go:generate packer-sdc struct-markdown

package pethost

import (
	"errors"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/hashicorp/packer-plugin-sdk/common"
	packersdk "github.com/hashicorp/packer-plugin-sdk/packer"
	"github.com/hashicorp/packer-plugin-sdk/template/config"
	"github.com/hashicorp/packer-plugin-sdk/template/interpolate"
	"github.com/zclconf/go-cty/cty"
)

// Config says which project the post-processor deploys, with what, and as whom.
type Config struct {
	common.PackerConfig `mapstructure:",squash"`

	// The id of the Pethost project to deploy, such as `hello`. The first build creates the
	// project and later builds deploy new versions of it.
	ProjectID string `mapstructure:"project" required:"true"`

	// An API token of your Pethost account, `pth_...`, which you make in the panel's Settings,
	// under API tokens. Defaults to the environment variable `PETHOST_TOKEN`.
	Token string `mapstructure:"token" required:"false"`

	// The workspace to deploy to, by its id or its name. Defaults to the environment variable
	// `PETHOST_WORKSPACE`. Without either, the account's only workspace is used.
	Workspace string `mapstructure:"workspace" required:"false"`

	// The image the project runs, such as `ghcr.io/you/hello:1.0`. Defaults to the input
	// artifact's image: the one `docker-push` pushed, pinned by the digest it read. Pethost
	// pulls it, so anyone must be able to pull it. Not with `compose`.
	Image string `mapstructure:"image" required:"false"`

	// The name of the service that runs the image in the compose.yaml the post-processor writes.
	// Defaults to `app`.
	Service string `mapstructure:"service" required:"false"`

	// A whole compose.yaml to deploy in place of the one the post-processor writes, for a project
	// with more than one service or a volume, for example
	// `templatefile("compose.yaml.pkrtpl", { image = local.image })`. It is taken as written. An
	// `x-pethost` block in it is read only by the build that creates the project: later builds
	// keep the project's. Not with `image`.
	Compose string `mapstructure:"compose" required:"false"`

	// The address of the Pethost API. Defaults to the environment variable `PETHOST_URL`, and
	// else to `https://console.pethost.dev`.
	APIURL string `mapstructure:"api_url" required:"false"`

	ctx interpolate.Context
}

// configure decodes and checks the configuration, and fills in what the environment gives.
func (c *Config) configure(raws ...interface{}) error {
	if err := c.decode(raws); err != nil {
		return err
	}

	c.fillFromEnvironment()

	var errs *packersdk.MultiError
	if c.ProjectID == "" {
		errs = packersdk.MultiErrorAppend(errs, errors.New("project is required: the id of the Pethost project to deploy"))
	}
	if c.Token == "" {
		errs = packersdk.MultiErrorAppend(errs, errors.New("token is required: set it, or the environment variable PETHOST_TOKEN, to an API token of your Pethost account"))
	}
	if c.Image != "" && c.Compose != "" {
		errs = packersdk.MultiErrorAppend(errs, errors.New("image and compose cannot both be set: compose names its images itself"))
	}
	if errs != nil && len(errs.Errors) > 0 {
		return errs
	}

	packersdk.LogSecretFilter.Set(c.Token)
	return nil
}

// fillFromEnvironment takes what the configuration leaves out from the environment, as the
// pethost CLI does, and the service's default name.
func (c *Config) fillFromEnvironment() {
	if c.Token == "" {
		c.Token = os.Getenv("PETHOST_TOKEN")
	}
	if c.Workspace == "" {
		c.Workspace = os.Getenv("PETHOST_WORKSPACE")
	}
	if c.APIURL == "" {
		c.APIURL = os.Getenv("PETHOST_URL")
	}
	if c.Service == "" {
		c.Service = "app"
	}
}

// decode reads the configuration. An HCL2 template's values are taken as written: Packer has
// evaluated the template. A JSON template's legacy {{ }} templates are rendered in every value but
// compose, which is taken as written: a compose.yaml's own braces, as in a healthcheck's
// `docker inspect --format`, reach Pethost as they are.
func (c *Config) decode(raws []interface{}) error {
	err := config.Decode(c, &config.DecodeOpts{
		PluginType:         BuilderID,
		Interpolate:        false,
		InterpolateContext: &c.ctx,
	}, slices.Clone(raws)...)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(raws, isHCL2) {
		return nil
	}
	compose := c.Compose

	err = config.Decode(c, &config.DecodeOpts{
		PluginType:         BuilderID,
		Interpolate:        true,
		InterpolateContext: &c.ctx,
	}, withoutCompose(raws)...)
	if err != nil {
		return err
	}
	c.Compose = compose
	return nil
}

// isHCL2 says whether a raw configuration is an HCL2 template's.
func isHCL2(raw interface{}) bool {
	_, ok := raw.(cty.Value)
	return ok
}

// withoutCompose is a JSON template's raw configurations without compose, in any case, as
// Packer's decoding reads the key.
func withoutCompose(raws []interface{}) []interface{} {
	out := slices.Clone(raws)
	for i, raw := range out {
		switch raw := raw.(type) {
		case map[string]interface{}:
			m := maps.Clone(raw)
			maps.DeleteFunc(m, func(key string, _ interface{}) bool { return isCompose(key) })
			out[i] = m
		case map[interface{}]interface{}: // as Packer's RPC delivers a map to the plugin
			m := maps.Clone(raw)
			maps.DeleteFunc(m, func(key, _ interface{}) bool {
				name, ok := key.(string)
				return ok && isCompose(name)
			})
			out[i] = m
		}
	}
	return out
}

// isCompose says whether a configuration's key is compose's.
func isCompose(key string) bool {
	return strings.EqualFold(key, "compose")
}
