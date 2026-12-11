// Copyright (c) Pethost
// SPDX-License-Identifier: MPL-2.0

package pethost

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"strconv"
	"strings"
	"time"
)

// composeFor is the compose.yaml of a project whose one service runs image. The service reads
// the project's /.env, where Pethost keeps its settings and secrets, so they stay out of the
// image and out of the Packer template. Pethost routes the project's address to the one port
// the service listens on.
func composeFor(service, image string) string {
	var out strings.Builder
	out.WriteString("services:\n")
	out.WriteString("  " + quoted(service) + ":\n")
	out.WriteString("    image: " + quoted(image) + "\n")
	out.WriteString("    env_file:\n")
	out.WriteString("      - path: .env\n")
	out.WriteString("        required: false\n")
	return out.String()
}

// quoted is text as a YAML string that Compose's interpolation leaves as it is.
func quoted(text string) string {
	return strconv.Quote(strings.ReplaceAll(text, "$", "$$"))
}

// pack is the project's directory as Pethost takes it, a .tar.gz, holding compose.yaml alone.
// Deployed as a new version, it replaces the project's files but keeps its /.env and the
// x-pethost of its compose.yaml: its name, routes and password, which the panel may have set.
func pack(compose string) ([]byte, error) {
	var archive bytes.Buffer
	zipped := gzip.NewWriter(&archive)
	files := tar.NewWriter(zipped)

	header := &tar.Header{
		Name:     "compose.yaml",
		Mode:     0o644,
		Size:     int64(len(compose)),
		ModTime:  time.Now(),
		Typeflag: tar.TypeReg,
	}
	if err := files.WriteHeader(header); err != nil {
		return nil, err
	}
	if _, err := files.Write([]byte(compose)); err != nil {
		return nil, err
	}

	if err := files.Close(); err != nil {
		return nil, err
	}
	if err := zipped.Close(); err != nil {
		return nil, err
	}
	return archive.Bytes(), nil
}
