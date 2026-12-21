package validator

import (
	"context"
	"errors"
	"testing"
	"time"
)

// blockingValidator simulates an expensive compilation.
//
// The test controls when validation starts and when it
// is permitted to finish.
type blockingValidator struct {
	started chan struct{}
	release chan struct{}
}

func (v *blockingValidator) Validate(
	ctx context.Context,
	_ []byte,
) error {
	// Notify the test that a compilation slot is occupied.
	select {
	case v.started <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}

	// Wait for the test to release the compilation or
	// for the validation context to be cancelled.
	select {
	case <-v.release:
		return nil

	case <-ctx.Done():
		return ctx.Err()
	}
}

// errorValidator simulates a failed WAF compilation.
type errorValidator struct {
	err error
}

func (v *errorValidator) Validate(
	_ context.Context,
	_ []byte,
) error {
	return v.err
}

// TestLimitedValidatorConcurrency verifies that additional
// work is rejected when all compilation slots are occupied.
func TestLimitedValidatorConcurrency(t *testing.T) {
	underlying := &blockingValidator{
		started: make(chan struct{}, 2),
		release: make(chan struct{}),
	}

	ctx, cancel := context.WithCancel(
		context.Background(),
	)
	defer cancel()

	v := NewLimitedValidator(underlying, 2)

	results := make(chan error, 2)

	// Occupy both available compilation slots.
	for i := 0; i < 2; i++ {
		go func() {
			results <- v.Validate(
				ctx,
				[]byte(`{}`),
			)
		}()
	}

	// Wait until both validations have actually started.
	for i := 0; i < 2; i++ {
		select {
		case <-underlying.started:

		case <-time.After(2 * time.Second):
			t.Fatal("validation did not start")
		}
	}

	// The third request must be rejected immediately.
	err := v.Validate(ctx, []byte(`{}`))

	if !errors.Is(err, ErrValidatorBusy) {
		t.Fatalf(
			"expected ErrValidatorBusy, got %v",
			err,
		)
	}

	// Allow one compilation to finish.
	select {
	case underlying.release <- struct{}{}:

	case <-time.After(2 * time.Second):
		t.Fatal("could not release validation")
	}

	select {
	case err := <-results:
		if err != nil {
			t.Fatalf(
				"unexpected validation error: %v",
				err,
			)
		}

	case <-time.After(2 * time.Second):
		t.Fatal("validation did not finish")
	}

	// Confirm a new request can acquire the released slot.
	go func() {
		results <- v.Validate(
			ctx,
			[]byte(`{}`),
		)
	}()

	select {
	case <-underlying.started:

	case <-time.After(2 * time.Second):
		t.Fatal("released slot was not reused")
	}

	// Release the remaining two compilation operations.
	for i := 0; i < 2; i++ {
		select {
		case underlying.release <- struct{}{}:

		case <-time.After(2 * time.Second):
			t.Fatal("could not release validation")
		}
	}

	for i := 0; i < 2; i++ {
		select {
		case err := <-results:
			if err != nil {
				t.Fatalf(
					"unexpected validation error: %v",
					err,
				)
			}

		case <-time.After(2 * time.Second):
			t.Fatal("validation did not finish")
		}
	}
}

// TestLimitedValidatorReleasesSlotOnError verifies that
// failed compilation does not permanently occupy a slot.
func TestLimitedValidatorReleasesSlotOnError(t *testing.T) {
	expectedErr := errors.New(
		"invalid WAF configuration",
	)

	v := NewLimitedValidator(
		&errorValidator{
			err: expectedErr,
		},
		1,
	)

	ctx := context.Background()

	// Both requests must reach the underlying validator.
	// The second must not receive ErrValidatorBusy.
	for i := 0; i < 2; i++ {
		err := v.Validate(ctx, []byte(`{}`))

		if !errors.Is(err, expectedErr) {
			t.Fatalf(
				"expected %v, got %v",
				expectedErr,
				err,
			)
		}
	}
}

// TestLimitedValidatorCancelledContext verifies that an
// already cancelled request does not acquire a slot.
func TestLimitedValidatorCancelledContext(t *testing.T) {
	underlying := &blockingValidator{
		started: make(chan struct{}, 1),
		release: make(chan struct{}),
	}

	v := NewLimitedValidator(underlying, 1)

	ctx, cancel := context.WithCancel(
		context.Background(),
	)
	cancel()

	err := v.Validate(ctx, []byte(`{}`))

	if !errors.Is(err, context.Canceled) {
		t.Fatalf(
			"expected context.Canceled, got %v",
			err,
		)
	}

	// The underlying validator must not have been invoked.
	select {
	case <-underlying.started:
		t.Fatal("cancelled request started validation")

	default:
	}
}

// TestLimitedValidatorReleasesSlotOnCancellation verifies
// that cancellation releases an occupied compilation slot.
func TestLimitedValidatorReleasesSlotOnCancellation(
	t *testing.T,
) {
	underlying := &blockingValidator{
		started: make(chan struct{}, 1),
		release: make(chan struct{}),
	}

	v := NewLimitedValidator(underlying, 1)

	ctx, cancel := context.WithCancel(
		context.Background(),
	)
	defer cancel()

	results := make(chan error, 1)

	// Start a validation that occupies the only slot.
	go func() {
		results <- v.Validate(
			ctx,
			[]byte(`{}`),
		)
	}()

	select {
	case <-underlying.started:

	case <-time.After(2 * time.Second):
		t.Fatal("validation did not start")
	}

	// Cancel the active validation.
	cancel()

	select {
	case err := <-results:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf(
				"expected context.Canceled, got %v",
				err,
			)
		}

	case <-time.After(2 * time.Second):
		t.Fatal("cancelled validation did not finish")
	}

	// Start another validation to prove that the slot
	// was released after cancellation.
	nextCtx, nextCancel := context.WithCancel(
		context.Background(),
	)
	defer nextCancel()

	go func() {
		results <- v.Validate(
			nextCtx,
			[]byte(`{}`),
		)
	}()

	select {
	case <-underlying.started:

	case <-time.After(2 * time.Second):
		t.Fatal("compilation slot was not released")
	}

	// Allow the replacement validation to complete.
	select {
	case underlying.release <- struct{}{}:

	case <-time.After(2 * time.Second):
		t.Fatal("could not release validation")
	}

	select {
	case err := <-results:
		if err != nil {
			t.Fatalf(
				"unexpected validation error: %v",
				err,
			)
		}

	case <-time.After(2 * time.Second):
		t.Fatal("validation did not finish")
	}
}
