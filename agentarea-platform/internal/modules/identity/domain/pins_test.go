package domain

import (
	"errors"
	"strings"
	"testing"
)

func TestPinsTakeHTMLPagesOfTheWorkspaceFiles(t *testing.T) {
	for _, ref := range []string{"Пульт.html", "reports/week 52/Sales.HTM", "projects/0b6d3c1e-2f4a-4c8e-9d7b-1a2b3c4d5e6f/index.html"} {
		if err := ValidPins([]Pin{{Kind: PinPage, Ref: ref, Place: PlaceSidebar}}); err != nil {
			t.Errorf("%q: %v", ref, err)
		}
	}
	for _, ref := range []string{"", ".html", "notes.md", "/Pulse.html", "a//b.html", "../b.html", "a/./b.html", `a\b.html`, "a\nb.html", strings.Repeat("x", MaxPinRef) + ".html"} {
		if err := ValidPins([]Pin{{Kind: PinPage, Ref: ref, Place: PlaceSidebar}}); !errors.Is(err, ErrPinPage) {
			t.Errorf("%q: got %v, want %v", ref, err, ErrPinPage)
		}
	}
}

func TestPinsTakeAppsOnceEach(t *testing.T) {
	app := "0b6d3c1e-2f4a-4c8e-9d7b-1a2b3c4d5e6f/show_board"
	if err := ValidPins([]Pin{{Kind: PinApp, Ref: app, Place: PlaceSidebar}}); err != nil {
		t.Fatalf("an app pin: %v", err)
	}
	for name, c := range map[string]struct {
		pins []Pin
		want error
	}{
		"unknown kind":     {[]Pin{{Kind: "agent", Ref: app, Place: PlaceSidebar}}, ErrPinKind},
		"app without tool": {[]Pin{{Kind: PinApp, Ref: "0b6d3c1e-2f4a-4c8e-9d7b-1a2b3c4d5e6f/", Place: PlaceSidebar}}, ErrPinRef},
		"app not by id":    {[]Pin{{Kind: PinApp, Ref: "board/show", Place: PlaceSidebar}}, ErrPinRef},
		"too long":         {[]Pin{{Kind: PinApp, Ref: app + strings.Repeat("x", MaxPinRef), Place: PlaceSidebar}}, ErrPinRef},
		"twice":            {[]Pin{{Kind: PinApp, Ref: app, Place: PlaceSidebar}, {Kind: PinApp, Ref: app, Place: PlaceSidebar}}, ErrPinTwice},
	} {
		if err := ValidPins(c.pins); !errors.Is(err, c.want) {
			t.Errorf("%s: got %v, want %v", name, err, c.want)
		}
	}
	if err := ValidPins([]Pin{{Kind: PinApp, Ref: app, Place: PlaceSidebar}, {Kind: PinApp, Ref: app, Place: PlaceOverview}}); err != nil {
		t.Fatalf("one app in two places: %v", err)
	}
	if err := ValidPins([]Pin{{Kind: PinApp, Ref: app, Place: "attic"}}); !errors.Is(err, ErrPinPlace) {
		t.Fatalf("an unknown place: %v", err)
	}
	many := make([]Pin, MaxPins+1)
	for i := range many {
		many[i] = Pin{Kind: PinApp, Ref: "0b6d3c1e-2f4a-4c8e-9d7b-1a2b3c4d5e6f/t" + strings.Repeat("x", i), Place: PlaceSidebar}
	}
	if err := ValidPins(many); !errors.Is(err, ErrTooManyPins) {
		t.Fatalf("too many: %v", err)
	}
}
