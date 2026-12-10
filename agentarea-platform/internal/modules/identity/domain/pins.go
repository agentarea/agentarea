package domain

import (
	"regexp"
	"strings"
)

// Pin is something a person keeps in their own sidebar of one workspace.
type Pin struct {
	Kind string
	Ref  string
}

// PinApp is an MCP app, referenced as "<mcp instance id>/<tool name>".
const PinApp = "app"

// MaxPins and MaxPinRef bound one person's pins in one workspace.
const (
	MaxPins   = 50
	MaxPinRef = 512
)

var appRef = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/[^/\s]+$`)

// Pin refusals.
var (
	ErrPinKind     = &Refusal{Status: 422, Detail: "Only an app can be pinned"}
	ErrPinRef      = &Refusal{Status: 422, Detail: "An app is pinned as <connection id>/<tool name>, in at most 512 characters"}
	ErrPinTwice    = &Refusal{Status: 422, Detail: "The same app is pinned twice"}
	ErrTooManyPins = &Refusal{Status: 422, Detail: "At most 50 things can be pinned"}
	ErrPinsNoAgent = &Refusal{Status: 403, Detail: "An agent has no sidebar to pin to"}
)

// ValidPins reports the first reason pins cannot be kept as they are.
func ValidPins(pins []Pin) error {
	if len(pins) > MaxPins {
		return ErrTooManyPins
	}
	seen := make(map[Pin]bool, len(pins))
	for _, p := range pins {
		if p.Kind != PinApp {
			return ErrPinKind
		}
		if len(p.Ref) > MaxPinRef || !appRef.MatchString(strings.ToLower(p.Ref)) {
			return ErrPinRef
		}
		if seen[p] {
			return ErrPinTwice
		}
		seen[p] = true
	}
	return nil
}
