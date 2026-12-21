package validator

import "context"

// WAFValidator defines the contract shared by the admission
// webhook, validation worker and standalone CLI.
//
// Passing a context allows callers to enforce an overall
// validation deadline and propagate request cancellation.
type WAFValidator interface {
	Validate(ctx context.Context, config []byte) error
}
