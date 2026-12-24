package domain

import (
	"errors"
	"testing"
)

func TestPickAccount(t *testing.T) {
	acc := func(id, status string) Account { return Account{ID: id, Status: status} }
	for name, c := range map[string]struct {
		all    []Account
		picked []string
		want   string
		code   string
	}{
		"the only active one":                    {[]Account{acc("a", AccountActive), acc("p", AccountPending)}, nil, "a", ""},
		"the one the task names":                 {[]Account{acc("a", AccountActive), acc("b", AccountActive)}, []string{"b"}, "b", ""},
		"a pick of another connection is no say": {[]Account{acc("a", AccountActive)}, []string{"elsewhere"}, "a", ""},
		"several active, none named":             {[]Account{acc("a", AccountActive), acc("b", AccountActive)}, nil, "", AccountCodeSeveral},
		"none":                                   {nil, nil, "", AccountCodeNone},
		"pending only":                           {[]Account{acc("p", AccountPending)}, nil, "", AccountCodeNone},
		"a pending one named":                    {[]Account{acc("a", AccountActive), acc("p", AccountPending)}, []string{"p"}, "", AccountCodeNone},
		"a lapsed one":                           {[]Account{acc("l", AccountReauthRequired)}, nil, "", AccountCodeReauth},
		"a lapsed one named beside an active":    {[]Account{acc("a", AccountActive), acc("l", AccountReauthRequired)}, []string{"l"}, "", AccountCodeReauth},
	} {
		got, err := PickAccount(c.all, c.picked)
		if c.code == "" {
			if err != nil || got.ID != c.want {
				t.Errorf("%s: %q, %v", name, got.ID, err)
			}
			continue
		}
		var ae *AccountError
		if !errors.As(err, &ae) || ae.Code != c.code {
			t.Errorf("%s: %v, want %s", name, err, c.code)
		}
	}
}
