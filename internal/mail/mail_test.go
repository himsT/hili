package mail

import (
	"context"
	"strings"
	"testing"

	"hili/internal/config"
)

func TestLogModeReturnsNil(t *testing.T) {
	s := New(config.Mail{Mode: "log"})
	if err := s.Send(context.Background(), Message{To: "a@example.test", Subject: "s", Text: "body"}); err != nil {
		t.Fatalf("log send: %v", err)
	}
}

func TestSMTPRequiresConfiguration(t *testing.T) {
	s := New(config.Mail{Mode: "smtp"})
	if err := s.Send(context.Background(), Message{To: "a@example.test", Subject: "s", Text: "body"}); err == nil {
		t.Fatal("unconfigured smtp accepted message")
	}
}

func TestBuildMessageStripsHeaderInjection(t *testing.T) {
	raw := buildMessage("sender@example.test", Message{
		To:      "to@example.test\r\nBcc: evil@example.test",
		Subject: "hello\r\nX-Evil: 1",
		Text:    "line one\nline two",
	})
	text := string(raw)
	if strings.Contains(text, "\r\nBcc:") || strings.Contains(text, "\r\nX-Evil:") {
		t.Fatalf("header injection survived: %q", text)
	}
	if !strings.Contains(text, "line one\r\nline two") {
		t.Fatalf("body not CRLF encoded: %q", text)
	}
}
