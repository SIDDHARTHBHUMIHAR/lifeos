package mailer_test

import (
	"context"
	"strings"
	"testing"

	"github.com/siddharth/lifeos/backend/internal/platform/mailer"
	"github.com/siddharth/lifeos/backend/internal/platform/mailer/mailertest"
)

func TestSend(t *testing.T) {
	srv := mailertest.Start(t)
	m := mailer.New(mailer.Config{Host: srv.Host(), Port: srv.Port(), From: "LifeOS <noreply@lifeos.test>", TLS: "none"})
	if err := m.Send(context.Background(), "ada@example.com", "Héllo", "line one\nline two"); err != nil {
		t.Fatal(err)
	}
	msgs := srv.Messages()
	if len(msgs) != 1 || msgs[0].To != "ada@example.com" || msgs[0].From != "noreply@lifeos.test" {
		t.Fatalf("messages: %+v", msgs)
	}
	if !strings.Contains(msgs[0].Data, "Subject: =?utf-8?q?H=C3=A9llo?=") || !strings.Contains(msgs[0].Data, "line one\r\nline two") {
		t.Errorf("message data:\n%s", msgs[0].Data)
	}
}

func TestSendRejectsHeaderInjection(t *testing.T) {
	m := mailer.New(mailer.Config{Host: "127.0.0.1", Port: 1, From: "x@y", TLS: "none"})
	if err := m.Send(context.Background(), "a@b.c\r\nBcc: victim@example.com", "s", "b"); err == nil {
		t.Error("recipient with CRLF must be rejected")
	}
}

func TestDisabledWithoutHost(t *testing.T) {
	if mailer.New(mailer.Config{From: "x@y"}).Enabled() {
		t.Error("mailer without host must be disabled")
	}
}
