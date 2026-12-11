// Copyright (c) Pethost
// SPDX-License-Identifier: MPL-2.0

package pethost

import "fmt"

// BuilderID names the pethost post-processor's artifacts.
const BuilderID = "packer.post-processor.pethost"

// Artifact is a project on Pethost, as a deploy left it.
type Artifact struct {
	Project     string
	URL         string // The project's address, if it has one.
	OperationID string // The deploy.
}

func (a *Artifact) BuilderId() string { return BuilderID }

func (a *Artifact) Files() []string { return nil }

func (a *Artifact) Id() string { return a.Project }

func (a *Artifact) String() string {
	if a.URL == "" {
		return fmt.Sprintf("Pethost project %s, deploy %s", a.Project, a.OperationID)
	}
	return fmt.Sprintf("Pethost project %s at %s, deploy %s", a.Project, a.URL, a.OperationID)
}

// State gives the project's address and the deploy to later post-processors, as
// generated_data's URL and OperationID.
func (a *Artifact) State(name string) interface{} {
	if name != "generated_data" {
		return nil
	}
	return map[string]interface{}{"URL": a.URL, "OperationID": a.OperationID}
}

// Destroy leaves the project as it is: a build's end never deletes a project.
func (a *Artifact) Destroy() error { return nil }
