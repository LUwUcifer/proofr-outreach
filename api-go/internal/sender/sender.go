// Package sender delivers one email via SMTP. It is intentionally narrow:
// it always delivers to the address the caller passes in, and the caller is
// the test-send handler, which always passes TEST_RECIPIENT — never a
// founder's address.
package sender

import (
	"crypto/tls"
	"fmt"
	"net"
	"net/smtp"
	"strings"
	"time"
)

// Message is one email to send.
type Message struct {
	To      string
	From    string
	Subject string
	Body    string
}

// Send delivers msg via SMTP. Uses plain SMTP with optional STARTTLS; Mailpit
// accepts everything on the configured port without auth.
func Send(host, port string, msg Message) error {
	if msg.To == "" {
		return fmt.Errorf("sender: recipient is empty")
	}
	addr := net.JoinHostPort(host, port)
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		return fmt.Errorf("sender: dial %s: %w", addr, err)
	}
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))

	c, err := smtp.NewClient(conn, host)
	if err != nil {
		return fmt.Errorf("sender: smtp client: %w", err)
	}
	defer c.Close()

	if ok, _ := c.Extension("STARTTLS"); ok {
		if err := c.StartTLS(&tls.Config{ServerName: host}); err != nil {
			return fmt.Errorf("sender: starttls: %w", err)
		}
	}

	if err := c.Mail(msg.From); err != nil {
		return fmt.Errorf("sender: mail from: %w", err)
	}
	if err := c.Rcpt(msg.To); err != nil {
		return fmt.Errorf("sender: rcpt to: %w", err)
	}
	w, err := c.Data()
	if err != nil {
		return fmt.Errorf("sender: data: %w", err)
	}
	if _, err := w.Write(buildRFC822(msg)); err != nil {
		return fmt.Errorf("sender: write: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("sender: close: %w", err)
	}
	return c.Quit()
}

func buildRFC822(msg Message) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "From: %s\r\n", msg.From)
	fmt.Fprintf(&b, "To: %s\r\n", msg.To)
	fmt.Fprintf(&b, "Subject: %s\r\n", msg.Subject)
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: text/plain; charset=UTF-8\r\n")
	b.WriteString("\r\n")
	b.WriteString(msg.Body)
	if !strings.HasSuffix(msg.Body, "\n") {
		b.WriteString("\r\n")
	}
	return []byte(b.String())
}
