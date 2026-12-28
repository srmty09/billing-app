package mailer

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"time"
)

type Config struct {
	Host      string
	Port      int
	Username  string
	Password  string
	FromName  string
	FromEmail string
}

type Message struct {
	To             string
	Subject        string
	TextBody       string
	HTMLBody       string
	AttachmentName string
	AttachmentMIME string
	AttachmentData []byte
}

func NormalizePassword(host, pass string) string {
	trimmed := strings.TrimSpace(pass)
	if strings.Contains(strings.ToLower(host), "gmail.com") {
		return strings.ReplaceAll(trimmed, " ", "")
	}
	return trimmed
}

func ValidateConfig(cfg Config) error {
	host := strings.TrimSpace(cfg.Host)
	if host == "" {
		return errors.New("SMTP host is required (e.g. smtp.gmail.com)")
	}
	if cfg.Port < 1 || cfg.Port > 65535 {
		return errors.New("SMTP port must be between 1 and 65535")
	}
	from := strings.TrimSpace(cfg.FromEmail)
	if from == "" {
		from = strings.TrimSpace(cfg.Username)
	}
	if from == "" {
		return errors.New("SMTP username or sender email is required")
	}
	if _, err := mail.ParseAddress(from); err != nil {
		return fmt.Errorf("invalid sender email: %w", err)
	}
	if strings.TrimSpace(cfg.Username) != "" && strings.TrimSpace(cfg.Password) == "" {
		return errors.New("SMTP password / app password is required")
	}
	return nil
}

func hasCRLF(s string) bool {
	return strings.ContainsAny(s, "\r\n")
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func writeBase64Wrapped(buf *bytes.Buffer, data []byte) {
	enc := base64.StdEncoding.EncodeToString(data)
	for i := 0; i < len(enc); i += 76 {
		end := i + 76
		if end > len(enc) {
			end = len(enc)
		}
		buf.WriteString(enc[i:end])
		buf.WriteString("\r\n")
	}
}

func sanitizeFilename(name string) string {
	var b strings.Builder
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' {
			b.WriteRune(r)
		} else {
			b.WriteRune('-')
		}
	}
	s := strings.Trim(b.String(), "-.")
	if s == "" {
		return "invoice.pdf"
	}
	return s
}

