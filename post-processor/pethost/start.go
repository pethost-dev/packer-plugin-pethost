// Copyright (c) Pethost
// SPDX-License-Identifier: MPL-2.0

package pethost

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	pethost "github.com/pethost-dev/sdk/go"
)

// callAgainPause is how long to wait before calling again when a short action holds the
// project, or when the deploy that holds it is still starting.
const callAgainPause = 2 * time.Second

// noWait has a create or a deploy answer once it started, for follow to show its log.
var noWait = new(uint32(0))

// start creates the project from compose, or deploys compose as its new version, as the
// deploy operationID, and answers with that deploy. While something else holds the project, it
// says what, waits for it to end and sends the files again, since an upload is used once.
func (d *deployer) start(ctx context.Context, compose, operationID string) (*pethost.Operation, error) {
	starting := false // Pethost said it was starting this deploy, from a call whose answer was lost
	for {
		operation, err := d.startOnce(ctx, compose, operationID, starting)
		if ctx.Err() != nil {
			return nil, d.stoppedStarting(operationID)
		}
		busy := busyOf(err)
		if busy == nil {
			return operation, err
		}
		starting = starting || busy.OperationID == operationID

		err = d.waitFor(ctx, busy, operationID)
		switch {
		case ctx.Err() != nil:
			// Even this deploy's own start may still be refused, and then nothing runs.
			return nil, d.stoppedStarting(operationID)
		case err != nil:
			return nil, err
		}
	}
}

// stoppedStarting is the error of a build stopped before Pethost said whether it started the
// deploy.
func (d *deployer) stoppedStarting(operationID string) error {
	return fmt.Errorf("stopped before Pethost answered: if deploy %s of project %s started, it keeps running there", operationID, d.project)
}

// mayHaveStarted is err of a build that cannot tell whether Pethost started the deploy: a call to
// start it got no answer, or Pethost said it was starting it.
func (d *deployer) mayHaveStarted(err error, operationID string) error {
	return fmt.Errorf("%w; deploy %s may have started on Pethost all the same: see project %s in the panel", err, operationID, d.project)
}

// startOnce sends the files and starts the deploy. starting says Pethost may be starting it
// already, from an earlier call: an error before this call's answer says so.
func (d *deployer) startOnce(ctx context.Context, compose, operationID string, starting bool) (*pethost.Operation, error) {
	exists, err := d.exists(ctx)
	if err != nil && starting {
		return nil, d.mayHaveStarted(err, operationID)
	}
	if err != nil {
		return nil, err
	}

	uploadID, err := d.upload(ctx, compose)
	if err != nil && starting {
		return nil, d.mayHaveStarted(err, operationID)
	}
	if err != nil {
		return nil, err
	}

	if exists {
		d.ui.Say(fmt.Sprintf("Deploying a new version of project %s", d.project))
	} else {
		d.ui.Say(fmt.Sprintf("Creating project %s", d.project))
	}
	answer, err := again(ctx, func() (started, error) {
		return d.call(ctx, exists, uploadID, operationID)
	})
	if !exists && code(err) == pethost.CodeAlreadyExists {
		// Made since exists read it, by a build or a person: the create was refused and recorded
		// nothing, so the upload and the deploy's id are still free.
		d.ui.Say(fmt.Sprintf("Project %s was created meanwhile; deploying a new version of it", d.project))
		answer, err = again(ctx, func() (started, error) {
			return d.call(ctx, true, uploadID, operationID)
		})
	}
	if transient(err) {
		return nil, d.mayHaveStarted(err, operationID)
	}
	if err != nil {
		return nil, err
	}

	if len(answer.violations) > 0 {
		return nil, refusal(answer.violations)
	}
	if answer.operation == nil {
		return nil, errors.New("Pethost started no deploy and said nothing of why")
	}
	return answer.operation, nil
}

