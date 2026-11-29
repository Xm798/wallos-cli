package api

import (
	"context"
	"net/http"
)

func (c *Client) GetUser(ctx context.Context) (*Response, error) {
	return c.Do(ctx, RequestSpec{
		Method:    http.MethodGet,
		Path:      "/api/users/get_user.php",
		AuthParam: AuthAPIKey,
		Encoding:  EncodingNone,
	})
}
