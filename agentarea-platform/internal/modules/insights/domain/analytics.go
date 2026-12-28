// Package domain of insights: entities and rules; standard library and this module only.
package domain

import "time"

// CollectorURL is where analytics events are sent (analytics/constants.py).
const CollectorURL = "https://analytics.agentarea.ai"

// Analytics is GET /v1/analytics: whether usage analytics is on and, if so,
// the installation id, collector and edition. The three are nil when off.
type Analytics struct {
	Enabled      bool
	InstallID    *string
	CollectorURL *string
	Edition      *string
}

// Balance is the paying account's balance as the caller may see it. Amount is
// nil unless the caller is the payer; RunwayDays is nil when nothing was
// debited in the window. Amounts are decimal strings.
type Balance struct {
	Currency      string
	Exhausted     bool
	Locked        bool
	ViewerIsPayer bool
	Amount        *string
	SpendPerDay   *string
	RunwayDays    *string
	FreeCompute   *FreeCompute
}

// FreeCompute is what is left of the month's free compute, for the payer and members alike.
type FreeCompute struct {
	Left     string
	Monthly  string
	RenewsAt time.Time
}

// Installation is the installation row as the pulse reads it; LastPulse is nil before the first.
type Installation struct {
	ID        string
	CreatedAt time.Time
	LastPulse *time.Time
}
