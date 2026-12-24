package domain

import "errors"

// ErrNoIdentity: the identity provider has nobody with this id.
var ErrNoIdentity = errors.New("no such person")
