package api

import (
	"context"
	"net/http"
)

type SetCategoryRequest struct {
	Action string
	ID     int
	Name   string
}

func (c *Client) ListCategories(ctx context.Context) (*Response, error) {
	return c.Do(ctx, RequestSpec{
		Method:    http.MethodGet,
		Path:      "/api/categories/get_categories.php",
		AuthParam: AuthCamelAPIKey,
		Encoding:  EncodingNone,
	})
}

func (c *Client) SetCategory(ctx context.Context, req SetCategoryRequest) (*Response, error) {
	body := map[string]any{
		"action": req.Action,
	}
	if req.ID > 0 {
		body["id"] = req.ID
	}
	if req.Name != "" {
		body["name"] = req.Name
	}

	return c.Do(ctx, RequestSpec{
		Method:    http.MethodPost,
		Path:      "/api/categories/set_categories.php",
		AuthParam: AuthAPIKey,
		Encoding:  EncodingJSON,
		JSONBody:  body,
	})
}

func (c *Client) AddCategory(ctx context.Context, name string) (*Response, error) {
	return c.SetCategory(ctx, SetCategoryRequest{
		Action: "add",
		Name:   name,
	})
}

func (c *Client) EditCategory(ctx context.Context, id int, name string) (*Response, error) {
	return c.SetCategory(ctx, SetCategoryRequest{
		Action: "edit",
		ID:     id,
		Name:   name,
	})
}

func (c *Client) DeleteCategory(ctx context.Context, id int) (*Response, error) {
	return c.SetCategory(ctx, SetCategoryRequest{
		Action: "delete",
		ID:     id,
	})
}
