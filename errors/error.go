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
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Code is a Slip2Sure error code as returned in the "result" field.
type Code string

// Error codes documented at https://docs.slip2sure.com/error-codes
//
// The names follow API version 2026-12-08, which this SDK requests. The
// 2025-02-07 names (CodeSlipBBLPending, CodeCreditInsuffienct) stay for
// clients pinned to that version; Error.Is treats each old name and its new
// one as the same code.
const (
	CodeInvalidHeader       Code = "INVALID_HEADER"
	CodeUnauthorized        Code = "UNAUTHORIZED"
	CodeIPNotAllowed        Code = "IP_NOT_ALLOWED"
	CodeValidateError       Code = "VALIDATE_ERROR"
	CodeApplicationLocked   Code = "APPLICATION_LOCKED"
	CodeApplicationNotExist Code = "APPLICATION_NOT_EXIST"
	CodeAccountSuspended    Code = "ACCOUNT_SUSPENDED" // post-paid Partner account suspended for an overdue invoice
	CodeParameterError      Code = "PARAMETER_ERROR"
	CodeCreditLimitReached  Code = "CREDIT_LIMIT_REACHED" // post-paid Partner account used up its credit limit
	CodeCreditInsufficient  Code = "CREDIT_INSUFFICIENT"
	CodeCreditInsuffienct   Code = "CREDIT_INSUFFIENCT" // 2025-02-07 name of CodeCreditInsufficient
	CodeFileRequired        Code = "FILE_REQUIRED"
	CodeFileTooLarge        Code = "FILE_TOO_LARGE"
	CodeFileNotSupported    Code = "FILE_NOT_SUPPORTED"
	CodeSlipNotExist        Code = "SLIP_NOT_EXIST"
	CodeSlipQRCodeNotExist  Code = "SLIP_QRCODE_NOT_EXIST"
	CodeSlipPending         Code = "SLIP_PENDING"
	CodeSlipBBLPending      Code = "SLIP_BBL_PENDING" // 2025-02-07 name of CodeSlipPending
	CodeSlipInvalid         Code = "SLIP_INVALID"
	CodeTransactionNotExist Code = "TRANSACTION_NOT_EXIST"
	CodeQRNotFound          Code = "QR_NOT_FOUND"          // QR CLONE: no QR code in the image
	CodeQRNotThaiPayment    Code = "QR_NOT_THAI_PAYMENT"   // QR CLONE: not a Thai QR Payment code
	CodeQRAmountLocked      Code = "QR_AMOUNT_LOCKED"      // QR CLONE: the shop's QR already has an amount
	CodeQRCRCInvalid        Code = "QR_CRC_INVALID"        // QR CLONE: CRC mismatch, damaged or edited
	CodeQRFreeLimitReached  Code = "QR_FREE_LIMIT_REACHED" // today's free QR codes are used up; Details has limit, reset_at
	CodeQRNotExist          Code = "QR_NOT_EXIST"          // DisableQrLink: no such link in the application
	CodeRateLimited         Code = "RATE_LIMITED"          // too many QR requests this minute; wait RetryAfter
	CodeServerError         Code = "SERVER_ERROR"
	CodeServiceError        Code = "SERVICE_ERROR"
	CodeServiceTimeout      Code = "SERVICE_TIMEOUT"
	CodeUnknownError        Code = "UNKNOWN_ERROR"
)

// renamed maps the API version 2025-02-07 names to the current ones.
var renamed = map[Code]Code{
	CodeSlipBBLPending:    CodeSlipPending,
	CodeCreditInsuffienct: CodeCreditInsufficient,
}

// Canonical returns the current name of code, whichever API version sent it.
func Canonical(code Code) Code {
	if current, ok := renamed[code]; ok {
		return current
	}
	return code
}

// Error is an error returned by the Slip2Sure API.
type Error struct {
	// Code is the API error code, taken from the response's "result" field.
	Code Code
	// Message is the human readable description sent by the API.
	Message string
	// StatusCode is the HTTP status code of the response, or 0 when the
	// error was produced client side.
	StatusCode int
	// Details holds every other field of the error body. For SLIP_PENDING:
	// charged, retry_after, next_check_at, checks_left and, for bank slips,
	// bank_code.
	Details map[string]any
	// RetryAfter is how long to wait before sending the slip again, from the
	// body's retry_after or the Retry-After header; zero when neither is set.
	RetryAfter time.Duration
	// APIVersion is the API version that answered (x-api-version header).
	APIVersion string
}