func BuildMIME(cfg Config, msg Message) (string, string, []byte, error) {
	fromAddr := strings.TrimSpace(cfg.FromEmail)
	if fromAddr == "" {
		fromAddr = strings.TrimSpace(cfg.Username)
	}
	if _, err := mail.ParseAddress(fromAddr); err != nil {
		return "", "", nil, fmt.Errorf("invalid sender email: %w", err)
	}
	toParsed, err := mail.ParseAddress(strings.TrimSpace(msg.To))
	if err != nil {
		return "", "", nil, fmt.Errorf("invalid recipient email: %w", err)
	}
	if hasCRLF(msg.Subject) || hasCRLF(cfg.FromName) || hasCRLF(fromAddr) || hasCRLF(toParsed.Address) {
		return "", "", nil, errors.New("invalid characters in email header")
	}

	fromHeader := fromAddr
	if name := strings.TrimSpace(cfg.FromName); name != "" {
		fromHeader = (&mail.Address{Name: name, Address: fromAddr}).String()
	}

	domain := "localhost"
	if at := strings.LastIndex(fromAddr, "@"); at > 0 && at < len(fromAddr)-1 {
		domain = fromAddr[at+1:]
	}

	mixedBoundary := "mix_" + randomHex(12)
	altBoundary := "alt_" + randomHex(12)

	var buf bytes.Buffer
	fmt.Fprintf(&buf, "From: %s\r\n", fromHeader)
	fmt.Fprintf(&buf, "To: %s\r\n", toParsed.String())
	fmt.Fprintf(&buf, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", msg.Subject))
	fmt.Fprintf(&buf, "Date: %s\r\n", time.Now().Format(time.RFC1123Z))
	fmt.Fprintf(&buf, "Message-ID: <%s@%s>\r\n", randomHex(12), domain)
	buf.WriteString("MIME-Version: 1.0\r\n")

	if len(msg.AttachmentData) > 0 {
		fmt.Fprintf(&buf, "Content-Type: multipart/mixed; boundary=%q\r\n\r\n", mixedBoundary)
		fmt.Fprintf(&buf, "--%s\r\n", mixedBoundary)
	}

	if strings.TrimSpace(msg.HTMLBody) != "" {
		fmt.Fprintf(&buf, "Content-Type: multipart/alternative; boundary=%q\r\n\r\n", altBoundary)

		fmt.Fprintf(&buf, "--%s\r\n", altBoundary)
		buf.WriteString("Content-Type: text/plain; charset=UTF-8\r\n")
		buf.WriteString("Content-Transfer-Encoding: base64\r\n\r\n")
		writeBase64Wrapped(&buf, []byte(msg.TextBody))
		buf.WriteString("\r\n")

		fmt.Fprintf(&buf, "--%s\r\n", altBoundary)
		buf.WriteString("Content-Type: text/html; charset=UTF-8\r\n")
		buf.WriteString("Content-Transfer-Encoding: base64\r\n\r\n")
		writeBase64Wrapped(&buf, []byte(msg.HTMLBody))
		buf.WriteString("\r\n")

		fmt.Fprintf(&buf, "--%s--\r\n", altBoundary)
	} else {
		buf.WriteString("Content-Type: text/plain; charset=UTF-8\r\n")
		buf.WriteString("Content-Transfer-Encoding: base64\r\n\r\n")
		writeBase64Wrapped(&buf, []byte(msg.TextBody))
		buf.WriteString("\r\n")
	}

	if len(msg.AttachmentData) > 0 {
		fname := sanitizeFilename(msg.AttachmentName)
		attMIME := strings.TrimSpace(msg.AttachmentMIME)
		if attMIME == "" {
			attMIME = "application/pdf"
		}
		fmt.Fprintf(&buf, "--%s\r\n", mixedBoundary)
		fmt.Fprintf(&buf, "Content-Type: %s; name=%q\r\n", attMIME, fname)
		buf.WriteString("Content-Transfer-Encoding: base64\r\n")
		fmt.Fprintf(&buf, "Content-Disposition: attachment; filename=%q\r\n\r\n", fname)
		writeBase64Wrapped(&buf, msg.AttachmentData)
		fmt.Fprintf(&buf, "--%s--\r\n", mixedBoundary)
	}

	return fromAddr, toParsed.Address, buf.Bytes(), nil
}

func Send(ctx context.Context, cfg Config, msg Message) error {
	if err := ValidateConfig(cfg); err != nil {
		return err
	}
	host := strings.TrimSpace(cfg.Host)
	addr := net.JoinHostPort(host, fmt.Sprintf("%d", cfg.Port))
	fromAddr, toAddr, raw, err := BuildMIME(cfg, msg)
	if err != nil {
		return err
	}

	dialer := &net.Dialer{Timeout: 12 * time.Second}
	tlsCfg := &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}

	var conn net.Conn
	if cfg.Port == 465 {
		conn, err = tls.DialWithDialer(dialer, "tcp", addr, tlsCfg)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("could not connect to %s: %w", addr, err)
	}
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	} else {
		_ = conn.SetDeadline(time.Now().Add(25 * time.Second))
	}

	client, err := smtp.NewClient(conn, host)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("SMTP handshake failed: %w", err)
	}
	defer client.Close()

	if cfg.Port != 465 {
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err := client.StartTLS(tlsCfg); err != nil {
				return fmt.Errorf("STARTTLS failed: %w", err)
			}
		}
	}

	if user := strings.TrimSpace(cfg.Username); user != "" {
		pass := NormalizePassword(host, cfg.Password)
		auth := smtp.PlainAuth("", user, pass, host)
		if err := client.Auth(auth); err != nil {
			if strings.Contains(strings.ToLower(host), "gmail.com") {
				return fmt.Errorf("Gmail login failed — enable 2-Step Verification and use a 16-character App Password (%w)", err)
			}
			return fmt.Errorf("SMTP authentication failed: %w", err)
		}
	}

	if err := client.Mail(fromAddr); err != nil {
		return fmt.Errorf("SMTP sender rejected: %w", err)
	}
	if err := client.Rcpt(toAddr); err != nil {
		return fmt.Errorf("SMTP recipient rejected: %w", err)
	}
	wc, err := client.Data()
	if err != nil {
		return fmt.Errorf("SMTP data error: %w", err)
	}
	if _, err := wc.Write(raw); err != nil {
		_ = wc.Close()
		return fmt.Errorf("SMTP write error: %w", err)
	}
	if err := wc.Close(); err != nil {
		return fmt.Errorf("SMTP send error: %w", err)
	}
	_ = client.Quit()
	return nil
}
