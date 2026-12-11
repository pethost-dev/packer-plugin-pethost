// Copyright (c) Pethost
// SPDX-License-Identifier: MPL-2.0

package pethost

import (
	"context"
	"errors"
	"time"

	pethost "github.com/pethost-dev/sdk/go"
)

// How long a call that keeps failing for a moment is made again: the first pause, the longest,
// and how long it may go on failing in all, about as long as a machine takes to restart.
const (
	firstPause = time.Second
	lastPause  = 30 * time.Second
	giveUp     = 3 * time.Minute
)

// again makes call until it succeeds, fails for good, or has failed for a moment for giveUp,
// pausing between tries, each pause twice the one before. It stops at once when ctx is done.
func again[T any](ctx context.Context, call func() (T, error)) (T, error) {
	pauseFor := firstPause
	end := time.Now().Add(giveUp)
	for {
		value, err := call()
		if err == nil || ctx.Err() != nil || !transient(err) || time.Now().After(end) {
			return value, err
		}
		if pause(ctx, pauseFor) != nil {
			return value, err
		}
		pauseFor = min(2*pauseFor, lastPause)
	}
}

// transient says whether a call that failed with err may succeed when made again: the API or
// the machine did not answer, or failed by itself, as the pethost CLI judges it. A busy project
// is not: the deploy waits for what holds it (start.go).
func transient(err error) bool {
	api, ok := errors.AsType[*pethost.Error](err)
	if !ok || api.ProjectBusy != nil {
		return false
	}
	switch api.Code {
	case pethost.CodeUnavailable, pethost.CodeUnknown, pethost.CodeInternal, pethost.CodeDeadlineExceeded:
		return true
	}
	return api.Unwrap() != nil // the request did not reach the API, or its answer did not arrive
}

// code is the API's code of an answer the API gave, and 0 for none: a call that did not reach
// the API, or that succeeded.
func code(err error) pethost.Code {
	api, ok := errors.AsType[*pethost.Error](err)
	if !ok || api.Unwrap() != nil {
		return 0
	}
	return api.Code
}

// busyOf is what holds the project when err says it is busy, and nil otherwise.
func busyOf(err error) *pethost.ProjectBusy {
	if api, ok := errors.AsType[*pethost.Error](err); ok {
		return api.ProjectBusy
	}
	return nil
}

// pause waits for d, or until ctx is done, and then answers with ctx's error.
func pause(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
