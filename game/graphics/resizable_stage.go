package graphics

import "errors"

var errResourceAllocationFailed = errors.New("graphics resource allocation failed")

type resizableStage interface {
	PrepareResize(width, height uint32) error
	CommitResize()
	AbortResize()
}
