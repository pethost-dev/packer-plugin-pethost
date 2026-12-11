// Copyright (c) Pethost
// SPDX-License-Identifier: MPL-2.0

package pethost

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	packersdk "github.com/hashicorp/packer-plugin-sdk/packer"
	pethost "github.com/pethost-dev/sdk/go"
)

// deployer deploys one project through the Pethost API: its files go straight to the machine,
// by a URL the API gives for one request, and the API runs the deploy.
type deployer struct {
	client  *pethost.Client
	ui      packersdk.Ui
	project string

	// logBroken is true once the deploy's log stopped before its end, so that the end of the
	// log of a deploy that failed is shown from the answer instead.
	logBroken bool
}

// deploy makes compose the project's new version, creating the project if it has none, and
// answers with the finished deploy and the project as it ended.
func (d *deployer) deploy(ctx context.Context, compose string) (*pethost.GetOperationResponse, error) {
	// The deploy's id is chosen here, so that a call to start it that is made again starts
	// nothing more: Pethost answers it with the deploy the first call started.
	operationID := "packer-" + strings.ToLower(rand.Text())

	operation, err := d.start(ctx, compose, operationID)
	if err != nil {
		return nil, err
	}

	d.follow(ctx, operation)
	return d.finished(ctx, operation)
}

// stopped is the error of a build stopped while it waited for a deploy, which Pethost goes on
// with.
func (d *deployer) stopped(operationID string) error {
	return fmt.Errorf("stopped waiting: deploy %s of project %s keeps running on Pethost; follow it in the panel", operationID, d.project)
}

// exists says whether the project is there to deploy, or to be created.
func (d *deployer) exists(ctx context.Context) (bool, error) {
	_, err := d.client.GetProject(ctx, &pethost.GetProjectRequest{ProjectID: d.project})
	if e, ok := errors.AsType[*pethost.Error](err); ok && e.Code == pethost.CodeNotFound {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("reading project %s: %w", d.project, err)
	}
	return true, nil
}

// upload sends the project's files to its machine and answers with the upload's id.
func (d *deployer) upload(ctx context.Context, compose string) (string, error) {
	archive, err := pack(compose)
	if err != nil {
		return "", fmt.Errorf("packing compose.yaml: %w", err)
	}

	transfer, err := d.client.CreateTransfer(ctx, &pethost.CreateTransferRequest{
		Transfer: pethost.CreateTransferUploadArchive{FileName: d.project + ".tgz"},
	})
	if err != nil {
		return "", fmt.Errorf("asking for an upload: %w", err)
	}

	if err := put(ctx, transfer, archive); err != nil {
		return "", err
	}
	return transfer.UploadID, nil
}

// put makes the transfer's one request. Its URL works once and is a secret of that request,
// so no error holds it.
func put(ctx context.Context, transfer *pethost.CreateTransferResponse, archive []byte) error {
	request, err := http.NewRequestWithContext(ctx, transfer.HTTPMethod, transfer.URL, bytes.NewReader(archive))
	if err != nil {
		return errors.New("the machine gave an upload address that cannot be used")
	}

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		if wrapped, ok := errors.AsType[*url.Error](err); ok {
			err = wrapped.Err
		}
		return fmt.Errorf("uploading to the machine: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		answer, _ := io.ReadAll(io.LimitReader(response.Body, 4<<10))
		reason := strings.TrimSpace(clean(string(answer)))
		if reason == "" {
			reason = response.Status
		}
		return fmt.Errorf("the machine refused the upload: %s", reason)
	}
	return nil
}
