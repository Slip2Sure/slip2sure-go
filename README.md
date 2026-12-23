# Slip2Sure Go
SDK for integrating with the [Slip2Sure](https://slip2sure.com) slip verification service. (Golang)

For the full API documentation, see:
- [API documentation index](https://app.slip2sure.com/user/api/docs)
- [Authentication](https://app.slip2sure.com/user/api/docs/authenticate) — Application API Key vs User API Token
- [TrueMoney slip](https://app.slip2sure.com/user/api/docs/truemoney/by-image)
- Bank slip — [by payload](https://app.slip2sure.com/user/api/docs/bankslip/by-payload), [by image](https://app.slip2sure.com/user/api/docs/bankslip/by-image), [by base64](https://app.slip2sure.com/user/api/docs/bankslip/by-base64)
- [Transactions](https://app.slip2sure.com/user/api/docs/transaction/get-all-transaction)
- [Credit balance](https://app.slip2sure.com/user/api/docs/user/credit-remaining)
- [Application management](https://app.slip2sure.com/user/api/docs/application/get-all-application)
- [Error codes](https://app.slip2sure.com/user/api/docs/errorcode)

## Install
```sh
go get github.com/Slip2Sure/slip2sure-go/v2
```

The `/v2` suffix is part of the module path, not a typo: Go requires it for
major version 2 and above, so it appears in every import too. Requires Go 1.23
or newer.

## Example
### Truemoney
```go
package main

import (
	"context"
	"log"
	"os"

	slip2surego "github.com/Slip2Sure/slip2sure-go/v2"
)

func main() {
	client := slip2surego.New("YOUR_API_KEY")

	// Or use Echo, Gin or Fiber to receive the file
	fileBytes, err := os.ReadFile("FILE_PATH")
	if err != nil {
		log.Fatalln(err)
	}

	result, err := client.ScanTruemoneySlip(context.Background(), fileBytes)
	if err != nil {
		log.Fatalln(err)
	}
	log.Printf("Amount: %.2f, paid at %s", result.Info.Amount, result.Info.PaidAt)
}
```

### Bank Slip
```go
package main

import (
	"context"
	"log"

	slip2surego "github.com/Slip2Sure/slip2sure-go/v2"
)

func main() {
	client := slip2surego.New("YOUR_API_KEY")

	result, err := client.ScanBankSlipByPayload(context.Background(), "YOUR_QR_CODE")
	if err != nil {
		log.Fatalln(err)
	}
	log.Printf("Amount: %.2f from %s", result.Info.Amount, result.Info.Sender.DisplayName)
}
```

### Auto-detect slip
When you do not know whether a customer sent a bank slip or a TrueMoney
Wallet slip, let the server decide from the slip's QR code. Exactly one of
`res.Bank` and `res.Truemoney` is set; the credit charged depends on the kind.

```go
res, err := client.ScanSlipByFile(ctx, fileBytes)
if err != nil {
	// a slip that is neither kind fails with s2serrors.SLIP_INVALID
	log.Fatalln(err)
}

switch res.Kind {
case model.SlipKindBank:
	log.Printf("Bank slip: %.2f from %s", res.Bank.Amount, res.Bank.Sender.DisplayName)
case model.SlipKindTruemoney:
	log.Printf("TrueMoney slip: %.2f, paid at %s", res.Truemoney.Amount, res.Truemoney.PaidAt)
}
```

`ScanSlipByPayload`, `ScanSlipByBase64` and `ScanSlipByImage` return the same
result from a QR payload or a base64 image.

For a TrueMoney slip sent as an image, the API reads both parties' names off
it. Pass `slip2surego.IncludeNames(false)` to `ScanSlipByFile`,
`ScanSlipByBase64` or `ScanSlipByImage` to skip that for a faster answer;
`AccountFromName` and `AccountToName` are then nil. Bank slips ignore it.

```go
res, err := client.ScanSlipByFile(ctx, fileBytes, slip2surego.IncludeNames(false))
```

## Endpoints

### Slip verification — needs the Application API Key

| Method | API |
| --- | --- |
| `ScanTruemoneySlip(ctx, image)` | `POST /truemoney/v3/verifyByFile` |
| `ScanTruemoneySlipV1(ctx, image)` | `POST /truemoney/v1/verify` (deprecated) |
| `ScanBankSlipByPayload(ctx, payload)` | `POST /bank/v0/verifyByPayload` |
| `ScanBankSlipByFile(ctx, image)` | `POST /bank/v0/verifyByFile` |
| `ScanBankSlipByBase64(ctx, encoded)` | `POST /bank/v0/verifyByBase64` |
| `ScanBankSlipByImage(ctx, image)` | same, base64 encoding the image for you |
| `ScanSlipByFile(ctx, image)` | `POST /slip/v1/verifyByFile` (auto-detect bank or TrueMoney) |
| `ScanSlipByPayload(ctx, payload)` | `POST /slip/v1/verifyByPayload` (auto-detect) |
| `ScanSlipByBase64(ctx, encoded)` | `POST /slip/v1/verifyByBase64` (auto-detect) |
| `ScanSlipByImage(ctx, image)` | same, base64 encoding the image for you |
| `GetAllTransactions(ctx, params)` | `GET /transaction/getAllTransactions` |
| `GenerateQr(ctx, input)` | `POST /qr/v1/generate` |
| `GenerateQrPng(ctx, input)` | same, returning the PNG file |
| `DisableQrLink(ctx, id)` | `DELETE /qr/v1/:id` |

### Account and management — needs the User API Token

| Method | API |
| --- | --- |
| `GetUserCredit(ctx)` | `GET /user/credit` |
| `GetApplications(ctx)` | `GET /management/application` |
| `GetApplication(ctx, appID)` | `GET /management/application/:id` |
| `CreateApplication(ctx, input)` | `POST /management/application` |
| `UpdateApplication(ctx, appID, input)` | `PUT /management/application/:id` |
| `DeleteApplication(ctx, appID)` | `DELETE /management/application/:id` |
| `GetApplicationAPIKey(ctx, appID)` | `GET /management/application/:id/api_key` |
| `RotateApplicationAPIKey(ctx, appID)` | `POST /management/application/:id/api_key/rotate` |

The two credentials are different things: the Application API Key verifies
slips, and the User API Token manages applications and reads your credit.
Configure both if you use both.

```go
client := slip2surego.New("YOUR_API_KEY",
	slip2surego.WithUserApiToken("YOUR_USER_API_TOKEN"),
)
```

### Bank slip from an image

```go
result, err := client.ScanBankSlipByFile(ctx, fileBytes)
```

### Check the amount, time, receiver and duplicates

Pass `slip2surego.Validate` to any `Scan*` method (except `ScanTruemoneySlipV1`)
and the API compares the slip with your order:

```go
slip, err := client.ScanSlipByFile(ctx, fileBytes, slip2surego.Validate(model.ValidateInput{
	Amount: model.AmountEqual(order.Total), // or model.AmountAtLeast(100)
	Since:  &order.CreatedAt,               // or MaxAge: 30 * time.Minute
	Receivers: []model.ValidateReceiver{ // any one may match
		{Account: "1234556780", Bank: "KBANK"},
		{PromptPay: &model.ValidatePromptPay{Value: "0881112222"}},
	},
	CheckDuplicate: true, // already verified by your application
}))
if err != nil {
	log.Fatalln(err)
}
if !slip.ValidateResult.Passed {
	log.Println(slip.ValidateResult.Failed) // e.g. [amount duplicate]
}
```

It only reports. A slip that does not pass is still returned without an error
and charged, so check `Passed` yourself. Without `CheckDuplicate`, `Passed` does
not mean the slip is unused. Keep `TransRef` / `TransactionID` with the order as
well: two requests for the same slip at the same moment can both say it is new.

`ValidateResult` is nil when the call had no `Validate`. When the API refuses a
condition, `apiErr.Details["fields"]` says which. All conditions:
[docs](https://docs.slip2sure.com/validate).

2.4.0 added `opts ...ScanOption` to the bank, TrueMoney and `ScanSlipByPayload`
methods. Calls compile unchanged; an interface of your own that lists these
methods needs the new parameter.

### Receiving QR codes

Generate a Thai QR Payment code for a customer to pay, optionally with the
amount filled in. It costs no credit: accounts with credit left, a top-up in
the last 30 days, or a post-paid plan are unlimited, and other accounts get 100
free a day.

```go
// PromptPay to a phone number, with the image as a data URL
qr, err := client.GenerateQr(ctx, model.QrGenerateInput{
	Type:   model.QrTypePromptPay,
	Data:   model.QrData{Phone: "0812345678"}, // or NationalID / EwalletID
	Amount: "150.00",
	Output: model.QrOutputBase64,
})
if err != nil {
	log.Fatalln(err)
}
log.Println(qr.Payload, qr.Image)
if qr.FreeRemaining != nil {
	log.Println("free QR codes left today:", *qr.FreeRemaining)
}

// A shop's existing QR code (as text, or a picture of it) with the amount added
clone, err := client.GenerateQr(ctx, model.QrGenerateInput{
	Type:   model.QrTypeClone,
	Data:   model.QrData{ImageFile: shopQRBytes}, // or Payload: "000201..."
	Amount: "150",
})

// A permanent link for <img src>, closed later with DisableQrLink
link, err := client.GenerateQr(ctx, model.QrGenerateInput{
	Type:   model.QrTypeTruemoney,
	Data:   model.QrData{Phone: "0812345678", Message: "Order #42"},
	Output: model.QrOutputURL,
})
_, err = client.DisableQrLink(ctx, link.ID)

// The image as a PNG file
qrPng, err := client.GenerateQrPng(ctx, model.QrGenerateInput{
	Type: model.QrTypeKShop,
	Data: model.QrData{ShopID: "KB000000000001"},
	Size: 512,
})
os.WriteFile("qr.png", qrPng.PNG, 0o644)
```

`Amount` is a `json.Number`, so `"150.00"` is sent exactly; leave it empty to
let the payer enter the amount. There are also `QrTypeBiller`,
`QrTypeMaeManee` and `QrTypeTungNgern`; see the
[API reference](https://docs.slip2sure.com/api/generate-qr) for which `QrData`
fields each takes. `QrOutputURL` is never retried automatically, so a gateway
error cannot leave a second live link behind.

### Transaction history

```go
page, size := 0, 50
list, err := client.GetAllTransactions(ctx, &slip2surego.TransactionListParams{
	Page:   &page,
	Size:   &size,
	Status: model.TransactionStatusCompleted,
})
for _, item := range list.Items {
	log.Printf("%s %.2f %s", item.ID, item.Amount, item.Status)
}
log.Println("last page:", list.Pagination.IsEndPage)
```

`Page` and `Size` are pointers so that page 0, the first page, is
distinguishable from leaving the filter unset. Pass `nil` params for the API's
defaults.

### Credit and applications

```go
credit, err := client.GetUserCredit(ctx) // credit.Credit is a float64
if err != nil {
	log.Fatalln(err)
}

app, err := client.CreateApplication(ctx, model.Slip2SureApplicationInput{
	Name:         "My store",
	Description:  "",
	WhitelistIPs: []string{"203.0.113.10"}, // []string{"*"} allows every IP
})
// app.APIKey is returned in full only here, so store it now.
```

## Configuration

Every option is optional; the defaults are shown in the comments.

```go
client := slip2surego.New("YOUR_API_KEY",
	slip2surego.WithTimeout(30*time.Second),    // whole call, retries included
	slip2surego.WithMaxRetries(2),              // pass a negative value to disable
	slip2surego.WithRetryBackoff(500*time.Millisecond),
	slip2surego.WithBaseURL("https://api.slip2sure.com/api/v0"),
	slip2surego.WithHTTPClient(myClient),       // your own transport or instrumentation
	slip2surego.WithAPIVersion("2026-12-08"),   // x-api-version; the default is APIVersion
)
```

### API version

Every request sends `x-api-version: 2026-12-08` (`APIVersion`), so the answer
does not depend on the version set on the application. Use
`WithAPIVersion("2025-02-07")` to keep the old error names. See
[API versions](https://docs.slip2sure.com/api-versions).

The version an application uses for requests *without* the header (other
clients, curl) is its `APIVersion`: returned by `GetApplications` /
`GetApplication` and set with `Slip2SureApplicationInput.APIVersion` in
`CreateApplication` or `UpdateApplication`.

Pass a negative `WithTimeout` to disable the timeout. Each call also takes a
`context.Context`, so a request can be cancelled or given its own deadline
independently of the client-wide timeout.

### Retries

Transient failures are retried with exponential backoff and full jitter, and a
`Retry-After` response header is honoured when present.

Only `408`, `429`, `502`, `503` and `504` are retried, along with connection
errors. `500` is deliberately **not** retried: verification costs credit, and a
request that failed after being processed could otherwise be billed twice.

With `CheckDuplicate`, only `429` and `503` are retried. After a connection
error, `408`, `502` or `504` the slip may already have been verified, and a retry
would report the customer's new slip as a duplicate. The call fails instead; if
you send the slip again, `IsDuplicate` can be true because of your own first
attempt.

`CreateApplication` and `RotateApplicationAPIKey` are never retried at all,
whatever the status: a retried gateway error could create a second application
or rotate the key twice and discard the key the first attempt returned.

## Error handling

Every API failure is an `*errors.Error` carrying the error code, the server's
message and the HTTP status. Match it with `errors.Is`, which compares on the
code alone:

```go
import (
	goerrors "errors"

	s2serrors "github.com/Slip2Sure/slip2sure-go/v2/errors"
)

result, err := client.ScanBankSlipByPayload(ctx, payload)
if err != nil {
	switch {
	case goerrors.Is(err, s2serrors.CREDIT_INSUFFICIENT):
		// out of credit
	case goerrors.Is(err, s2serrors.SLIP_PENDING):
		// not confirmed yet: retry the same slip after apiErr.RetryAfter
	case goerrors.Is(err, s2serrors.SLIP_NOT_EXIST):
		// not a real slip
	case goerrors.Is(err, s2serrors.SLIP_INVALID):
		// auto-detect: neither a bank slip nor a TrueMoney slip
	default:
		var apiErr *s2serrors.Error
		if goerrors.As(err, &apiErr) {
			log.Printf("%s: %s (HTTP %d)", apiErr.Code, apiErr.Message, apiErr.StatusCode)
		}
	}
}
```

Sentinels exist for every documented code. A code this SDK predates still
arrives intact in `apiErr.Code` rather than being flattened to `UNKNOWN_ERROR`.

API version `2026-12-08` renamed two codes: `SLIP_BBL_PENDING` → `SLIP_PENDING`
and `CREDIT_INSUFFIENCT` → `CREDIT_INSUFFICIENT`. `errors.Is` matches either
name, so `errors.Is(err, s2serrors.SLIP_PENDING)` also catches the old one.

Post-paid Partner accounts can get `ACCOUNT_SUSPENDED` (an invoice is
overdue) or `CREDIT_LIMIT_REACHED` (the credit limit is used up); neither is
charged. Generating QR codes can fail with `QR_FREE_LIMIT_REACHED` (today's
free quota is used up; `apiErr.Details` has `limit` and `reset_at`),
`RATE_LIMITED` (once the SDK's own retries run out; wait `apiErr.RetryAfter`),
or, for `QrTypeClone`, `QR_NOT_FOUND`, `QR_NOT_THAI_PAYMENT`, `QR_AMOUNT_LOCKED`
and `QR_CRC_INVALID`.

`SLIP_PENDING` (HTTP 404) is worth handling on its own: the bank or TrueMoney
has not confirmed the transfer yet, and the same slip succeeds on a later
attempt. The SDK does not retry it. Wait `apiErr.RetryAfter` and send it again;
`apiErr.Details` holds `charged`, `next_check_at`, `checks_left` and, for bank
slips, `bank_code`. `apiErr.IsPending()` is a shortcut.

## Migrating from v1

- **The import path gained a `/v2` suffix**, which Go requires for major
  version 2 and above:

  ```go
  // before
  import slip2surego "github.com/Slip2Sure/slip2sure-go"
  // after
  import slip2surego "github.com/Slip2Sure/slip2sure-go/v2"
  ```

  Because the path differs, v1 and v2 can coexist in one build, so you can
  migrate package by package rather than all at once.
- **Both methods now take a `context.Context` first.** Pass
  `context.Background()` if you have nothing more specific.
- **`New` is the preferred constructor.** The `Slip2SureAPI{ApiToken: ...}`
  struct literal still works and still picks up every default.
- **Monetary fields are `float64`.** `Amount`, `TransFeeAmount` and
  `PaidLocalAmount` on a bank slip were `int`, which silently truncated satang
  (an amount of 100.50 arrived as 100). TrueMoney's `Amount` moved from
  `float32` to `float64` to match.
- **Errors are `*errors.Error`, not values from `fmt.Errorf`.** Compare with
  `errors.Is` instead of `==`. In exchange the server's message and the HTTP
  status are no longer discarded, and `APPLICATION_LOCKED` is reported
  correctly rather than as `UNKNOWN_ERROR`.
- **`Slip2SureBankSlipAccount` gained `Name *string`.** The Python SDK already
  modelled it, so some responses carry it, but it is not in the public bank
  slip docs; it is a pointer and will simply be nil when absent.
- **Timestamps are `model.Time`, not `time.Time`.** It embeds `time.Time`, so
  `.Year()`, `.Format()` and `.Equal()` still work directly. The change is
  needed because transaction timestamps arrive without a timezone offset
  (`2026-07-08T17:38:39.744917`), which `time.Time` refuses to unmarshal.
- **Non-PNG/JPEG uploads now fail locally** with `FILE_NOT_SUPPORTED` instead
  of being sent and rejected by the server.
- **There is now a 30 second default timeout.** v1 had none, so a hung
  connection blocked forever.

## Tests
```sh
go test ./...
```

## LICENSE
[MIT](./LICENSE)
