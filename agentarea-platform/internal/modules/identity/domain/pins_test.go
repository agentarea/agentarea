package domain

import (
	"errors"
	"strings"
	"testing"
)

func TestPinsTakeAppsOnceEach(t *testing.T) {
	app := "0b6d3c1e-2f4a-4c8e-9d7b-1a2b3c4d5e6f/show_board"
	if err := ValidPins([]Pin{{Kind: PinApp, Ref: app}}); err != nil {
		t.Fatalf("an app pin: %v", err)
	}
	for name, c := range map[string]struct {
		pins []Pin
		want error
	}{
		"unknown kind":     {[]Pin{{Kind: "agent", Ref: app}}, ErrPinKind},
		"app without tool": {[]Pin{{Kind: PinApp, Ref: "0b6d3c1e-2f4a-4c8e-9d7b-1a2b3c4d5e6f/"}}, ErrPinRef},
		"app not by id":    {[]Pin{{Kind: PinApp, Ref: "board/show"}}, ErrPinRef},
		"too long":         {[]Pin{{Kind: PinApp, Ref: app + strings.Repeat("x", MaxPinRef)}}, ErrPinRef},
		"twice":            {[]Pin{{Kind: PinApp, Ref: app}, {Kind: PinApp, Ref: app}}, ErrPinTwice},
	} {
		if err := ValidPins(c.pins); !errors.Is(err, c.want) {
			t.Errorf("%s: got %v, want %v", name, err, c.want)
		}
	}
	many := make([]Pin, MaxPins+1)
	for i := range many {
		many[i] = Pin{Kind: PinApp, Ref: "0b6d3c1e-2f4a-4c8e-9d7b-1a2b3c4d5e6f/t" + strings.Repeat("x", i)}
	}
	if err := ValidPins(many); !errors.Is(err, ErrTooManyPins) {
		t.Fatalf("too many: %v", err)
	}
}
