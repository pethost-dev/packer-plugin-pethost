// Copyright (c) Pethost
// SPDX-License-Identifier: MPL-2.0

package pethost

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"io"
	"strings"
	"testing"

	"github.com/hashicorp/hcl/v2/hcldec"
	packersdk "github.com/hashicorp/packer-plugin-sdk/packer"
	"github.com/zclconf/go-cty/cty"
)

func TestRepository(t *testing.T) {
	cases := map[string]string{
		"ghcr.io/you/app:1.0":            "ghcr.io/you/app",
		"ghcr.io/you/app":                "ghcr.io/you/app",
		"localhost:5000/app":             "localhost:5000/app",
		"localhost:5000/app:dev":         "localhost:5000/app",
		"you/app@sha256:0123abcd":        "you/app",
		"you/app:1.0@sha256:0123abcd":    "you/app",
		"localhost:5000/app@sha256:0123": "localhost:5000/app",
		// Docker Hub's names, as docker-push's digest writes them and as people do.
		"docker.io/library/nginx:1.29":                   "nginx",
		"registry-1.docker.io/library/nginx@sha256:0123": "nginx",
		"index.docker.io/you/app:1.0":                    "you/app",
		"library/nginx":                                  "nginx",
		"docker.io/library/a/b":                          "library/a/b",
	}
	for reference, want := range cases {
		if got := repository(reference); got != want {
			t.Errorf("repository(%q) = %q, want %q", reference, got, want)
		}
	}
}

func TestImageOf(t *testing.T) {
	pushedBy := func(id string, digest string) *packersdk.MockArtifact {
		return &packersdk.MockArtifact{
			BuilderIdValue: dockerImportArtifact,
			IdValue:        id,
			StateValues: map[string]interface{}{
				// As the map reaches a plugin over Packer's RPC.
				"generated_data": map[interface{}]interface{}{"Digest": digest},
			},
		}
	}

	cases := []struct {
		artifact *packersdk.MockArtifact
		image    string
		advice   string // a part of the advice; "" = pinned
	}{
		{pushedBy("ttl.sh/hello:1h", "ttl.sh/hello@sha256:0123abcd"), "ttl.sh/hello@sha256:0123abcd", ""},
		{pushedBy("you/hello:4", "docker.io/you/hello@sha256:0123abcd"), "docker.io/you/hello@sha256:0123abcd", ""},
		{&packersdk.MockArtifact{BuilderIdValue: dockerTagArtifact, IdValue: "you/hello:2"}, "you/hello:2", "in its post-processors block"},
		{pushedBy("you/hello:3", "other/image@sha256:0123abcd"), "you/hello:3", "read the digest of other/image@sha256:0123abcd, not of you/hello"},
		{pushedBy("you/hello:5", ""), "you/hello:5", "could not read the image's digest"},
	}
	for _, c := range cases {
		image, advice, err := imageOf(c.artifact)
		if err != nil || image != c.image || (c.advice == "") != (advice == "") || !strings.Contains(advice, c.advice) {
			t.Errorf("imageOf(%s) = %q, %q, %v; want %q and advice with %q", c.artifact.IdValue, image, advice, err, c.image, c.advice)
		}
	}

	committed := &packersdk.MockArtifact{
		BuilderIdValue: dockerImportArtifact, // the docker builder's, with commit = true
		IdValue:        "sha256:a1cdb67db00d9e9a4316b6a9c52678129c82a3d036872ffdc41f597a1348c5d7",
		StateValues:    map[string]interface{}{"generated_data": map[string]interface{}{"ImageSha256": "a1cdb67d"}},
	}
	if _, _, err := imageOf(committed); err == nil || !strings.Contains(err.Error(), "no name Pethost can pull") {
		t.Errorf("imageOf took a committed image's id for a name: %v", err)
	}
	if _, _, err := imageOf(&packersdk.MockArtifact{BuilderIdValue: "mitchellh.amazonebs"}); err == nil {
		t.Error("imageOf took an AMI for an image")
	}
}

func TestComposeFor(t *testing.T) {
	got := composeFor("app", "you/hello@sha256:0123")
	want := `services:
  "app":
    image: "you/hello@sha256:0123"
    env_file:
      - path: .env
        required: false
`
	if got != want {
		t.Errorf("composeFor = %s, want %s", got, want)
	}
	if got := quoted("a$b"); got != `"a$$b"` {
		t.Errorf("quoted left Compose a $ to interpolate: %s", got)
	}
}

