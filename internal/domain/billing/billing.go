package billing

import (
	"context"
	"fmt"
)

type Tier string

const (
	TierFree       Tier = "free"
	TierPro        Tier = "pro"
	TierEnterprise Tier = "enterprise"
)

type Price struct {
	ID       string
	Tier     Tier
	Interval string
}

type Config struct {
	SuccessURL string
	CancelURL  string
	Prices     map[string]Price
}

func (c Config) TierForPrice(priceID string) (Tier, bool) {
	price, ok := c.Prices[priceID]
	return price.Tier, ok
}

type CheckoutSession struct {
	URL        string
	CustomerID string
}

type Provider interface {
	CreateCheckoutSession(ctx context.Context, teamID int64, stripeCustomerID, priceID string) (CheckoutSession, error)
}

type Service struct {
	Config   Config
	Provider Provider
}

func (s Service) CreateCheckoutSession(ctx context.Context, teamID int64, stripeCustomerID, priceID string) (CheckoutSession, error) {
	if _, ok := s.Config.TierForPrice(priceID); !ok {
		return CheckoutSession{}, fmt.Errorf("billing: unknown price id %q", priceID)
	}

	return s.Provider.CreateCheckoutSession(ctx, teamID, stripeCustomerID, priceID)
}
