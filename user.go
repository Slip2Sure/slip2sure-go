package slip2surego

import (
	"context"
	"net/http"

	"github.com/Slip2Sure/slip2sure-go/v2/model"
)

// GetUserCredit returns the account's remaining credit.
//
// This endpoint authenticates with the User API Token, so the client needs
// WithUserApiToken. The Application API Key was accepted here until
// 3 October 2026 and no longer is.
func (cfg *Slip2SureAPI) GetUserCredit(ctx context.Context) (*model.Slip2SureUserCredit, error) {
	var resp model.Slip2SureUserCredit
	err := cfg.requestJSON(ctx, requestSpec{
		method:    http.MethodGet,
		path:      "/user/credit",
		auth:      authUserToken,
		retryable: true,
	}, &resp)
	if err != nil {
		return nil, err
	}
	return &resp, nil
}
