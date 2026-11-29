package api

import (
	"context"
	"net/http"
	"strconv"
)

type HouseholdAddRequest struct {
	Name  string
	Email *string
}

type HouseholdEditRequest struct {
	ID    int
	Name  string
	Email *string
}

func (c *Client) ListHousehold(ctx context.Context) (*Response, error) {
	return c.Do(ctx, RequestSpec{
		Method:    http.MethodGet,
		Path:      "/api/household/get_household.php",
		AuthParam: AuthCamelAPIKey,
		Encoding:  EncodingNone,
	})
}

func (c *Client) setHouseholdMember(ctx context.Context, action string, id int, name, email *string) (*Response, error) {
	fields := map[string]string{
		"action": action,
	}
	if id > 0 {
		fields["id"] = strconv.Itoa(id)
	}
	if name != nil {
		fields["name"] = *name
	}
	if email != nil {
		fields["email"] = *email
	}
	return c.Do(ctx, RequestSpec{
		Method:     http.MethodPost,
		Path:       "/api/household/set_household.php",
		AuthParam:  AuthAPIKey,
		Encoding:   EncodingForm,
		FormFields: fields,
	})
}

func (c *Client) AddHouseholdMember(ctx context.Context, req HouseholdAddRequest) (*Response, error) {
	return c.setHouseholdMember(ctx, "add", 0, &req.Name, req.Email)
}

func (c *Client) EditHouseholdMember(ctx context.Context, req HouseholdEditRequest) (*Response, error) {
	return c.setHouseholdMember(ctx, "edit", req.ID, &req.Name, req.Email)
}

func (c *Client) DeleteHouseholdMember(ctx context.Context, id int) (*Response, error) {
	return c.setHouseholdMember(ctx, "delete", id, nil, nil)
}
