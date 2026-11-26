package model

// Slip2SureTruemoney is the response of a TrueMoney Wallet slip verification.
type Slip2SureTruemoney struct {
	Slip2SureBase
	Info Slip2SureTruemoneyInfo `json:"info"`
}

// Slip2SureTruemoneyInfo describes a verified TrueMoney Wallet transfer.
//
// Payload, AccountFromName and AccountToName are returned by the v2 endpoint
// only, so they are empty or nil for a response from ScanTruemoneySlipV1.
type Slip2SureTruemoneyInfo struct {
	// Payload is the slip's QR code data. v2 only.
	Payload       string `json:"payload"`
	TransactionID string `json:"transaction_id"`
	PaidAt        Time   `json:"paid_at"`
	// Amount is float64 to match the bank slip models and to keep satang
	// exact, which float32 cannot do for large amounts.
	Amount float64 `json:"amount"`
	// AccountFromMobile is nil when the sender's number is withheld.
	AccountFromMobile *string `json:"account_from_mobile"`
	// AccountFromName is the sender's name. v2 only.
	AccountFromName *string `json:"account_from_name"`
	AccountToMobile string  `json:"account_to_mobile"`
	// AccountToName is the recipient's name. v2 only.
	AccountToName *string `json:"account_to_name"`
}
