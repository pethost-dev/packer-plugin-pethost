// Copyright (c) Pethost
// SPDX-License-Identifier: MPL-2.0

// Package pethost is the pethost post-processor: it deploys the image a build pushed, or a
// compose.yaml that names it, to a project on Pethost, and waits for the deploy's end.
package pethost

import (
	"context"
	"fmt"

	"github.com/hashicorp/hcl/v2/hcldec"
	packersdk "github.com/hashicorp/packer-plugin-sdk/packer"
	pethost "github.com/pethost-dev/sdk/go"
)

// PostProcessor is the pethost post-processor.
type PostProcessor struct {
	config Config
}

func (p *PostProcessor) ConfigSpec() hcldec.ObjectSpec { return p.config.FlatMapstructure().HCL2Spec() }

func (p *PostProcessor) Configure(raws ...interface{}) error {
	return p.config.configure(raws...)
}

// PostProcess deploys the project and answers with it as an artifact. The input artifact is
// kept: the image stays where it was pushed.
func (p *PostProcessor) PostProcess(ctx context.Context, ui packersdk.Ui, source packersdk.Artifact) (packersdk.Artifact, bool, bool, error) {
	compose, err := p.compose(ui, source)
	if err != nil {
		return nil, true, false, err
	}

	d := &deployer{
		client: pethost.NewClient(pethost.Config{
			Token:     p.config.Token,
			BaseURL:   p.config.APIURL,
			Workspace: p.config.Workspace,
		}),
		ui:      ui,
		project: p.config.ProjectID,
	}
	result, err := d.deploy(ctx, compose)
	if err != nil {
		return nil, true, false, err
	}

	artifact, err := d.outcome(result)
	if err != nil {
		return nil, true, false, err
	}
	return artifact, true, false, nil
}

// compose is the compose.yaml to deploy: the configuration's own, or one that runs the image.
func (p *PostProcessor) compose(ui packersdk.Ui, source packersdk.Artifact) (string, error) {
	if p.config.Compose != "" {
		return p.config.Compose, nil
	}

	image := p.config.Image
	if image == "" {
		var advice string
		var err error
		if image, advice, err = imageOf(source); err != nil {
			return "", err
		}
		if advice != "" {
			ui.Error(fmt.Sprintf("Image %s is not pinned by a digest: Pethost pulls an image only when it lacks it, "+
				"so a tag pushed again goes on running the image it pulled first. %s", image, advice))
		}
	}
	ui.Say(fmt.Sprintf("Image: %s", image))
	return composeFor(p.config.Service, image), nil
}

// outcome is the artifact of a deploy that succeeded, and the error of one that did not.
// Problems the project has after a deploy that succeeded are said, not failed on: a deploy
// succeeds once its containers run, and are healthy where they have a healthcheck.
func (d *deployer) outcome(result *pethost.GetOperationResponse) (packersdk.Artifact, error) {
	operation := result.Operation
	for _, adjustment := range operation.Adjustments {
		d.ui.Say("Pethost " + clean(adjustment))
	}

	if operation.Status != pethost.OperationStatusSucceeded {
		if d.logBroken {
			for _, line := range result.Log {
				d.ui.Message(clean(line.Text))
			}
		}
		reason := clean(operation.FailureMessage)
		if reason == "" {
			reason = operation.Status.String()
		}
		return nil, fmt.Errorf("the deploy of project %s (%s) did not succeed: %s", d.project, operation.OperationID, reason)
	}

	artifact := &Artifact{Project: d.project, OperationID: operation.OperationID}
	if result.Project != nil {
		artifact.URL = result.Project.URL
		for _, problem := range result.Project.Problems {
			d.ui.Error(fmt.Sprintf("Project %s: %s", d.project, clean(problem.ProblemMessage)))
		}
	}

	if artifact.URL != "" {
		d.ui.Say(fmt.Sprintf("Deployed project %s: %s", d.project, artifact.URL))
	} else {
		d.ui.Say(fmt.Sprintf("Deployed project %s", d.project))
	}
	return artifact, nil
}
