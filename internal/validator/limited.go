package validator

import (
	"context"
	"errors"
)

// ErrValidatorBusy indicates temporary worker saturation.
var ErrValidatorBusy = errors.New(
	"validator busy: retry the request",
)

// LimitedValidator bounds the number of simultaneous
// WAF compilation operations.
type LimitedValidator struct {
	validator WAFValidator
	slots     chan struct{}
}

var _ WAFValidator = (*LimitedValidator)(nil)

// NewLimitedValidator wraps an existing validator with
// a concurrency limit.
func NewLimitedValidator(
	v WAFValidator,
	maxConcurrent int,
) *LimitedValidator {
	if maxConcurrent < 1 {
		maxConcurrent = 1
	}

	return &LimitedValidator{
		validator: v,
		slots:     make(chan struct{}, maxConcurrent),
	}
}

// Validate acquires a compilation slot before invoking
// the underlying validation implementation.
func (v *LimitedValidator) Validate(
	ctx context.Context,
	config []byte,
) error {
	// Do not acquire a slot for an already cancelled request.
	if err := ctx.Err(); err != nil {
		return err
	}

	select {
	case v.slots <- struct{}{}:

		// Always release the slot, including when compilation
		// fails or the request is cancelled.
		defer func() {
			<-v.slots
		}()

		return v.validator.Validate(ctx, config)

	default:
		// Avoid creating an unbounded queue of expensive
		// compilation requests.
		return ErrValidatorBusy
	}
}