// started is what a call to create or deploy the project answers: the deploy it started, or
// what is wrong with the files.
type started struct {
	operation  *pethost.Operation
	violations []pethost.SpecViolation
}

// call is one call that creates the project from the upload, or deploys the upload as its new
// version.
func (d *deployer) call(ctx context.Context, exists bool, uploadID, operationID string) (started, error) {
	if exists {
		response, err := d.client.DeployProject(ctx, &pethost.DeployProjectRequest{
			ProjectID:   d.project,
			Version:     pethost.DeployProjectUploadID(uploadID),
			OperationID: operationID,
			WaitSeconds: noWait,
		})
		if err != nil {
			return started{}, fmt.Errorf("deploying project %s: %w", d.project, err)
		}
		return started{response.Operation, response.Violations}, nil
	}

	response, err := d.client.CreateProject(ctx, &pethost.CreateProjectRequest{
		ProjectID:   d.project,
		UploadID:    uploadID,
		OperationID: operationID,
		WaitSeconds: noWait,
	})
	if err != nil {
		return started{}, fmt.Errorf("creating project %s: %w", d.project, err)
	}
	return started{response.Operation, response.Violations}, nil
}

// refusal is the error of a compose.yaml Pethost will not run: what each violation says to
// change. Nothing was deployed.
func refusal(violations []pethost.SpecViolation) error {
	lines := []string{"Pethost refused the compose.yaml, and deployed nothing:"}
	for _, v := range violations {
		where := v.Location
		if where == "" {
			where = v.Service
		}
		lines = append(lines, fmt.Sprintf("  %s: %s", clean(where), clean(v.ViolationMessage)))
	}
	return errors.New(strings.Join(lines, "\n"))
}

// waitFor says what holds the project and waits until it no longer does.
func (d *deployer) waitFor(ctx context.Context, busy *pethost.ProjectBusy, operationID string) error {
	switch busy.OperationID {
	case operationID: // a call made again, while the first call with this id is still starting it
		return pause(ctx, callAgainPause)
	case "":
		d.ui.Say(fmt.Sprintf("Project %s is busy with a short action; trying again in a moment", d.project))
		return pause(ctx, callAgainPause)
	}

	d.ui.Say(fmt.Sprintf("Project %s is busy: %s %s started %s ago; waiting for it to end",
		d.project, operationWords(busy.Kind), clean(busy.OperationID), time.Since(busy.StartTime).Round(time.Second)))
	for {
		response, err := again(ctx, func() (*pethost.GetOperationResponse, error) {
			return d.client.GetOperation(ctx, &pethost.GetOperationRequest{
				ProjectID:   d.project,
				OperationID: busy.OperationID,
				WaitSeconds: waitSeconds,
			})
		})
		switch {
		case busyOf(err) != nil: // still starting
			if err := pause(ctx, callAgainPause); err != nil {
				return err
			}
		case code(err) == pethost.CodeNotFound:
			// Pethost refused it, or it was cancelled, while it started: it never ran, and Pethost
			// keeps no record of it.
			d.ui.Say(fmt.Sprintf("Operation %s of project %s ended before it started; trying again", clean(busy.OperationID), d.project))
			return pause(ctx, callAgainPause)
		case err != nil:
			return fmt.Errorf("waiting for operation %s of project %s: %w", clean(busy.OperationID), d.project, err)
		case response.Operation == nil || response.Operation.Status != pethost.OperationStatusInProgress:
			return nil
		}
	}
}

// operationWords names an operation's kind for people: "a deploy".
func operationWords(kind pethost.OperationKind) string {
	switch kind {
	case pethost.OperationKindDeploy:
		return "a deploy"
	case pethost.OperationKindRecreateService:
		return "a service's recreation"
	case pethost.OperationKindBackup:
		return "a backup"
	case pethost.OperationKindRestore:
		return "a restore"
	case pethost.OperationKindDelete:
		return "a delete"
	case pethost.OperationKindMove:
		return "a move"
	}
	return "an operation"
}
