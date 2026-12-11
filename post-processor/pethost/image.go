// Copyright (c) Pethost
// SPDX-License-Identifier: MPL-2.0

package pethost

import (
	"fmt"
	"regexp"
	"strings"

	packersdk "github.com/hashicorp/packer-plugin-sdk/packer"
)

// The artifacts of the Docker plugin's post-processors, whose id is an image's name:
// docker-import's and docker-push's share one builder id, docker-tag's is its own.
const (
	dockerImportArtifact = "packer.post-processor.docker-import"
	dockerTagArtifact    = "packer.post-processor.docker-tag"
)

// imageOf is the image an input artifact names, and, when that is not pinned by a digest, the
// advice to give for it. After docker-push it is the image pushed, by its digest: Pethost pulls
// an image it lacks and runs one it has, so a tag pushed again, such as `latest`, would
// otherwise go on running the image it pulled first.
func imageOf(artifact packersdk.Artifact) (image, advice string, err error) {
	id := artifact.BuilderId()
	if id != dockerImportArtifact && id != dockerTagArtifact {
		return "", "", fmt.Errorf("the input artifact is not a Docker image but %s's: %s", id, chainAdvice)
	}

	name := artifact.Id()
	if imageID.MatchString(name) {
		return "", "", fmt.Errorf("the input artifact is the image %s, which has no name Pethost can pull: %s", name, chainAdvice)
	}

	digest, pushed := pushedDigest(artifact)
	switch {
	case !pushed:
		return name, "Put docker-push before pethost in its post-processors block, or give each build a tag of its own.", nil
	case !pinned(digest):
		return name, "docker-push could not read the image's digest: give each build a tag of its own.", nil
	case repository(digest) != repository(name):
		return name, fmt.Sprintf("docker-push read the digest of %s, not of %s: Docker gives the digest of the image's "+
			"first repository by name, and the image was also named %s. Have the image named only %s until pethost has run: "+
			"tag it for other repositories in a post-processors block after this one. Or give each build a tag of its own.",
			digest, repository(name), repository(digest), repository(name)), nil
	}
	return digest, "", nil
}

// chainAdvice says how to give the pethost post-processor an image it can deploy.
const chainAdvice = "put docker-tag and docker-push before pethost in the same post-processors block " +
	"(a post-processor block of its own gets the build's artifact, not docker-push's), or set image or compose"

// imageID is an image's id, as the docker builder's artifact names a committed image: it names
// no repository to pull from.
var imageID = regexp.MustCompile(`^(sha256:)?[0-9a-f]{64}$`)

// pushedDigest is the digest docker-push read of the image it pushed, "repository@sha256:…",
// and whether the artifact is docker-push's at all: only docker-push writes a digest, "" when it
// could not read one.
func pushedDigest(artifact packersdk.Artifact) (digest string, pushed bool) {
	var value interface{}
	switch data := artifact.State("generated_data").(type) {
	case map[string]interface{}:
		value, pushed = data["Digest"]
	case map[interface{}]interface{}: // the map once it crossed Packer's RPC
		value, pushed = data["Digest"]
	}
	digest, _ = value.(string)
	return digest, pushed
}

// dockerHub are the names Docker Hub's registry goes by in an image reference, which Docker
// also leaves out.
var dockerHub = []string{"docker.io/", "index.docker.io/", "registry-1.docker.io/"}

// repository is an image reference without its tag or digest, a Docker Hub image's as Docker
// writes it short: "ghcr.io/you/app" of "ghcr.io/you/app:1.0", "localhost:5000/app" of
// "localhost:5000/app@sha256:…", and "nginx" of "docker.io/library/nginx:1.29".
func repository(reference string) string {
	if at := strings.IndexByte(reference, '@'); at >= 0 {
		reference = reference[:at]
	}
	slash := strings.LastIndexByte(reference, '/')
	if colon := strings.LastIndexByte(reference, ':'); colon > slash {
		reference = reference[:colon]
	}

	for _, registry := range dockerHub {
		if rest, ok := strings.CutPrefix(reference, registry); ok {
			reference = rest
			break
		}
	}
	if rest, ok := strings.CutPrefix(reference, "library/"); ok && !strings.Contains(rest, "/") {
		reference = rest
	}
	return reference
}

// pinned says whether an image reference names its image by digest, which a push again of its
// tag does not change.
func pinned(reference string) bool {
	return strings.Contains(reference, "@sha256:")
}
