package model

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// SlipKind is the kind of slip the auto-detect endpoints recognised.
type SlipKind string

// Slip kinds returned by the auto-detect endpoints. A kind this SDK predates
// is kept as is in Slip2SureSlip.Kind rather than rejected.
const (
	// SlipKindBank is a Thai bank transfer slip; Slip2SureSlip.Bank is set.
	SlipKindBank SlipKind = "bank"
	// SlipKindTruemoney is a TrueMoney Wallet P2P slip;
	// Slip2SureSlip.Truemoney is set.
	SlipKindTruemoney SlipKind = "truemoney"
	// SlipKindUnknown is listed by the API schema but never returned with a
	// successful response: a slip that is neither kind fails with
	// SLIP_INVALID instead.
	SlipKindUnknown SlipKind = "unknown"
)

// Slip2SureSlip is the response of an auto-detect slip verification, where
// the server decides from the slip's QR code whether it is a bank slip or a
// TrueMoney Wallet slip.
//
// Exactly one of Bank and Truemoney is non-nil for the known kinds; switch on
// Kind to tell which. The credit charged depends on the kind.
type Slip2SureSlip struct {
	Slip2SureBase
	Kind SlipKind `json:"kind"`
	// Info is the undecoded info object, kept so that a kind this SDK
	// predates can still be read by the caller.
	Info json.RawMessage `json:"info"`

	// Bank is the decoded info when Kind is SlipKindBank.
	Bank *Slip2SureBankSlipInfo `json:"-"`
	// Truemoney is the decoded info when Kind is SlipKindTruemoney. It has
	// the shape of the TrueMoney v2 endpoint's info.
	Truemoney *Slip2SureTruemoneyInfo `json:"-"`
}

// UnmarshalJSON decodes the response and then decodes info into Bank or
// Truemoney according to kind.
func (s *Slip2SureSlip) UnmarshalJSON(data []byte) error {
	// The alias drops this method so the plain decode does not recurse.
	type plain Slip2SureSlip
	var decoded plain
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	*s = Slip2SureSlip(decoded)
	s.Bank, s.Truemoney = nil, nil

	info := bytes.TrimSpace(s.Info)
	if len(info) == 0 || bytes.Equal(info, []byte("null")) {
		return nil
	}

	switch s.Kind {
	case SlipKindBank:
		var bank Slip2SureBankSlipInfo
		if err := json.Unmarshal(info, &bank); err != nil {
			return fmt.Errorf("decode bank slip info: %w", err)
		}
		s.Bank = &bank
	case SlipKindTruemoney:
		var truemoney Slip2SureTruemoneyInfo
		if err := json.Unmarshal(info, &truemoney); err != nil {
			return fmt.Errorf("decode truemoney slip info: %w", err)
		}
		s.Truemoney = &truemoney
	}
	return nil
}
