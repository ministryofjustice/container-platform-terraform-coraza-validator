package validator

import (
	"errors"
	"testing"
	"time"
)

// blockingValidator simulates an expensive WAF compilation.
type blockingValidator struct {
	started chan struct{}
	release chan struct{}
}

func (v *blockingValidator) Validate(_ []byte) error {
	v.started <- struct{}{}
	<-v.release
	return nil
}

type errorValidator struct {
	err error
}

func (v *errorValidator) Validate(_ []byte) error {
	return v.err
}

func TestLimitedValidatorConcurrency(t *testing.T) {
	underlying := &blockingValidator{
		started: make(chan struct{}, 2),
		release: make(chan struct{}),
	}

	// Ensure blocked goroutines can exit if the test fails.
	defer close(underlying.release)

	v := NewLimitedValidator(underlying, 2)
	results := make(chan error, 2)

	// Occupy both available compilation slots.
	for i := 0; i < 2; i++ {
		go func() {
			results <- v.Validate([]byte(`{}`))
		}()
	}

	for i := 0; i < 2; i++ {
		select {
		case <-underlying.started:
		case <-time.After(2 * time.Second):
			t.Fatal("validation did not start")
		}
	}

	// Additional work must be rejected immediately.
	if err := v.Validate([]byte(`{}`)); !errors.Is(
		err,
		ErrValidatorBusy,
	) {
		t.Fatalf("expected ErrValidatorBusy, got %v", err)
	}

	// Release one compilation slot.
	select {
	case underlying.release <- struct{}{}:
	case <-time.After(2 * time.Second):
		t.Fatal("could not release validation")
	}

	select {
	case err := <-results:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("validation did not finish")
	}

	// Confirm the released slot can be reused.
	go func() {
		results <- v.Validate([]byte(`{}`))
	}()

	select {
	case <-underlying.started:
	case <-time.After(2 * time.Second):
		t.Fatal("released slot was not reused")
	}

	// Release the remaining two compilations.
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
				t.Fatal(err)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("validation did not finish")
		}
	}
}

func TestLimitedValidatorReleasesSlotOnError(t *testing.T) {
	expectedErr := errors.New("invalid WAF configuration")

	v := NewLimitedValidator(
		&errorValidator{err: expectedErr},
		1,
	)

	// Failed validation must not permanently occupy a slot.
	for i := 0; i < 2; i++ {
		if err := v.Validate([]byte(`{}`)); !errors.Is(
			err,
			expectedErr,
		) {
			t.Fatalf("unexpected error: %v", err)
		}
	}
}
