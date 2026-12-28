package domain

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Pin is something kept at hand in one workspace: by a person for themselves,
// or by an administrator for every member.
type Pin struct {
	Kind string
	Ref  string
	// Place is where it is shown (Places).
	Place string
}

// Where a pin is shown.
const (
	PlaceSidebar = "sidebar"
	// PlaceDashboard is the workspace's own dashboard.
	PlaceDashboard = "dashboard"
	// PlaceOverview is the overview of all of a person's workspaces.
	PlaceOverview = "overview"
)

// Places are the places a pin can have.
func Places() []string { return []string{PlaceSidebar, PlaceDashboard, PlaceOverview} }

const (
	// PinApp is an MCP app, referenced as "<mcp instance id>/<tool name>".
	PinApp = "app"
	// PinPage is an HTML file of the workspace, referenced by its path there.
	PinPage = "page"
)

// MaxPins and MaxPinRef bound the pins of one person, or of a workspace.
const (
	MaxPins   = 50
	MaxPinRef = 512
)

var appRef = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/[^/\s]+$`)

var pageName = regexp.MustCompile(`(?i)^.+\.html?$`)

// Pin refusals.
var (
	ErrPinKind     = &Refusal{Status: 422, Detail: "Only an app or a page can be pinned"}
	ErrPinRef      = &Refusal{Status: 422, Detail: "An app is pinned as <connection id>/<tool name>, in at most 512 characters"}
	ErrPinPage     = &Refusal{Status: 422, Detail: "A page is pinned as the path of an .html file in the workspace, in at most 512 characters"}
	ErrPinPlace    = &Refusal{Status: 422, Detail: "A pin's place is sidebar, dashboard or overview"}
	ErrPinTwice    = &Refusal{Status: 422, Detail: "The same thing is pinned twice in one place"}
	ErrTooManyPins = &Refusal{Status: 422, Detail: "At most 50 things can be pinned"}
	ErrPinsNoAgent = &Refusal{Status: 403, Detail: "An agent has nowhere to pin to"}
)

// ValidPins reports the first reason pins cannot be kept as they are.
func ValidPins(pins []Pin) error {
	if len(pins) > MaxPins {
		return ErrTooManyPins
	}
	seen := make(map[Pin]bool, len(pins))
	for _, p := range pins {
		if !slices.Contains(Places(), p.Place) {
			return ErrPinPlace
		}
		switch p.Kind {
		case PinApp:
			if len(p.Ref) > MaxPinRef || !appRef.MatchString(strings.ToLower(p.Ref)) {
				return ErrPinRef
			}
		case PinPage:
			if !validPageRef(p.Ref) {
				return ErrPinPage
			}
		default:
			return ErrPinKind
		}
		if seen[p] {
			return ErrPinTwice
		}
		seen[p] = true
	}
	return nil
}

// validPageRef reports whether ref is a workspace file path, relative and
// without steps up, that names an HTML file.
func validPageRef(ref string) bool {
	if utf8.RuneCountInString(ref) > MaxPinRef || strings.ContainsFunc(ref, func(r rune) bool { return r == '\\' || unicode.IsControl(r) }) {
		return false
	}
	parts := strings.Split(ref, "/")
	if slices.ContainsFunc(parts, func(s string) bool { return s == "" || s == "." || s == ".." }) {
		return false
	}
	return pageName.MatchString(parts[len(parts)-1])
}
