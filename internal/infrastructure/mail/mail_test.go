package mail_test

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/http/httptest"
	netmail "net/mail"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"platform-service/internal/app/port"
	"platform-service/internal/infrastructure/i18n"
	"platform-service/internal/infrastructure/mail"
	"platform-service/internal/testhelper"
)

// smtpServer palsu: mencatat perintah dan isi pesan. startTLS=false → tidak menawarkan STARTTLS.
type smtpServer struct {
	addr     string
	commands chan string
	data     chan string
}

func startSMTP(t *testing.T, startTLS bool) (*smtpServer, *tls.Config) {
	t.Helper()
	// Sertifikat self-signed dari httptest (127.0.0.1 / example.com).
	ts := httptest.NewTLSServer(nil)
	ts.Close()
	cert := ts.TLS.Certificates[0]
	pool := x509.NewCertPool()
	pool.AddCert(ts.Certificate())

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })
	s := &smtpServer{addr: ln.Addr().String(), commands: make(chan string, 50), data: make(chan string, 1)}
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		c := conn
		r := bufio.NewReader(c)
		say := func(l string) { _, _ = io.WriteString(c, l+"\r\n") }
		say("220 test")
		secure := false
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			line = strings.TrimSpace(line)
			s.commands <- line
			switch verb := strings.ToUpper(strings.SplitN(line, " ", 2)[0]); verb {
			case "EHLO":
				say("250-test")
				if startTLS && !secure {
					say("250-STARTTLS")
				}
				say("250 AUTH PLAIN")
			case "STARTTLS":
				if !startTLS {
					say("502 no")
					continue
				}
				say("220 go")
				tc := tls.Server(c, &tls.Config{Certificates: []tls.Certificate{cert}})
				c, r, secure = tc, bufio.NewReader(tc), true
			case "DATA":
				say("354 go")
				var b strings.Builder
				for {
					l, err := r.ReadString('\n')
					if err != nil {
						return
					}
					if l == ".\r\n" {
						break
					}
					b.WriteString(l)
				}
				s.data <- b.String()
				say("250 ok")
			case "AUTH":
				say("235 ok")
			case "QUIT":
				say("221 bye")
				return
			default:
				say("250 ok")
			}
		}
	}()
	return s, &tls.Config{RootCAs: pool, ServerName: "example.com", MinVersion: tls.VersionTLS12}
}

func newMailer(t *testing.T, s *smtpServer, tlsCfg *tls.Config) *mail.SMTPMailer {
	t.Helper()
	host, p, err := net.SplitHostPort(s.addr)
	require.NoError(t, err)
	m, err := mail.NewSMTPMailer(mail.SMTPConfig{Host: host, Port: p, Username: "u", Password: "p",
		From: "Platform <no-reply@example.com>", TLS: mail.TLSStartTLS, Timeout: 3 * time.Second, RootTLS: tlsCfg})
	require.NoError(t, err)
	return m
}

func TestSMTPMailer_SendsMultipartOverTLS(t *testing.T) {
	s, tlsCfg := startSMTP(t, true)
	long := "https://console.test/reset-password#token=" + strings.Repeat("a", 43)
	err := newMailer(t, s, tlsCfg).Send(context.Background(), port.MailMessage{
		To: "budi@example.com", Subject: "Réset\r\nBcc: korban@example.com", Text: "Halo é\n.\n" + long, HTML: `<a href="` + long + `">x</a>`,
	})
	require.NoError(t, err)

	raw := <-s.data
	msg, err := netmail.ReadMessage(strings.NewReader(raw))
	require.NoError(t, err)
	assert.Empty(t, msg.Header.Get("Bcc"), "subjek tidak bisa menyisipkan header")
	assert.Equal(t, "<budi@example.com>", msg.Header.Get("To"))
	_, params, err := mime.ParseMediaType(msg.Header.Get("Content-Type"))
	require.NoError(t, err)
	mr := multipart.NewReader(msg.Body, params["boundary"])
	var parts []string
	for {
		p, err := mr.NextRawPart()
		if errors.Is(err, io.EOF) {
			break
		}
		require.NoError(t, err)
		b, err := io.ReadAll(quotedprintable.NewReader(p))
		require.NoError(t, err)
		parts = append(parts, string(b))
	}
	require.Len(t, parts, 2)
	assert.Contains(t, parts[0], long, "link utuh")
	assert.Contains(t, parts[1], long)

	close(s.commands)
	var cmds []string
	for c := range s.commands {
		cmds = append(cmds, strings.ToUpper(strings.SplitN(c, " ", 2)[0]))
	}
	assert.Equal(t, []string{"EHLO", "STARTTLS", "EHLO", "AUTH", "MAIL", "RCPT", "DATA", "QUIT"}, cmds)
}

func TestSMTPMailer_RefusesPlaintext(t *testing.T) {
	s, tlsCfg := startSMTP(t, false)
	err := newMailer(t, s, tlsCfg).Send(context.Background(), port.MailMessage{To: "budi@example.com", Subject: "x", Text: "x"})
	assert.ErrorContains(t, err, "starttls")
	assert.Empty(t, s.data)
}

func TestSMTPMailer_RejectsUntrustedCertificate(t *testing.T) {
	s, _ := startSMTP(t, true)
	err := newMailer(t, s, &tls.Config{ServerName: "example.com", MinVersion: tls.VersionTLS12}).
		Send(context.Background(), port.MailMessage{To: "budi@example.com", Subject: "x", Text: "x"})
	assert.Error(t, err)
	assert.Empty(t, s.data)
}

func TestSMTPMailer_InvalidRecipient(t *testing.T) {
	s, tlsCfg := startSMTP(t, true)
	err := newMailer(t, s, tlsCfg).Send(context.Background(), port.MailMessage{To: "a@b.c\r\nRCPT TO:<x@y.z>", Subject: "x"})
	assert.Error(t, err)
}

func TestRenderer(t *testing.T) {
	bundle, err := i18n.Load(testhelper.LocalesDir())
	require.NoError(t, err)
	r := mail.NewRenderer(bundle)
	link := "https://console.test/reset-password#token=abc"
	for _, tpl := range []string{port.MailTemplatePasswordReset, port.MailTemplateVerifyEmail, port.MailTemplateActivation, port.MailTemplateInvitation, port.MailTemplateEmailChange, port.MailTemplateEmailChanged, port.MailTemplateRegister, port.MailTemplateAccountExists} {
		for _, locale := range []string{"id", "en"} {
			msg, err := r.Render(port.MailJob{Template: tpl, Locale: locale, To: "a@b.co", Link: link, App: "Kasir", Minutes: 30,
				Name: "Budi <b>x</b>\nhttps://jahat.test"})
			require.NoError(t, err)
			for _, body := range []string{msg.Subject, msg.Text, msg.HTML} {
				assert.NotContains(t, body, "MAIL_", "semua teks punya terjemahan")
				assert.NotContains(t, body, "%!", "format cocok")
				assert.NotContains(t, body, "https://jahat.test", "nama tidak bisa menyisipkan tautan")
				assert.NotContains(t, body, "<b>")
			}
			assert.Contains(t, msg.Subject, "Kasir")
			assert.Contains(t, msg.Text, link)
			assert.Contains(t, msg.HTML, `href="`+link+`"`)
		}
	}
}
