package model

import (
	"encoding/json"
	"errors"
	"time"
)

// AmountOp is how a slip's amount is compared.
type AmountOp string

const (
	AmountOpGreater AmountOp = "gt"
	AmountOpLess    AmountOp = "lt"
	AmountOpAtLeast AmountOp = "gte"
	AmountOpAtMost  AmountOp = "lte"
	AmountOpEqual   AmountOp = "eq"
)

// ValidateAmount compares a slip's amount with Value, in baht.
type ValidateAmount struct {
	Op    AmountOp `json:"op"`
	Value float64  `json:"value"`
}

// AmountEqual is the condition that a slip is for exactly value baht.
func AmountEqual(value float64) *ValidateAmount {
	return &ValidateAmount{Op: AmountOpEqual, Value: value}
}

// AmountAtLeast is the condition that a slip is for value baht or more.
func AmountAtLeast(value float64) *ValidateAmount {
	return &ValidateAmount{Op: AmountOpAtLeast, Value: value}
}

// ValidatePromptPayType is the type of a PromptPay id.
type ValidatePromptPayType string

const (
	// ValidatePromptPayPhone is a phone number, 10 digits.
	ValidatePromptPayPhone ValidatePromptPayType = "MSISDN"
	// ValidatePromptPayNationalID is a national id, 13 digits.
	ValidatePromptPayNationalID ValidatePromptPayType = "NATID"
	// ValidatePromptPayEwallet is an e-Wallet id, 15 digits.
	ValidatePromptPayEwallet ValidatePromptPayType = "EWALLETID"
)

// ValidatePromptPay is a PromptPay id. Type may be left empty when Value is
// the whole id; it is needed to compare only the last digits.
type ValidatePromptPay struct {
	Type  ValidatePromptPayType `json:"type,omitempty"`
	Value string                `json:"value"`
}

// ValidateReceiver is one acceptable receiver. Every field the slip shows must
// match, and at least one number or ref of those given.
//
// x or * may stand for hidden digits. Do not rely on Name alone: a slip shows
// only the first letter of the surname.
type ValidateReceiver struct {
	// Account is a bank account number.
	Account   string             `json:"account,omitempty"`
	PromptPay *ValidatePromptPay `json:"promptpay,omitempty"`
	// Mobile is a TrueMoney Wallet phone number, 10 digits.
	Mobile string `json:"mobile,omitempty"`
	Ref1   string `json:"ref1,omitempty"`
	Ref2   string `json:"ref2,omitempty"`
	Ref3   string `json:"ref3,omitempty"`
	// Name holds up to 10 spellings of the receiver's name.
	Name []string `json:"name,omitempty"`
	// Bank is a bank code ("004") or short name ("KBANK"); it needs another
	// field with it.
	Bank string `json:"bank,omitempty"`
}

// ValidateInput holds the conditions the API compares with a slip. A nil or
// zero field is not checked, and at least one is needed.
//
// It only reports, in ValidateResult: a slip that does not pass is still a
// successful, charged answer. https://docs.slip2sure.com/validate
type ValidateInput struct {
	// Amount is the amount asked for, such as AmountEqual(100).
	Amount *ValidateAmount
	// MaxAge refuses a transfer older than this. Set it or Since, not both.
	MaxAge time.Duration
	// Since refuses a transfer made before this time, such as when the order
	// was created. A pointer to a zero time is an error, not "unchecked".
	Since *time.Time
	// Receivers holds up to 10 acceptable receivers; matching any one passes.
	Receivers []ValidateReceiver
	// CheckDuplicate fails a slip this application already verified; unlike
	// IsExist, other applications do not count.
	//
	// With it on, the SDK does not retry a call whose answer was lost (a
	// connection error, 408, 502, 504): the first attempt may have been
	// verified, and the second would then report a new slip as a duplicate.
	CheckDuplicate bool
}

// MarshalJSON writes the conditions as the API takes them.
func (v ValidateInput) MarshalJSON() ([]byte, error) {
	out := map[string]any{}
	if v.Amount != nil {
		out["amount"] = v.Amount
	}
	if v.MaxAge != 0 && v.Since != nil {
		return nil, errors.New("validate: set MaxAge or Since, not both")
	}
	if v.MaxAge != 0 {
		out["max_age"] = v.MaxAge.Minutes()
	}
	if v.Since != nil {
		if v.Since.IsZero() {
			return nil, errors.New("validate: Since is the zero time")
		}
		out["max_age"] = v.Since.Format(time.RFC3339Nano)
	}
	// An empty list that is not nil is sent, for the API to refuse: leaving
	// it out would pass a slip paid to anyone.
	if v.Receivers != nil {
		out["receivers"] = v.Receivers
	}
	if v.CheckDuplicate {
		out["check_duplicate"] = true
	}
	return json.Marshal(out)
}

// ValidateFailure is a condition a slip did not meet.
type ValidateFailure string

const (
	ValidateFailureAmount    ValidateFailure = "amount"
	ValidateFailureMaxAge    ValidateFailure = "max_age"
	ValidateFailureReceiver  ValidateFailure = "receiver"
	ValidateFailureDuplicate ValidateFailure = "duplicate"
)

// Slip2SureValidateResult is the outcome of a call's ValidateInput.
type Slip2SureValidateResult struct {
	// Passed reports whether every condition sent was met.
	Passed bool `json:"passed"`
	// Failed lists the conditions that were not met.
	Failed []ValidateFailure `json:"failed"`
	// ReceiverIndex is the index in Receivers of the first that matched, or
	// nil.
	ReceiverIndex *int `json:"receiver_index"`
	// IsDuplicate reports whether this application verified the slip before;
	// nil unless CheckDuplicate was on.
	IsDuplicate *bool `json:"is_duplicate"`
}
