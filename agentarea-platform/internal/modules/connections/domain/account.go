package domain

import "time"

// Whose accounts a connection works through (ADR-0084).
const (
	// AccountsWorkspace is one account, the connection's own auth config.
	AccountsWorkspace = "workspace"
	// AccountsEndUser is an account of each of an app's end users; the
	// connection's own auth config keeps only the OAuth client they sign in with.
	AccountsEndUser = "end_user"
)

// ConfigEndUser marks an auth config as an end user's sign-in: when it lapses
// they sign in again, the app's own client credentials never stand in for them,
// and nobody attaches it to anything else.
const ConfigEndUser = "end_user"

// IsEndUserSignIn reports a config that holds an end user's sign-in.
func IsEndUserSignIn(config map[string]any) bool { return config[ConfigEndUser] == true }

// ErrEndUserSignIn refuses a member the use or change of an end user's sign-in.
func ErrEndUserSignIn() error {
	return &Forbidden{Msg: "This sign-in belongs to a customer of your app; only tasks started for them use it."}
}

// States of an end user's account.
const (
	// AccountPending is signed in and not confirmed by the app; nothing calls through it.
	AccountPending = "pending"
	AccountActive  = "active"
	// AccountReauthRequired is one whose sign-in the provider no longer accepts.
	AccountReauthRequired = "reauth_required"
)

// Account is a connection_accounts row: an end user's own account behind a connection.
type Account struct {
	ID           string
	ConnectionID string
	// EndUserID is the app's own id for the person (a task's end_user_id).
	EndUserID    string
	AuthConfigID string
	// Label is the account's name at the provider; nil when it could not be read.
	Label     *string
	Status    string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// ErrAccountNotFound is an account the connection does not have.
func ErrAccountNotFound() error { return &NotFound{Msg: "Connected account not found"} }

// AccountError refuses a call through a connection of end users' accounts.
// Code is stable: the app reads it to send its customer a new link.
type AccountError struct{ Code, Msg string }

func (e *AccountError) Error() string { return e.Code + ": " + e.Msg }

// Codes of an AccountError.
const (
	AccountCodeNoEndUser = "end_user_required"
	AccountCodeNone      = "account_not_connected"
	AccountCodeSeveral   = "account_ambiguous"
	AccountCodeReauth    = "account_reauth_required"
	AccountCodeRefused   = "account_refused"
)

// PickAccount is the account a call made for an end user goes through. all are
// that person's accounts on the connection; picked are the ids the task names,
// of any connection. The one picked, else the only active one: several is a
// refusal, never a guess.
func PickAccount(all []Account, picked []string) (Account, error) {
	var active, lapsed []Account
	for _, a := range all {
		named := false
		for _, id := range picked {
			named = named || id == a.ID
		}
		if named {
			return usable(a)
		}
		switch a.Status {
		case AccountActive:
			active = append(active, a)
		case AccountReauthRequired:
			lapsed = append(lapsed, a)
		}
	}
	switch {
	case len(active) == 1:
		return active[0], nil
	case len(active) > 1:
		return Account{}, &AccountError{AccountCodeSeveral, "this person connected several accounts here; name one in the task's connection_accounts"}
	case len(lapsed) > 0:
		return usable(lapsed[0])
	}
	return Account{}, &AccountError{AccountCodeNone, "this person has not connected an account here"}
}

func usable(a Account) (Account, error) {
	switch a.Status {
	case AccountActive:
		return a, nil
	case AccountReauthRequired:
		return Account{}, &AccountError{AccountCodeReauth, "account " + a.ID + " must be signed in to again"}
	}
	return Account{}, &AccountError{AccountCodeNone, "account " + a.ID + " is not confirmed yet"}
}
