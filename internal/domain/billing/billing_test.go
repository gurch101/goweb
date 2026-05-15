package billing

import (
	"context"
	"errors"
	"testing"

	"github.com/stripe/stripe-go/v82"

	"github.com/gurch101/goweb/internal/assert"
)

func TestConfigTierForPrice(t *testing.T) {
	t.Parallel()

	cfg := Config{Prices: map[string]Price{
		"price_pro": {ID: "price_pro", Tier: TierPro, Interval: "month"},
	}}

	tier, ok := cfg.TierForPrice("price_pro")
	assert.True(t, ok)
	assert.Equal(t, tier, TierPro)

	_, ok = cfg.TierForPrice("missing")
	assert.False(t, ok)
}

func TestServiceCreateCheckoutSession(t *testing.T) {
	t.Parallel()

	provider := &fakeProvider{session: CheckoutSession{URL: "https://checkout.example.com", CustomerID: "cus_123"}}
	service := Service{
		Config:   Config{Prices: map[string]Price{"price_pro": {ID: "price_pro", Tier: TierPro}}},
		Provider: provider,
	}

	session, err := service.CreateCheckoutSession(context.Background(), 42, "cus_existing", "price_pro")
	assert.Nil(t, err)
	assert.Equal(t, session.URL, "https://checkout.example.com")
	assert.Equal(t, provider.teamID, int64(42))
	assert.Equal(t, provider.customerID, "cus_existing")
	assert.Equal(t, provider.priceID, "price_pro")

	_, err = service.CreateCheckoutSession(context.Background(), 42, "", "missing")
	assert.NotNil(t, err)
}

func TestServicePropagatesProviderError(t *testing.T) {
	t.Parallel()

	want := errors.New("provider failed")
	service := Service{
		Config:   Config{Prices: map[string]Price{"price_pro": {ID: "price_pro", Tier: TierPro}}},
		Provider: &fakeProvider{err: want},
	}

	_, err := service.CreateCheckoutSession(context.Background(), 42, "", "price_pro")
	assert.ErrorIs(t, err, want)
}

func TestStripeProviderBuildsCheckoutSession(t *testing.T) {
	old := newStripeCheckoutSession
	t.Cleanup(func() {
		newStripeCheckoutSession = old
	})

	var got *stripe.CheckoutSessionParams
	newStripeCheckoutSession = func(params *stripe.CheckoutSessionParams) (*stripe.CheckoutSession, error) {
		got = params
		return &stripe.CheckoutSession{URL: "https://checkout.example.com", Customer: &stripe.Customer{ID: "cus_created"}}, nil
	}

	provider := StripeProvider{Config: Config{SuccessURL: "https://app.example.com/success", CancelURL: "https://app.example.com/cancel"}}
	session, err := provider.CreateCheckoutSession(context.Background(), 42, "cus_existing", "price_pro")

	assert.Nil(t, err)
	assert.Equal(t, session.URL, "https://checkout.example.com")
	assert.Equal(t, session.CustomerID, "cus_created")
	assert.Equal(t, *got.SuccessURL, "https://app.example.com/success")
	assert.Equal(t, *got.CancelURL, "https://app.example.com/cancel")
	assert.Equal(t, *got.Customer, "cus_existing")
	assert.Equal(t, got.Metadata["team_id"], "42")
	assert.Equal(t, *got.ClientReferenceID, "42")
	assert.Equal(t, *got.LineItems[0].Price, "price_pro")
}

func TestStripeProviderPropagatesError(t *testing.T) {
	old := newStripeCheckoutSession
	t.Cleanup(func() {
		newStripeCheckoutSession = old
	})

	want := errors.New("stripe failed")
	newStripeCheckoutSession = func(*stripe.CheckoutSessionParams) (*stripe.CheckoutSession, error) {
		return nil, want
	}

	_, err := (StripeProvider{}).CreateCheckoutSession(context.Background(), 42, "", "price_pro")
	assert.ErrorIs(t, err, want)
}

type fakeProvider struct {
	session    CheckoutSession
	err        error
	teamID     int64
	customerID string
	priceID    string
}

func (p *fakeProvider) CreateCheckoutSession(_ context.Context, teamID int64, stripeCustomerID, priceID string) (CheckoutSession, error) {
	p.teamID = teamID
	p.customerID = stripeCustomerID
	p.priceID = priceID
	return p.session, p.err
}
