package slip2surego

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	s2serrors "github.com/Slip2Sure/slip2sure-go/v2/errors"
	"github.com/Slip2Sure/slip2sure-go/v2/model"
	"github.com/google/uuid"
)

// Version is this SDK's version, reported in the User-Agent header.
const Version = "2.4.0"

// APIVersion is the API version this SDK is written for, sent as
// x-api-version on every request. https://docs.slip2sure.com/api-versions
const APIVersion = "2026-12-08"

const userAgent = "slip2sure-go/" + Version

// imageSignatures are the magic bytes of the formats the API accepts.
//
// Detection is done here rather than with a MIME-sniffing library because the
// API accepts only these two formats. A general sniffer pulls in HTML and XML
// tokenizers, which is a large dependency surface for a two-entry allowlist.
var imageSignatures = []struct {
	magic []byte
	mime  string
	ext   string
}{
	{[]byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}, "image/png", ".png"},
	{[]byte{0xff, 0xd8, 0xff}, "image/jpeg", ".jpg"},
}

// dataURLPrefix matches a data URL's "data:image/png;base64," preamble,
// capturing its type.
var dataURLPrefix = regexp.MustCompile(`^data:([^;,]*)(?:;[^;,]*)*,`)

// toDataURL writes a base64 image as the "data:image/<type>;base64," URL the
// API requires, whether or not encoded already is one.
//
// The type is read from the image itself, since callers often label a JPEG as
// PNG; an unrecognised image keeps the type it came with, for the API to judge.
func toDataURL(encoded string) (string, error) {
	encoded = strings.TrimSpace(encoded)
	mimeType := "image/jpeg"
	if prefix := dataURLPrefix.FindStringSubmatch(encoded); prefix != nil {
		encoded = encoded[len(prefix[0]):]
		if strings.HasPrefix(prefix[1], "image/") {
			mimeType = prefix[1]
		}
	}
	// Encoders that wrap lines are common, and the API refuses the line breaks.
	encoded = strings.Join(strings.Fields(encoded), "")

	switch {
	case encoded == "":
		return "", s2serrors.New(s2serrors.CodeValidateError, "base64 image is empty", 0)
	case strings.HasPrefix(encoded, "iVBORw0KGgo"):
		mimeType = "image/png"
	case strings.HasPrefix(encoded, "/9j/"):
		mimeType = "image/jpeg"
	}
	return "data:" + mimeType + ";base64," + encoded, nil
}

// detectImage identifies raw by its magic bytes and returns the MIME type and
// file extension to upload it under.
func detectImage(raw []byte) (mimeType, extension string, err error) {
	if len(raw) == 0 {
		return "", "", s2serrors.New(s2serrors.CodeFileRequired, "image is empty", 0)
	}

	for _, signature := range imageSignatures {
		if bytes.HasPrefix(raw, signature.magic) {
			return signature.mime, signature.ext, nil
		}
	}

	return "", "", s2serrors.New(
		s2serrors.CodeFileNotSupported,
		"file not supported (PNG/JPEG only)",
		0,
	)
}

// multipartImage builds a multipart body carrying image under the "image"
// field, plus any extra name/value fields, and returns it with the
// Content-Type to send it under.
func multipartImage(image []byte, fields ...[2]string) (body []byte, contentType string, err error) {
	mimeType, extension, err := detectImage(image)
	if err != nil {
		return nil, "", err
	}

	filename, err := uuid.NewV7()
	if err != nil {
		return nil, "", fmt.Errorf("failed to generate filename: %w", err)
	}

	buffer := &bytes.Buffer{}
	writer := multipart.NewWriter(buffer)

	// Built by hand rather than with CreateFormFile so the part carries the
	// detected Content-Type; CreateFormFile hardcodes application/octet-stream.
	header := make(map[string][]string)
	header["Content-Disposition"] = []string{
		fmt.Sprintf(`form-data; name="image"; filename="%s%s"`, filename.String(), extension),
	}
	header["Content-Type"] = []string{mimeType}

	part, err := writer.CreatePart(header)
	if err != nil {
		return nil, "", fmt.Errorf("failed to create form file: %w", err)
	}
	if _, err := part.Write(image); err != nil {
		return nil, "", fmt.Errorf("failed to write image: %w", err)
	}
	for _, field := range fields {
		if err := writer.WriteField(field[0], field[1]); err != nil {
			return nil, "", fmt.Errorf("failed to write field %s: %w", field[0], err)
		}
	}
	if err := writer.Close(); err != nil {
		return nil, "", fmt.Errorf("failed to close writer: %w", err)
	}

	return buffer.Bytes(), writer.FormDataContentType(), nil
}

// ScanOption configures one Scan* call.
type ScanOption func(*scanOptions)

type scanOptions struct {
	includeNames *bool
	validate     *model.ValidateInput
}

