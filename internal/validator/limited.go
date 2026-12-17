package validator

import "errors"

// ErrValidatorBusy identifies temporary validator saturation,
// rather than an invalid application WAF configuration.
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

// NewLimitedValidator wraps the existing validation engine
// with a configurable concurrency limit.
func NewLimitedValidator(
	v WAFValidator,
	maxConcurrent int,
) *LimitedValidator {
	if maxConcurrent < 1 {
		maxConcurrent = 1
	}

	return &LimitedValidator{
		validator: v,

		// A buffered channel acts as a semaphore.
		slots: make(chan struct{}, maxConcurrent),
	}
}

func (v *LimitedValidator) Validate(config []byte) error {
	select {
	case v.slots <- struct{}{}:

		// Release the slot whether validation succeeds or fails.
		defer func() {
			<-v.slots
		}()

		return v.validator.Validate(config)

	default:
		// Avoid an unbounded queue of expensive compilations.
		return ErrValidatorBusy
	}
}
