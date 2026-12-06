// Package errors defines the error type returned by the Slip2Sure API and
// sentinel values for every documented error code.
//
// Every failure coming back from the API is a *Error carrying the server's
// error code, its human readable message and the HTTP status code. Compare
// against the sentinels with errors.Is, which matches on Code alone:
//
//	if errors.Is(err, s2serrors.CREDIT_INSUFFICIENT) { ... }
package errors

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Code is a Slip2Sure error code as returned in the "result" field.
type Code string

// Error codes documented at https://app.slip2sure.com/user/api/docs/errorcode
//
// CodeCreditInsufficient keeps the misspelled wire value ("CREDIT_INSUFFIENCT")
// that the API actually sends.
const (
	CodeInvalidHeader       Code = "INVALID_HEADER"
	CodeUnauthorized        Code = "UNAUTHORIZED"
	CodeIPNotAllowed        Code = "IP_NOT_ALLOWED"
	CodeValidateError       Code = "VALIDATE_ERROR"
	CodeApplicationLocked   Code = "APPLICATION_LOCKED"
	CodeCreditInsufficient  Code = "CREDIT_INSUFFIENCT"
	CodeFileRequired        Code = "FILE_REQUIRED"
	CodeFileTooLarge        Code = "FILE_TOO_LARGE"
	CodeFileNotSupported    Code = "FILE_NOT_SUPPORTED"
	CodeSlipNotExist        Code = "SLIP_NOT_EXIST"
	CodeSlipQRCodeNotExist  Code = "SLIP_QRCODE_NOT_EXIST"
	CodeSlipBBLPending      Code = "SLIP_BBL_PENDING"
	CodeSlipInvalid         Code = "SLIP_INVALID"
	CodeTransactionNotExist Code = "TRANSACTION_NOT_EXIST"
	CodeServerError         Code = "SERVER_ERROR"
	CodeServiceError        Code = "SERVICE_ERROR"
	CodeServiceTimeout      Code = "SERVICE_TIMEOUT"
	CodeUnknownError        Code = "UNKNOWN_ERROR"
)

// Error is an error returned by the Slip2Sure API.
type Error struct {
	// Code is the API error code, taken from the response's "result" field.
	Code Code
	// Message is the human readable description sent by the API.
	Message string
	// StatusCode is the HTTP status code of the response, or 0 when the
	// error was produced client side.
	StatusCode int
}

func (e *Error) Error() string {
	if e.Message == "" {
		return fmt.Sprintf("slip2sure: %s", e.Code)
	}
	return fmt.Sprintf("slip2sure: [%s] %s", e.Code, e.Message)
}

// Is reports whether target is an *Error with the same Code, so that a
// sentinel matches any error carrying that code regardless of its message or
// status. It makes errors.Is work as users expect.
func (e *Error) Is(target error) bool {
	t, ok := target.(*Error)
	return ok && t.Code == e.Code
}

// Sentinel errors, one per documented code. Match them with errors.Is.
var (
	INVALID_HEADER        = &Error{Code: CodeInvalidHeader, Message: "invalid header"}
	UNAUTHORIZED          = &Error{Code: CodeUnauthorized, Message: "unauthorized"}
	IP_NOT_ALLOWED        = &Error{Code: CodeIPNotAllowed, Message: "your IP is not whitelisted for this application"}
	VALIDATE_ERROR        = &Error{Code: CodeValidateError, Message: "validate field error"}
	APPLICATION_LOCKED    = &Error{Code: CodeApplicationLocked, Message: "application has been locked"}
	FILE_REQUIRED         = &Error{Code: CodeFileRequired, Message: "file required"}
	FILE_TOO_LARGE        = &Error{Code: CodeFileTooLarge, Message: "file too large"}
	FILE_NOT_SUPPORTED    = &Error{Code: CodeFileNotSupported, Message: "file not supported (PNG/JPEG only)"}
	SLIP_NOT_EXIST        = &Error{Code: CodeSlipNotExist, Message: "slip not exist"}
	SLIP_QRCODE_NOT_EXIST = &Error{Code: CodeSlipQRCodeNotExist, Message: "no QR code found in the slip"}
	SLIP_BBL_PENDING      = &Error{Code: CodeSlipBBLPending, Message: "slip is still pending confirmation (Bangkok Bank); retry in 2-3 minutes"}
	SLIP_INVALID          = &Error{Code: CodeSlipInvalid, Message: "slip is neither a bank slip nor a TrueMoney Wallet slip"}
	TRANSACTION_NOT_EXIST = &Error{Code: CodeTransactionNotExist, Message: "transaction not exist"}
	SERVER_ERROR          = &Error{Code: CodeServerError, Message: "server error"}
	SERVICE_ERROR         = &Error{Code: CodeServiceError, Message: "service error"}
	SERVICE_TIMEOUT       = &Error{Code: CodeServiceTimeout, Message: "service timeout"}
	UNKNOWN_ERROR         = &Error{Code: CodeUnknownError, Message: "unknown error"}

	// CREDIT_INSUFFICIENT is the correctly spelled name. CREDIT_INSUFFIENCT
	// is kept as an alias because that is the spelling the API uses and the
	// name earlier versions of this SDK exported.
	CREDIT_INSUFFICIENT = &Error{Code: CodeCreditInsufficient, Message: "credit is insufficient"}
	CREDIT_INSUFFIENCT  = CREDIT_INSUFFICIENT
)

// New builds an *Error for code with the given message and HTTP status.
func New(code Code, message string, statusCode int) *Error {
	return &Error{Code: code, Message: message, StatusCode: statusCode}
}

// Parse turns an error response body into an *Error. Unlike a fixed switch it
// preserves the server's message and passes through codes this SDK predates,
// and it degrades gracefully when the body is not the expected JSON (an HTML
// error page from a proxy, for example).
func Parse(raw []byte, statusCode int) *Error {
	var payload struct {
		Result  string `json:"result"`
		Message string `json:"message"`
	}

	if err := json.Unmarshal(raw, &payload); err != nil || payload.Result == "" {
		return &Error{
			Code:       CodeUnknownError,
			Message:    unparsableMessage(raw, statusCode),
			StatusCode: statusCode,
		}
	}

	return &Error{
		Code:       Code(payload.Result),
		Message:    payload.Message,
		StatusCode: statusCode,
	}
}

// unparsableMessage describes a body that is not a Slip2Sure error envelope,
// keeping a short excerpt so the cause stays diagnosable.
func unparsableMessage(raw []byte, statusCode int) string {
	excerpt := strings.TrimSpace(string(raw))
	if excerpt == "" {
		return fmt.Sprintf("HTTP %d with empty body", statusCode)
	}
	const maxExcerpt = 200
	if len(excerpt) > maxExcerpt {
		excerpt = excerpt[:maxExcerpt] + "..."
	}
	return fmt.Sprintf("HTTP %d: %s", statusCode, excerpt)
}