// IncludeNames sets whether the API reads a TrueMoney slip's sender and
// recipient names off the image (AccountFromName / AccountToName). The API
// defaults to true; pass false when the names are not needed, for a faster
// answer. Bank slips ignore it, and ScanSlipByPayload has no image to read
// them from.
func IncludeNames(include bool) ScanOption {
	return func(o *scanOptions) { o.includeNames = &include }
}

// Validate has the API compare the slip with the conditions in input. The
// outcome is in the result's ValidateResult; a slip that does not pass is not
// an error. https://docs.slip2sure.com/validate
func Validate(input model.ValidateInput) ScanOption {
	return func(o *scanOptions) { o.validate = &input }
}

// noRetryIfLost reports whether repeating a call the API may have processed
// would change its answer: the slip would be a duplicate of the first attempt.
func (o scanOptions) noRetryIfLost() bool {
	return o.validate != nil && o.validate.CheckDuplicate
}

// validateJSON is the validate conditions as JSON, or nil when there are none.
func (o scanOptions) validateJSON() (json.RawMessage, error) {
	if o.validate == nil {
		return nil, nil
	}
	raw, err := json.Marshal(*o.validate)
	if err != nil {
		var marshalErr *json.MarshalerError
		if errors.As(err, &marshalErr) {
			err = marshalErr.Unwrap()
		}
		return nil, s2serrors.New(s2serrors.CodeValidateError, err.Error(), 0)
	}
	return raw, nil
}

func applyScanOptions(opts []ScanOption) scanOptions {
	var o scanOptions
	for _, opt := range opts {
		if opt != nil {
			opt(&o)
		}
	}
	return o
}

// scanImage posts an image, with its options as form fields, to path and
// decodes the response into out.
func (cfg *Slip2SureAPI) scanImage(ctx context.Context, path string, image []byte, out any, opts ...ScanOption) error {
	o := applyScanOptions(opts)
	var fields [][2]string
	if o.includeNames != nil {
		fields = append(fields, [2]string{"include_names", strconv.FormatBool(*o.includeNames)})
	}
	validate, err := o.validateJSON()
	if err != nil {
		return err
	}
	if validate != nil {
		fields = append(fields, [2]string{"validate", string(validate)})
	}

	body, contentType, err := multipartImage(image, fields...)
	if err != nil {
		return err
	}

	return cfg.requestJSON(ctx, requestSpec{
		method:      http.MethodPost,
		path:        path,
		contentType: contentType,
		body:        body,
		auth:        authAPIKey,
		retryable:   true,

		noRetryIfLost: o.noRetryIfLost(),
	}, out)
}

// scanPayload posts a JSON {"payload": ...} body, with the options it takes,
// to path.
func (cfg *Slip2SureAPI) scanPayload(ctx context.Context, path, payload string, out any, opts ...ScanOption) error {
	o := applyScanOptions(opts)
	fields := map[string]any{"payload": payload}
	if o.includeNames != nil {
		fields["include_names"] = *o.includeNames
	}
	validate, err := o.validateJSON()
	if err != nil {
		return err
	}
	if validate != nil {
		fields["validate"] = validate
	}
	body, err := json.Marshal(fields)
	if err != nil {
		return fmt.Errorf("failed to marshal request: %w", err)
	}

	return cfg.requestJSON(ctx, requestSpec{
		method:      http.MethodPost,
		path:        path,
		contentType: "application/json",
		body:        body,
		auth:        authAPIKey,
		retryable:   true,

		noRetryIfLost: o.noRetryIfLost(),
	}, out)
}

// ScanTruemoneySlip verifies a TrueMoney Wallet slip image against the v3
// endpoint, which also returns the slip's payload and both parties' names.
//
// The image must be PNG or JPEG; its format is detected from its contents,
// not a filename.
func (cfg *Slip2SureAPI) ScanTruemoneySlip(ctx context.Context, image []byte, opts ...ScanOption) (*model.Slip2SureTruemoney, error) {
	var resp model.Slip2SureTruemoney
	if err := cfg.scanImage(ctx, "/truemoney/v3/verifyByFile", image, &resp, opts...); err != nil {
		return nil, err
	}
	return &resp, nil
}

