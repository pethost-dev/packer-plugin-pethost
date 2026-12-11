// Copyright (c) Pethost
// SPDX-License-Identifier: MPL-2.0

package pethost

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"unicode"

	pethost "github.com/pethost-dev/sdk/go"
)

// follow shows the deploy's log in Packer's output as the machine writes it, until the deploy
// ends. A log that breaks off is only said: finished waits for the deploy's end either way.
func (d *deployer) follow(ctx context.Context, operation *pethost.Operation) {
	request := &pethost.WatchOperationRequest{ProjectID: d.project, OperationID: operation.OperationID}
	for response, err := range d.client.WatchOperation(ctx, request) {
		if ctx.Err() != nil {
			return // the build was stopped: finished says what that leaves
		}
		if err != nil {
			d.logBroken = true
			d.ui.Message(fmt.Sprintf("The deploy's log broke off (%s); waiting for the deploy to end", clean(err.Error())))
			return
		}
		switch message := response.Message.(type) {
		case pethost.WatchOperationResponseLog:
			d.ui.Message(clean(message.Text))
		case pethost.WatchOperationResponseFinishedOperation:
			return
		}
	}
}

// waitSeconds is how long one call waits for the deploy's end, the most the API waits.
var waitSeconds = new(uint32(45))

// finished waits for the deploy's end and answers with it and the project as it then is.
func (d *deployer) finished(ctx context.Context, operation *pethost.Operation) (*pethost.GetOperationResponse, error) {
	for {
		response, err := again(ctx, func() (*pethost.GetOperationResponse, error) {
			return d.client.GetOperation(ctx, &pethost.GetOperationRequest{
				ProjectID:   d.project,
				OperationID: operation.OperationID,
				WaitSeconds: waitSeconds,
			})
		})
		if ctx.Err() != nil {
			return nil, d.stopped(operation.OperationID)
		}
		if err != nil {
			return nil, fmt.Errorf("reading deploy %s of project %s: %w", operation.OperationID, d.project, err)
		}
		if response.Operation == nil {
			return nil, fmt.Errorf("Pethost answered no deploy %s of project %s", operation.OperationID, d.project)
		}
		if response.Operation.Status != pethost.OperationStatusInProgress {
			return response, nil
		}
	}
}

// terminalEscape is an escape sequence that colours text or moves a terminal's cursor.
var terminalEscape = regexp.MustCompile(`\x1b(\[[0-9;?]*[ -/]*[@-~]|\][^\x07\x1b]*(\x07|\x1b\\)?)`)

// lineBreaks are the breaks of a text of several lines, which clean makes one line.
var lineBreaks = strings.NewReplacer("\r\n", "; ", "\n", "; ")

// clean is text from the machine, as a log line, on one line and with no escape sequence or
// control character that could move the cursor or recolour a terminal.
func clean(text string) string {
	text = terminalEscape.ReplaceAllString(strings.TrimRight(text, "\r\n"), "")
	text = lineBreaks.Replace(text)
	return strings.Map(func(r rune) rune {
		if r == '\t' || !unicode.IsControl(r) {
			return r
		}
		return -1
	}, text)
}
