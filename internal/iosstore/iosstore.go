// Package iosstore is what Bowel sells in itself on an iPhone, an iPad and an
// Apple TV, through StoreKit 2: things bought once. It is a native module,
// implemented in Swift (see AGENTS.md); elsewhere its constructor reports
// errors.ErrUnsupported.
//
// MyGo's own purchases plugin can't tell what the user owns without asking
// the App Store again, which may have them sign in: not a thing to do as the
// app opens.
package iosstore

import (
	"context"
	"io"
)

// Store is the App Store, for the products of this app.
//
//mygo:native
type Store interface {
	// Price is what the product id costs, as the App Store writes it for
	// this user; "" when the store has no such product.
	Price(ctx context.Context, id string) (string, error)
	// Owned says whether the user has the product, by what the device knows:
	// it asks them nothing, and works without a network.
	Owned(ctx context.Context, id string) (bool, error)
	// Buy shows the App Store's sheet for the product. It returns "bought",
	// "canceled", or "pending" while someone else has yet to approve it.
	Buy(ctx context.Context, id string) (string, error)
	// Restore asks the App Store what the user has, which may ask them to
	// sign in, and then says whether the product is among it.
	Restore(ctx context.Context, id string) (bool, error)
	// OnChange calls f when a purchase comes or goes outside Buy: one that
	// was approved, one from another device, a refund.
	OnChange(f func()) io.Closer
}