// ScanTruemoneySlipV1 verifies a TrueMoney Wallet slip image against the v1
// endpoint.
//
// Deprecated: use ScanTruemoneySlip, which calls v3. v1 omits Payload,
// AccountFromName and AccountToName.
func (cfg *Slip2SureAPI) ScanTruemoneySlipV1(ctx context.Context, image []byte) (*model.Slip2SureTruemoney, error) {
	var resp model.Slip2SureTruemoney
	if err := cfg.scanImage(ctx, "/truemoney/v1/verify", image, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// ScanBankSlipByPayload verifies a bank slip from the payload encoded in its
// QR code.
func (cfg *Slip2SureAPI) ScanBankSlipByPayload(ctx context.Context, payload string, opts ...ScanOption) (*model.Slip2SureBankSlip, error) {
	if payload == "" {
		return nil, s2serrors.New(s2serrors.CodeValidateError, "payload is empty", 0)
	}

	var resp model.Slip2SureBankSlip
	if err := cfg.scanPayload(ctx, "/bank/v0/verifyByPayload", payload, &resp, opts...); err != nil {
		return nil, err
	}
	return &resp, nil
}

// ScanBankSlipByFile verifies a bank slip from its image, for when the QR
// code has not been decoded yet.
//
// The image must be PNG or JPEG; its format is detected from its contents,
// not a filename.
func (cfg *Slip2SureAPI) ScanBankSlipByFile(ctx context.Context, image []byte, opts ...ScanOption) (*model.Slip2SureBankSlip, error) {
	var resp model.Slip2SureBankSlip
	if err := cfg.scanImage(ctx, "/bank/v0/verifyByFile", image, &resp, opts...); err != nil {
		return nil, err
	}
	return &resp, nil
}

// ScanBankSlipByBase64 verifies a bank slip from a base64 encoded image.
//
// With or without a "data:image/png;base64," prefix; the API needs one, so it
// is added when missing.
func (cfg *Slip2SureAPI) ScanBankSlipByBase64(ctx context.Context, encoded string, opts ...ScanOption) (*model.Slip2SureBankSlip, error) {
	payload, err := toDataURL(encoded)
	if err != nil {
		return nil, err
	}

	var resp model.Slip2SureBankSlip
	if err := cfg.scanPayload(ctx, "/bank/v0/verifyByBase64", payload, &resp, opts...); err != nil {
		return nil, err
	}
	return &resp, nil
}

// ScanBankSlipByImage verifies a bank slip by base64 encoding image and
// sending it to the base64 endpoint.
//
// Prefer ScanBankSlipByFile, which uploads the bytes directly and avoids the
// roughly one third size increase of base64. This exists for callers whose
// infrastructure cannot send multipart bodies.
func (cfg *Slip2SureAPI) ScanBankSlipByImage(ctx context.Context, image []byte, opts ...ScanOption) (*model.Slip2SureBankSlip, error) {
	if _, _, err := detectImage(image); err != nil {
		return nil, err
	}
	return cfg.ScanBankSlipByBase64(ctx, base64.StdEncoding.EncodeToString(image), opts...)
}

// ScanSlipByFile verifies a slip image of either kind: the server reads its
// QR code and decides whether it is a bank slip or a TrueMoney Wallet slip.
// Switch on the result's Kind to read Bank or Truemoney.
//
// The image must be PNG or JPEG; its format is detected from its contents,
// not a filename. A slip that is neither kind fails with SLIP_INVALID.
// IncludeNames controls whether a TrueMoney slip's names are read.
func (cfg *Slip2SureAPI) ScanSlipByFile(ctx context.Context, image []byte, opts ...ScanOption) (*model.Slip2SureSlip, error) {
	var resp model.Slip2SureSlip
	if err := cfg.scanImage(ctx, "/slip/v1/verifyByFile", image, &resp, opts...); err != nil {
		return nil, err
	}
	return &resp, nil
}

// ScanSlipByPayload verifies a slip of either kind from the payload encoded
// in its QR code. A payload that is neither kind fails with SLIP_INVALID.
func (cfg *Slip2SureAPI) ScanSlipByPayload(ctx context.Context, payload string, opts ...ScanOption) (*model.Slip2SureSlip, error) {
	if payload == "" {
		return nil, s2serrors.New(s2serrors.CodeValidateError, "payload is empty", 0)
	}

	var resp model.Slip2SureSlip
	if err := cfg.scanPayload(ctx, "/slip/v1/verifyByPayload", payload, &resp, opts...); err != nil {
		return nil, err
	}
	return &resp, nil
}

// ScanSlipByBase64 verifies a slip of either kind from a base64 encoded
// image.
//
// With or without a "data:image/png;base64," prefix; the API needs one, so it
// is added when missing. IncludeNames controls whether a TrueMoney slip's
// names are read.
func (cfg *Slip2SureAPI) ScanSlipByBase64(ctx context.Context, encoded string, opts ...ScanOption) (*model.Slip2SureSlip, error) {
	payload, err := toDataURL(encoded)
	if err != nil {
		return nil, err
	}

	var resp model.Slip2SureSlip
	if err := cfg.scanPayload(ctx, "/slip/v1/verifyByBase64", payload, &resp, opts...); err != nil {
		return nil, err
	}
	return &resp, nil
}

// ScanSlipByImage verifies a slip of either kind by base64 encoding image and
// sending it to the base64 endpoint.
//
// Prefer ScanSlipByFile, which uploads the bytes directly and avoids the
// roughly one third size increase of base64. This exists for callers whose
// infrastructure cannot send multipart bodies.
func (cfg *Slip2SureAPI) ScanSlipByImage(ctx context.Context, image []byte, opts ...ScanOption) (*model.Slip2SureSlip, error) {
	if _, _, err := detectImage(image); err != nil {
		return nil, err
	}
	return cfg.ScanSlipByBase64(ctx, base64.StdEncoding.EncodeToString(image), opts...)
}
