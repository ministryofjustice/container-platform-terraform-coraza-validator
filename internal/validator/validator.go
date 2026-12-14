package validator

// WAFValidator defines the contract used by the admission webhook
// and standalone validation CLI.
//
// Keeping consumers independent of the implementation allows us
// to replace our local Composer adapter with an upstream BOE
// validation API without rewriting the admission webhook.
type WAFValidator interface {
	Validate(config []byte) error
}
