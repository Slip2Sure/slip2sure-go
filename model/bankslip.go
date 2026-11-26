package model

// Slip2SureBankSlip is the response of a bank slip verification.
type Slip2SureBankSlip struct {
	Slip2SureBase
	Info Slip2SureBankSlipInfo `json:"info"`
}

// Slip2SureBankSlipInfo describes a verified bank transfer.
//
// Monetary fields are float64 because Thai amounts carry satang: an amount of
// 100.50 would be truncated to 100 by an integer type.
type Slip2SureBankSlipInfo struct {
	Payload           string                   `json:"payload"`
	TransRef          string                   `json:"transRef"`
	Ref1              *string                  `json:"ref1"`
	Ref2              *string                  `json:"ref2"`
	Ref3              *string                  `json:"ref3"`
	TransDate         string                   `json:"transDate"`
	TransTime         string                   `json:"transTime"`
	TransDateTime     Time                     `json:"transDateTime"`
	Sender            Slip2SureBankSlipAccount `json:"sender"`
	Receiver          Slip2SureBankSlipAccount `json:"receiver"`
	Amount            float64                  `json:"amount"`
	TransFeeAmount    float64                  `json:"transFeeAmount"`
	PaidLocalAmount   float64                  `json:"paidLocalAmount"`
	PaidLocalCurrency string                   `json:"paidLocalCurrency"`
	CountryCode       string                   `json:"countryCode"`
	ToMerchantID      string                   `json:"toMerchantId"`
}

// Slip2SureBankSlipAccount is one side of a transfer.
type Slip2SureBankSlipAccount struct {
	DisplayName string `json:"displayName"`
	// Name is the account holder's name when the bank discloses it.
	Name *string `json:"name"`
	// Proxy is the PromptPay proxy the transfer was addressed to, typed
	// NATID, MSISDN, EWALLETID or BILLERID.
	Proxy Slip2SureBankSlipAccountInfo `json:"proxy"`
	// Account is the underlying bank account, typed BANKAC.
	Account Slip2SureBankSlipAccountInfo `json:"account"`
}

// Slip2SureBankSlipAccountInfo is a typed account identifier. Both fields are
// pointers because a slip carries either a proxy or an account, not both.
type Slip2SureBankSlipAccountInfo struct {
	Type  *string `json:"type"`
	Value *string `json:"value"`
}
