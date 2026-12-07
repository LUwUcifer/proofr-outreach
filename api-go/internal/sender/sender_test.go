package sender

import (
	"bufio"
	"bytes"
	"net"
	"strings"
	"sync"
	"testing"

	"github.com/luwucifer/proofr-outreach/api-go/internal/models"
)

type DraftDetail struct {
	models.Draft
	OutreachID string `json:"outreach_id,omitempty"`
	MatchID    string `json:"match_id"`
}

// fakeSMTPServer starts a minimal RFC 5321 responder and returns its address
// plus a channel that receives the DATA payload of each message.
func fakeSMTPServer(t *testing.T) (addr string, got <-chan string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })

	out := make(chan string, 1)
	var once sync.Once
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		w := bufio.NewWriter(conn)
		_, _ = w.WriteString("220 localhost ESMTP\r\n")
		_ = w.Flush()
		r := bufio.NewReader(conn)
		inData := false
		var body bytes.Buffer
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			if inData {
				if line == ".\r\n" {
					inData = false
					_, _ = w.WriteString("250 OK\r\n")
					_ = w.Flush()
					once.Do(func() { out <- body.String() })
					body.Reset()
					continue
				}
				body.WriteString(line)
				continue
			}
			switch {
			case strings.HasPrefix(line, "EHLO"), strings.HasPrefix(line, "HELO"):
				_, _ = w.WriteString("250-localhost\r\n250 OK\r\n")
			case strings.HasPrefix(line, "MAIL FROM"), strings.HasPrefix(line, "RCPT TO"):
				_, _ = w.WriteString("250 OK\r\n")
			case strings.HasPrefix(line, "DATA"):
				_, _ = w.WriteString("354 send data\r\n")
				inData = true
			case strings.HasPrefix(line, "QUIT"):
				_, _ = w.WriteString("221 Bye\r\n")
				_ = w.Flush()
				return
			default:
				_, _ = w.WriteString("250 OK\r\n")
			}
			_ = w.Flush()
		}
	}()
	return ln.Addr().String(), out
}

func TestSendDeliversMessage(t *testing.T) {
	addr, got := fakeSMTPServer(t)
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatal(err)
	}
	err = Send(host, port, Message{
		To:      "you@example.com",
		From:    "demo@proofr.local",
		Subject: "Test",
		Body:    "Hello body",
	})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case data := <-got:
		for _, want := range []string{"To: you@example.com", "Subject: Test", "Hello body"} {
			if !strings.Contains(data, want) {
				t.Fatalf("missing %q in payload:\n%s", want, data)
			}
		}
	default:
		t.Fatalf("no message delivered")
	}
}

func TestEmptyRecipientFails(t *testing.T) {
	if err := Send("127.0.0.1", "1", Message{To: "", From: "x", Subject: "s", Body: "b"}); err == nil {
		t.Fatalf("expected error for empty recipient")
	}
}
