package model

// Slip2SureErrorResponse is the API's error envelope.
//
// Deprecated: errors are returned as *errors.Error, which carries the same
// fields plus the HTTP status code. This type remains for callers that
// unmarshal error bodies themselves.
type Slip2SureErrorResponse struct {
	Result  string `json:"result"`
	Message string `json:"message"`
}