func TestPack(t *testing.T) {
	archive, err := pack("services: {}\n")
	if err != nil {
		t.Fatal(err)
	}
	zipped, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		t.Fatal(err)
	}
	files := tar.NewReader(zipped)

	header, err := files.Next()
	if err != nil {
		t.Fatal(err)
	}
	text, _ := io.ReadAll(files)
	if header.Name != "compose.yaml" || header.Mode != 0o644 || string(text) != "services: {}\n" {
		t.Errorf("packed %s, mode %o: %q", header.Name, header.Mode, text)
	}
	if _, err := files.Next(); err != io.EOF {
		t.Errorf("the archive holds more than compose.yaml: %v", err)
	}
}

func TestClean(t *testing.T) {
	got := clean("\x1b[31mred\x1b[0m\tand\x1b]0;title\x07 bell\a\r")
	if got != "red\tand bell" {
		t.Errorf("clean = %q", got)
	}
	if got := clean("one\ntwo\r\nthree\n"); got != "one; two; three" {
		t.Errorf("clean of lines = %q", got)
	}
}

func TestConfigure(t *testing.T) {
	t.Setenv("PETHOST_TOKEN", "")
	t.Setenv("PETHOST_WORKSPACE", "")
	t.Setenv("PETHOST_URL", "")

	var p PostProcessor
	err := p.Configure(map[string]interface{}{})
	if err == nil || !strings.Contains(err.Error(), "project is required") || !strings.Contains(err.Error(), "token is required") {
		t.Errorf("an empty configuration: %v", err)
	}

	err = p.Configure(map[string]interface{}{"project": "hello", "token": "pth_x", "image": "a", "compose": "b"})
	if err == nil || !strings.Contains(err.Error(), "image and compose") {
		t.Errorf("image and compose together: %v", err)
	}

	t.Setenv("PETHOST_TOKEN", "pth_from_env")
	t.Setenv("PETHOST_WORKSPACE", "personal")
	t.Setenv("PETHOST_URL", "http://127.0.0.1:8490")
	p = PostProcessor{}
	if err := p.Configure(map[string]interface{}{"project": "hello", "compose": "services: {x: {image: \"{{ not a template }}\"}}"}); err != nil {
		t.Fatal(err)
	}
	c := p.config
	if c.Token != "pth_from_env" || c.Workspace != "personal" || c.APIURL != "http://127.0.0.1:8490" || c.Service != "app" {
		t.Errorf("from the environment: %+v", c)
	}
	if !strings.Contains(c.Compose, "{{ not a template }}") {
		t.Errorf("compose was interpolated: %q", c.Compose)
	}

	// A JSON template's user variable, its maps as Packer's RPC delivers them to the plugin, and a
	// compose whose braces are no Packer template.
	compose := "healthcheck: [\"CMD\", \"docker\", \"inspect\", \"--format\", \"{{json .State.Health}}\"]"
	p = PostProcessor{}
	err = p.Configure(
		map[interface{}]interface{}{"project": "hello", "token": "{{user `token`}}", "compose": compose},
		map[interface{}]interface{}{"packer_user_variables": map[interface{}]interface{}{"token": "pth_user"}},
	)
	if err != nil {
		t.Fatal(err)
	}
	if p.config.Token != "pth_user" || p.config.Compose != compose {
		t.Errorf("a JSON template: token %q, compose %q", p.config.Token, p.config.Compose)
	}

	// An HCL2 template's object, which has every attribute.
	p = PostProcessor{}
	attributes := map[string]cty.Value{}
	for name, kind := range hcldec.ImpliedType(p.ConfigSpec()).AttributeTypes() {
		attributes[name] = cty.NullVal(kind)
	}
	attributes["project"] = cty.StringVal("hello")
	attributes["compose"] = cty.StringVal("x: \"{{ not a template }}\"")
	attributes["workspace"] = cty.StringVal("Team {{x}}") // a workspace's name is free text
	if err := p.Configure(cty.ObjectVal(attributes)); err != nil {
		t.Fatal(err)
	}
	if p.config.ProjectID != "hello" || p.config.Compose != "x: \"{{ not a template }}\"" || p.config.Workspace != "Team {{x}}" {
		t.Errorf("an HCL2 template: %+v", p.config)
	}
}
