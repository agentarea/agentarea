package service

import (
	"reflect"
	"testing"
)

func TestIsSecretField(t *testing.T) {
	for name, want := range map[string]bool{
		"api_token": true, "access_token": true, "refreshToken": true, "client_secret": true,
		"password": true, "db-password": true, "api_key": true, "apiKey": true, "x-api-key": true,
		"APIKey": true, "private_key": true, "Authorization": true, "token": true, "session_id": false,
		"author": false, "authors": false, "author_name": false, "code": false, "key": false,
		"keyword": false, "token_type": false, "tokens_used": false, "secretary": false,
		"monkey": false, "passwordless": false, "id": false, "": false,
	} {
		if got := isSecretField(name); got != want {
			t.Errorf("isSecretField(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestScrubEventDataRemovesCredentialsAtAnyDepth(t *testing.T) {
	in := map[string]any{
		"body": map[string]any{
			"event": "invoice.paid", "api_token": "sk_live_1", "author": "ann",
			"customer":    map[string]any{"password": "p", "name": "Bob"},
			"items":       []any{map[string]any{"client_secret": "c", "key": "sku-1"}, "plain"},
			"auth":        map[string]any{"token": map[string]any{"value": "t"}},
			"empty_token": nil,
		},
		"raw_data": map[string]any{"headers": map[string]any{"Authorization": "Bearer x", "X-Api-Key": "k", "Accept": "*/*"}},
	}
	got := scrubEventData(in)
	want := map[string]any{
		"body": map[string]any{
			"event": "invoice.paid", "api_token": removedMarker, "author": "ann",
			"customer":    map[string]any{"password": removedMarker, "name": "Bob"},
			"items":       []any{map[string]any{"client_secret": removedMarker, "key": "sku-1"}, "plain"},
			"auth":        map[string]any{"token": removedMarker},
			"empty_token": nil,
		},
		"raw_data": map[string]any{"headers": map[string]any{"Authorization": removedMarker, "X-Api-Key": removedMarker, "Accept": "*/*"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("scrubbed = %#v", got)
	}
	if n := removedFields(got); n != 6 {
		t.Fatalf("removed = %d, want 6", n)
	}
	if in["body"].(map[string]any)["api_token"] != "sk_live_1" {
		t.Fatal("the original event was changed")
	}
	if again := scrubEventData(got); !reflect.DeepEqual(again, got) || removedFields(again) != 6 {
		t.Fatal("scrubbing twice changed the result")
	}
}
