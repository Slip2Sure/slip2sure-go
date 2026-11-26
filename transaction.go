package slip2surego

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/Slip2Sure/slip2sure-go/v2/model"
)

// TransactionListParams filters a transaction listing. Every field is
// optional; a nil or empty field is left out of the query.
type TransactionListParams struct {
	// Page is zero based. It is a pointer so that page 0, the first page,
	// is distinguishable from "not set".
	Page *int
	// Size is the number of items per page. The API defaults to 20.
	Size *int
	// From and To bound when the slip was scanned.
	From *time.Time
	To   *time.Time
	// PaidAt bounds when the transfer was made.
	PaidAt *time.Time
	// SlipType restricts results to one kind of slip.
	SlipType model.SlipType
	// Status restricts results to one outcome.
	Status model.TransactionStatus
}

// query renders the params as a URL query string.
func (p *TransactionListParams) query() url.Values {
	query := url.Values{}
	if p == nil {
		return query
	}

	if p.Page != nil {
		query.Set("page", strconv.Itoa(*p.Page))
	}
	if p.Size != nil {
		query.Set("size", strconv.Itoa(*p.Size))
	}
	if p.From != nil {
		query.Set("from", p.From.Format(time.RFC3339))
	}
	if p.To != nil {
		query.Set("to", p.To.Format(time.RFC3339))
	}
	if p.PaidAt != nil {
		query.Set("paid_at", p.PaidAt.Format(time.RFC3339))
	}
	if p.SlipType != "" {
		query.Set("slip_type", string(p.SlipType))
	}
	if p.Status != "" {
		query.Set("status", string(p.Status))
	}

	return query
}

// GetAllTransactions lists the application's verification history, newest
// first. Pass nil for params to take the API's defaults (page 0, size 20).
func (cfg *Slip2SureAPI) GetAllTransactions(ctx context.Context, params *TransactionListParams) (*model.Slip2SureTransactionList, error) {
	var resp model.Slip2SureTransactionList
	err := cfg.requestJSON(ctx, requestSpec{
		method:    http.MethodGet,
		path:      "/transaction/getAllTransactions",
		query:     params.query(),
		auth:      authAPIKey,
		retryable: true,
	}, &resp)
	if err != nil {
		return nil, err
	}
	return &resp, nil
}
