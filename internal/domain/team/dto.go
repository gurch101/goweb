package team

type CreateRequest struct {
	Name string `json:"name" example:"Acme Corp"`
	Slug string `json:"slug" example:"acme"`
}

type Response struct {
	ID               int64  `json:"id" example:"1"`
	Name             string `json:"name" example:"Acme Corp"`
	Slug             string `json:"slug" example:"acme"`
	StripeCustomerID string `json:"stripe_customer_id,omitempty" example:"cus_123"`
	Plan             string `json:"plan" example:"free"`
	Status           string `json:"status" example:"active"`
}
