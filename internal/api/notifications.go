package api

import (
	"context"
	"net/http"
)

func (c *Client) GetNotificationSettings(ctx context.Context) (*Response, error) {
	return c.Do(ctx, RequestSpec{
		Method:    http.MethodGet,
		Path:      "/api/notifications/get_notification_settings.php",
		AuthParam: AuthAPIKey,
		Encoding:  EncodingNone,
	})
}
