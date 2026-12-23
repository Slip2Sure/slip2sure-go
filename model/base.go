package model

// Slip2SureCredit reports the credit balance around a verification call.
type Slip2SureCredit struct {
	// Before is the balance before this call was billed.
	Before float64 `json:"before"`
	// Usage is the amount this call cost.
	Usage float64 `json:"usage"`
	// After is the balance once this call was billed.
	After float64 `json:"after"`
}

// Slip2SureBase holds the fields every verification response carries.
type Slip2SureBase struct {
	Credit Slip2SureCredit `json:"credit"`
	// IsExist reports whether this slip had already been verified before,
	// which is how duplicate slips are detected.
	IsExist bool `json:"is_exist"`
	// ValidateResult is the outcome of the call's Validate option, or nil
	// when it had none.
	ValidateResult *Slip2SureValidateResult `json:"validate_result"`
}
