package billing

type CheckoutRequest struct {
	PriceID string `json:"price_id" example:"price_123"`
	TeamID  int64  `json:"team_id" example:"1"`
}

type CheckoutResponse struct {
	URL string `json:"url" example:"https://checkout.stripe.com/c/session"`
}
