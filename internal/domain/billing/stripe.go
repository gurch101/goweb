package billing

import (
	"context"
	"fmt"

	"github.com/stripe/stripe-go/v82"
	"github.com/stripe/stripe-go/v82/checkout/session"
)

var newStripeCheckoutSession = session.New

type StripeProvider struct {
	Config Config
}

func (p StripeProvider) CreateCheckoutSession(ctx context.Context, teamID int64, stripeCustomerID, priceID string) (CheckoutSession, error) {
	_ = ctx
	params := &stripe.CheckoutSessionParams{
		Mode:       stripe.String(string(stripe.CheckoutSessionModeSubscription)),
		SuccessURL: stripe.String(p.Config.SuccessURL),
		CancelURL:  stripe.String(p.Config.CancelURL),
		LineItems: []*stripe.CheckoutSessionLineItemParams{{
			Price:    stripe.String(priceID),
			Quantity: stripe.Int64(1),
		}},
		ClientReferenceID: stripe.String(fmt.Sprintf("%d", teamID)),
		Metadata: map[string]string{
			"team_id": fmt.Sprintf("%d", teamID),
		},
	}
	if stripeCustomerID != "" {
		params.Customer = stripe.String(stripeCustomerID)
	}

	s, err := newStripeCheckoutSession(params)
	if err != nil {
		return CheckoutSession{}, err
	}

	customerID := ""
	if s.Customer != nil {
		customerID = s.Customer.ID
	}

	return CheckoutSession{URL: s.URL, CustomerID: customerID}, nil
}
