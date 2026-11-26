package model

// SlipType is the kind of slip a transaction verified.
type SlipType string

const (
	SlipTypeTruemoneyP2P   SlipType = "TRUEMONEY_P2P"
	SlipTypeBankSlipVerify SlipType = "BANK_SLIP_VERIFY"
)

// TransactionStatus is the outcome of a verification.
type TransactionStatus string

const (
	TransactionStatusCompleted TransactionStatus = "COMPLETED"
	TransactionStatusFail      TransactionStatus = "FAIL"
)

// Slip2SureTransactionList is a page of verification history.
type Slip2SureTransactionList struct {
	Result     string                 `json:"result"`
	Items      []Slip2SureTransaction `json:"items"`
	Pagination Slip2SurePagination    `json:"pagination"`
}

// Slip2SureTransaction is one verification the application performed.
type Slip2SureTransaction struct {
	ID string `json:"id"`
	// CreatedAt is when the slip was scanned (UTC).
	CreatedAt Time `json:"created_at"`
	// PaidAt is when the transfer was made (UTC+7), nil for a failed scan.
	PaidAt *Time `json:"paid_at"`
	// TransferID is the bank's transfer reference, nil for a failed scan.
	TransferID *string           `json:"transfer_id"`
	Type       SlipType          `json:"type"`
	Status     TransactionStatus `json:"status"`
	Amount     float64           `json:"amount"`
	Fee        float64           `json:"fee"`
	// ErrorCode and ErrorMessage are set when Status is FAIL.
	ErrorCode    *string `json:"error_code"`
	ErrorMessage *string `json:"error_message"`
	Ref1         *string `json:"ref1"`
	Ref2         *string `json:"ref2"`
	Ref3         *string `json:"ref3"`
	// Sender and Receiver are nil when the scan failed.
	Sender   *Slip2SureTransactionParty `json:"sender"`
	Receiver *Slip2SureTransactionParty `json:"receiver"`
}

// Slip2SureTransactionParty is one side of a recorded transfer.
type Slip2SureTransactionParty struct {
	Name    *string                      `json:"name"`
	Account Slip2SureBankSlipAccountInfo `json:"account"`
	Bank    Slip2SureTransactionBank     `json:"bank"`
}

// Slip2SureTransactionBank identifies the bank behind an account.
type Slip2SureTransactionBank struct {
	Name *string `json:"name"`
	Code *string `json:"code"`
	// Proxy is the PromptPay proxy type, such as EWALLETID.
	Proxy *string `json:"proxy"`
}

// Slip2SurePagination describes which page of results was returned.
type Slip2SurePagination struct {
	// CurrentPage is zero based.
	CurrentPage int  `json:"current_page"`
	CurrentSize int  `json:"current_size"`
	TotalPage   int  `json:"total_page"`
	TotalSize   int  `json:"total_size"`
	IsEndPage   bool `json:"is_end_page"`
	IsStartPage bool `json:"is_start_page"`
	IsEmptyPage bool `json:"is_empty_page"`
}
