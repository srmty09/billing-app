package mailer

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestNormalizePasswordGmail(t *testing.T) {
	got := NormalizePassword("smtp.gmail.com", "abcd efgh ijkl mnop")
	if got != "abcdefghijklmnop" {
		t.Fatalf("expected spaces stripped for Gmail, got %q", got)
	}
	other := NormalizePassword("smtp.zoho.in", "my pass word")
	if other != "my pass word" {
		t.Fatalf("expected spaces preserved for non-Gmail, got %q", other)
	}
}

func TestBuildMIMEWithAttachment(t *testing.T) {
	cfg := Config{
		Host:      "smtp.gmail.com",
		Port:      587,
		Username:  "shop@gmail.com",
		Password:  "abcd efgh ijkl mnop",
		FromName:  "Sun Qwin Enterprises",
		FromEmail: "shop@gmail.com",
	}
	pdf := []byte("%PDF-1.4 sample invoice bytes")
	msg := Message{
		To:             "client@example.com",
		Subject:        "Tax Invoice INV-2026-0004 — ₹105.00",
		TextBody:       "Hello, attached is your invoice.",
		HTMLBody:       "<p>Hello, attached is your invoice.</p>",
		AttachmentName: "INV-2026-0004.pdf",
		AttachmentMIME: "application/pdf",
		AttachmentData: pdf,
	}

	from, to, raw, err := BuildMIME(cfg, msg)
	if err != nil {
		t.Fatalf("BuildMIME error: %v", err)
	}
	if from != "shop@gmail.com" || to != "client@example.com" {
		t.Fatalf("unexpected envelope: from=%q to=%q", from, to)
	}
	s := string(raw)
	if !strings.Contains(s, "multipart/mixed") {
		t.Fatal("missing multipart/mixed")
	}
	if !strings.Contains(s, "multipart/alternative") {
		t.Fatal("missing multipart/alternative")
	}
	if !strings.Contains(s, `filename="INV-2026-0004.pdf"`) {
		t.Fatal("missing PDF attachment filename")
	}
	wantB64 := base64.StdEncoding.EncodeToString(pdf)
	if !strings.Contains(s, wantB64) {
		t.Fatal("missing base64 PDF payload")
	}
}

func TestBuildMIMERejectsHeaderInjection(t *testing.T) {
	cfg := Config{Host: "smtp.example.com", Port: 587, Username: "a@b.com", Password: "secret"}
	_, _, _, err := BuildMIME(cfg, Message{
		To:       "c@d.com",
		Subject:  "Invoice\r\nBcc: evil@attacker.com",
		TextBody: "Hi",
	})
	if err == nil {
		t.Fatal("expected CRLF injection error")
	}
}
