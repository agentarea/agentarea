package service

import (
	"context"
	"errors"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/domain"
)

func TestUserIsMailedAtTheAddressTheDirectoryHolds(t *testing.T) {
	box := &mailbox{}
	svc, _, _ := setup("")
	svc.d.Mailer, svc.d.Directory = box, directory{"u1": {UserID: "u1", Email: ptr("u1@acme.test")}}
	if err := (UserMail{S: svc}).MailUser(context.Background(), "u1", api.Mail{Subject: "s", Text: "t", HTML: "<p>t</p>"}); err != nil {
		t.Fatal(err)
	}
	if len(box.sent) != 1 || box.sent[0] != (domain.Email{To: "u1@acme.test", Subject: "s", TextBody: "t", HTMLBody: "<p>t</p>"}) {
		t.Fatalf("%+v", box.sent)
	}
}

func TestUserWithoutAnAddressIsNotMailed(t *testing.T) {
	box := &mailbox{}
	svc, _, _ := setup("")
	svc.d.Mailer, svc.d.Directory = box, directory{"blank": {UserID: "blank", Email: ptr("")}}
	for _, id := range []string{"unknown", "blank"} {
		if err := (UserMail{S: svc}).MailUser(context.Background(), id, api.Mail{Subject: "s"}); !errors.Is(err, api.ErrNoAddress) {
			t.Fatalf("%s: %v", id, err)
		}
	}
	if len(box.sent) != 0 {
		t.Fatalf("%+v", box.sent)
	}
}

func TestUserMailReturnsTheTransportsError(t *testing.T) {
	refused := errors.New("connection refused")
	svc, _, _ := setup("")
	svc.d.Mailer, svc.d.Directory = &mailbox{fail: refused}, directory{"u1": {UserID: "u1", Email: ptr("u1@acme.test")}}
	if err := (UserMail{S: svc}).MailUser(context.Background(), "u1", api.Mail{Subject: "s"}); !errors.Is(err, refused) {
		t.Fatal(err)
	}
}
