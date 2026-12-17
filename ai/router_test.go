package ai

import (
	"context"
)

type nameOnly string

func (n nameOnly) Name() string { return string(n) }
func (nameOnly) Complete(context.Context, *Request) (*Response, error) {
	return &Response{}, nil
}

func (nameOnly) Stream(context.Context, *Request, func(Chunk) error) (*Response, error) {
	return &Response{}, nil
}

const (
	RolePlanner   = "planner"
	RoleExtractor = "extractor"
	RoleWriter    = "writer"
)
