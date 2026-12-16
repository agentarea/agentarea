package domain

import (
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"hash"
	"strconv"
	"strings"
	"testing"
	"time"
)

func mac(h func() hash.Hash, key, payload []byte) []byte {
	m := hmac.New(h, key)
	m.Write(payload)
	return m.Sum(nil)
}

// Each case signs a request the way the provider's own docs say it does, then reads it back
// through the shipped catalog entry: the signature must pass and the event must name its kind
// and the key that dedupes its retries.
func TestShippedProvidersVerifyAndReadWhatTheySend(t *testing.T) {
	entries := shippedEntries(t)
	now := time.Now()
	ts := strconv.FormatInt(now.Unix(), 10)
	whKey := []byte(strings.Repeat("k", 32))
	whsec := "whsec_" + base64.StdEncoding.EncodeToString(whKey)
	standard := func(id string, body []byte) string {
		return "v1," + base64.StdEncoding.EncodeToString(mac(sha256.New, whKey, append([]byte(id+"."+ts+"."), body...)))
	}
	b64 := base64.StdEncoding.EncodeToString
	hx := hex.EncodeToString

	cases := []struct {
		slug    string
		body    string
		secret  string
		config  map[string]any
		headers func(body []byte) map[string]string
		kind    string
		key     string
	}{
		{"shopify", `{"id":1,"name":"#1001"}`, "shp", nil, func(b []byte) map[string]string {
			return map[string]string{"X-Shopify-Hmac-Sha256": b64(mac(sha256.New, []byte("shp"), b)),
				"X-Shopify-Topic": "orders/create", "X-Shopify-Webhook-Id": "wh-1", "X-Shopify-Event-Id": "ev-1"}
		}, "orders/create", "wh-1"},
		{"woocommerce", `{"id":7,"number":"7"}`, "wc", nil, func(b []byte) map[string]string {
			return map[string]string{"X-WC-Webhook-Signature": b64(mac(sha256.New, []byte("wc"), b)),
				"X-WC-Webhook-Topic": "order.created", "X-WC-Webhook-Delivery-ID": "wc-delivery-1", "X-WC-Webhook-ID": "12"}
		}, "order.created", "wc-delivery-1"},
		{"polar", `{"type":"order.paid","timestamp":"2026-12-10T10:00:00Z","data":{}}`, whsec, nil, func(b []byte) map[string]string {
			return map[string]string{"webhook-id": "msg_p", "webhook-timestamp": ts, "webhook-signature": standard("msg_p", b)}
		}, "order.paid", "msg_p"},
		{"polar", `{"type":"order.paid","data":{}}`, "whsec_legacy", map[string]any{"secret_format": "raw"}, func(b []byte) map[string]string {
			sig := "v1," + b64(mac(sha256.New, []byte("whsec_legacy"), append([]byte("msg_l."+ts+"."), b...)))
			return map[string]string{"webhook-id": "msg_l", "webhook-timestamp": ts, "webhook-signature": sig}
		}, "order.paid", "msg_l"},
		{"intercom", `{"type":"notification_event","id":"notif_1","topic":"conversation.user.created","data":{"item":{}}}`, "ic", nil,
			func(b []byte) map[string]string {
				return map[string]string{"X-Hub-Signature": "sha1=" + hx(mac(sha1.New, []byte("ic"), b))}
			}, "conversation.user.created", "notif_1"},
		{"help_scout", `{"id":9,"subject":"Refund"}`, "hs", nil, func(b []byte) map[string]string {
			return map[string]string{"X-HelpScout-Signature": b64(mac(sha1.New, []byte("hs"), b)), "X-HelpScout-Event": "convo.created"}
		}, "convo.created", ""},
		{"postmark", `{"RecordType":"Bounce","MessageID":"m-1","Email":"a@b.c"}`, "tok", nil, func([]byte) map[string]string {
			return map[string]string{"X-Webhook-Token": "tok"}
		}, "Bounce", "m-1:Bounce"},
		{"postmark", `{"MessageID":"m-2","From":"a@b.c","Subject":"Hi"}`, "tok", nil, func([]byte) map[string]string {
			return map[string]string{"X-Webhook-Token": "tok"}
		}, "Inbound", "m-2"},
		{"typeform", `{"event_id":"01H","event_type":"form_response","form_response":{"definition":{"title":"Lead"}}}`, "tf", nil,
			func(b []byte) map[string]string {
				return map[string]string{"Typeform-Signature": "sha256=" + b64(mac(sha256.New, []byte("tf"), b))}
			}, "form_response", "01H"},
		{"calendly", `{"event":"invitee.created","created_at":"2026-12-10T10:00:00Z","payload":{"uri":"https://api.calendly.com/x/1","name":"Ann"}}`, "cal", nil,
			func(b []byte) map[string]string {
				return map[string]string{"Calendly-Webhook-Signature": "t=" + ts + ",v1=" + hx(mac(sha256.New, []byte("cal"), append([]byte(ts+"."), b...)))}
			}, "invitee.created", "https://api.calendly.com/x/1:invitee.created"},
		{"cal_com", `{"triggerEvent":"BOOKING_CREATED","createdAt":"2026-12-10T10:00:00Z","payload":{"uid":"bk1","title":"Intro"}}`, "cc", nil,
			func(b []byte) map[string]string {
				return map[string]string{"X-Cal-Signature-256": hx(mac(sha256.New, []byte("cc"), b))}
			}, "BOOKING_CREATED", "bk1:BOOKING_CREATED"},
		{"jira", `{"webhookEvent":"jira:issue_created","timestamp":1765360800000,"issue":{"key":"AA-1","fields":{"summary":"Bug"}}}`, "ji", nil,
			func(b []byte) map[string]string {
				return map[string]string{"X-Hub-Signature": "sha256=" + hx(mac(sha256.New, []byte("ji"), b)), "X-Atlassian-Webhook-Identifier": "jw-1"}
			}, "jira:issue_created", "jw-1"},
		{"gitlab", `{"object_kind":"merge_request","user":{"username":"ann"},"object_attributes":{"action":"open","title":"Fix"}}`, whsec, nil,
			func(b []byte) map[string]string {
				return map[string]string{"webhook-id": "gl-1", "webhook-timestamp": ts, "webhook-signature": standard("gl-1", b), "X-Gitlab-Event": "Merge Request Hook"}
			}, "merge_request.open", "gl-1"},
		{"gitlab", `{"object_kind":"push","ref":"refs/heads/main"}`, whsec, nil, func(b []byte) map[string]string {
			return map[string]string{"webhook-id": "gl-2", "webhook-timestamp": ts, "webhook-signature": standard("gl-2", b)}
		}, "push", "gl-2"},
		{"bitbucket", `{"actor":{"uuid":"{u}"},"pullrequest":{"title":"Fix"}}`, "bb", nil, func(b []byte) map[string]string {
			return map[string]string{"X-Hub-Signature": "sha256=" + hx(mac(sha256.New, []byte("bb"), b)),
				"X-Event-Key": "pullrequest:created", "X-Request-UUID": "rq-1", "X-Hook-UUID": "hook-1"}
		}, "pullrequest:created", "rq-1"},
		{"vercel", `{"id":"dlv_1","type":"deployment.error","createdAt":1765360800000,"payload":{}}`, "vc", nil,
			func(b []byte) map[string]string {
				return map[string]string{"x-vercel-signature": hx(mac(sha1.New, []byte("vc"), b))}
			}, "deployment.error", "dlv_1"},
		{"resend", `{"type":"email.bounced","created_at":"2026-12-10T10:00:00Z","data":{"subject":"Hi"}}`, whsec, nil,
			func(b []byte) map[string]string {
				return map[string]string{"svix-id": "msg_r", "svix-timestamp": ts, "svix-signature": standard("msg_r", b)}
			}, "email.bounced", "msg_r"},
		{"clerk", `{"type":"user.created","timestamp":1765360800000,"data":{}}`, whsec, nil, func(b []byte) map[string]string {
			return map[string]string{"svix-id": "msg_c", "svix-timestamp": ts, "svix-signature": standard("msg_c", b)}
		}, "user.created", "msg_c"},
		{"docusign", `{"event":"envelope-completed","generatedDateTime":"2026-12-10T10:00:00Z","data":{"envelopeId":"env1"}}`, "ds", nil,
			func(b []byte) map[string]string {
				return map[string]string{"X-DocuSign-Signature-1": b64(mac(sha256.New, []byte("ds"), b))}
			}, "envelope-completed", "env1:envelope-completed:2026-12-10T10:00:00Z"},
		{"clickup", `{"event":"taskCreated","task_id":"t1","webhook_id":"w1","history_items":[{"id":"h1","date":"1765360800000","user":{"id":5}}]}`, "cu", nil,
			func(b []byte) map[string]string {
				return map[string]string{"X-Signature": hx(mac(sha256.New, []byte("cu"), b))}
			}, "taskCreated", "h1"},
	}
	for _, tc := range cases {
		t.Run(tc.slug, func(t *testing.T) {
			e, ok := entries[tc.slug]
			if !ok {
				t.Fatalf("%s is not in the catalog", tc.slug)
			}
			raw := []byte(tc.body)
			var body any
			if err := json.Unmarshal(raw, &body); err != nil {
				t.Fatal(err)
			}
			config := tc.config
			if config == nil {
				config = map[string]any{}
			}
			v, err := Configured(*e.Verification, config)
			if err != nil {
				t.Fatal(err)
			}
			creds := map[string]string{*v.Secret: tc.secret}
			headers := tc.headers(raw)
			if _, err := Verify(context.Background(), v, headers, raw, body, creds, config, noLookup, now); err != nil {
				t.Fatalf("signed as the provider signs, refused: %v", err)
			}
			if v.Scheme != "shared_token" {
				if _, err := Verify(context.Background(), v, headers, append(raw, ' '), body, creds, config, noLookup, now); err == nil {
					t.Fatal("a changed body passed")
				}
			}
			got := ReadEvent(e, EventOverrides{}, "src", headers, body)
			if got.Kind != tc.kind {
				t.Fatalf("kind %q, want %q", got.Kind, tc.kind)
			}
			key := ""
			if got.Key != nil {
				key = *got.Key
			}
			if key != tc.key {
				t.Fatalf("key %q, want %q", key, tc.key)
			}
		})
	}
}