// IsPending reports whether the bank or TrueMoney has not confirmed the slip
// yet. The SDK does not retry it: wait RetryAfter and send the slip again.
func (e *Error) IsPending() bool {
	return Canonical(e.Code) == CodeSlipPending
}

func (e *Error) Error() string {
	if e.Message == "" {
		return fmt.Sprintf("slip2sure: %s", e.Code)
	}
	return fmt.Sprintf("slip2sure: [%s] %s", e.Code, e.Message)
}

// Is reports whether target is an *Error with the same Code, so that a
// sentinel matches any error carrying that code regardless of its message or
// status. A code renamed between API versions matches under either name, so
// errors.Is(err, SLIP_PENDING) also matches SLIP_BBL_PENDING.
func (e *Error) Is(target error) bool {
	t, ok := target.(*Error)
	return ok && Canonical(t.Code) == Canonical(e.Code)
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
	SLIP_PENDING          = &Error{Code: CodeSlipPending, Message: "the bank or TrueMoney has not confirmed the transfer yet; retry after RetryAfter"}
	SLIP_BBL_PENDING      = &Error{Code: CodeSlipBBLPending, Message: "the bank or TrueMoney has not confirmed the transfer yet; retry after RetryAfter"}
	SLIP_INVALID          = &Error{Code: CodeSlipInvalid, Message: "slip is neither a bank slip nor a TrueMoney Wallet slip"}
	TRANSACTION_NOT_EXIST = &Error{Code: CodeTransactionNotExist, Message: "transaction not exist"}
	APPLICATION_NOT_EXIST = &Error{Code: CodeApplicationNotExist, Message: "application not exist"}
	ACCOUNT_SUSPENDED     = &Error{Code: CodeAccountSuspended, Message: "account suspended for an overdue invoice"}
	PARAMETER_ERROR       = &Error{Code: CodeParameterError, Message: "parameter error"}
	CREDIT_LIMIT_REACHED  = &Error{Code: CodeCreditLimitReached, Message: "post-paid credit limit reached"}
	QR_NOT_FOUND          = &Error{Code: CodeQRNotFound, Message: "no QR code found in the image"}
	QR_NOT_THAI_PAYMENT   = &Error{Code: CodeQRNotThaiPayment, Message: "QR code is not a Thai QR Payment code"}
	QR_AMOUNT_LOCKED      = &Error{Code: CodeQRAmountLocked, Message: "QR code already has an amount"}
	QR_CRC_INVALID        = &Error{Code: CodeQRCRCInvalid, Message: "QR code CRC does not match"}
	QR_FREE_LIMIT_REACHED = &Error{Code: CodeQRFreeLimitReached, Message: "free QR codes for today are used up"}
	QR_NOT_EXIST          = &Error{Code: CodeQRNotExist, Message: "QR link not exist"}
	RATE_LIMITED          = &Error{Code: CodeRateLimited, Message: "too many requests; retry after RetryAfter"}
	SERVER_ERROR          = &Error{Code: CodeServerError, Message: "server error"}
	SERVICE_ERROR         = &Error{Code: CodeServiceError, Message: "service error"}
	SERVICE_TIMEOUT       = &Error{Code: CodeServiceTimeout, Message: "service timeout"}
	UNKNOWN_ERROR         = &Error{Code: CodeUnknownError, Message: "unknown error"}

	// CREDIT_INSUFFICIENT is the current name. CREDIT_INSUFFIENCT is kept as
	// an alias for the API version 2025-02-07 spelling; both match either
	// wire value.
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
	return ParseResponse(raw, statusCode, nil)
}

// ParseResponse is Parse plus what the response headers add: Retry-After
// (when the body has no retry_after) and x-api-version.
func ParseResponse(raw []byte, statusCode int, header http.Header) *Error {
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

	details := map[string]any{}
	_ = json.Unmarshal(raw, &details)
	delete(details, "result")
	delete(details, "message")

	apiErr := &Error{
		Code:       Code(payload.Result),
		Message:    payload.Message,
		StatusCode: statusCode,
		Details:    details,
	}
	if seconds, ok := details["retry_after"].(float64); ok && seconds >= 0 {
		apiErr.RetryAfter = time.Duration(seconds * float64(time.Second))
	} else if header != nil {
		if seconds, err := strconv.Atoi(strings.TrimSpace(header.Get("Retry-After"))); err == nil && seconds >= 0 {
			apiErr.RetryAfter = time.Duration(seconds) * time.Second
		}
	}
	if header != nil {
		apiErr.APIVersion = header.Get("x-api-version")
	}
	return apiErr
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
