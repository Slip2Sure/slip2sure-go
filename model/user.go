package model

// Slip2SureUserCredit is the account's remaining credit.
//
// The API sends the balance as a JSON string ("36.85"); the `,string` tag
// decodes it into a float64 so callers do not have to parse it themselves.
type Slip2SureUserCredit struct {
	Credit float64 `json:"credit,string"`
}
