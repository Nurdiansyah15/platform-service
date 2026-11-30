package mail

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"strings"
	"time"

	"platform-service/internal/app/port"
)

// Mode TLS koneksi SMTP.
const (
	TLSStartTLS = "starttls"
	TLSImplicit = "tls"
	TLSNone     = "none" // hanya untuk server lokal (mis. Mailpit)
)

type SMTPConfig struct {
	Host, Port, Username, Password string
	From                           string
	TLS                            string
	Timeout                        time.Duration
	// RootTLS menimpa konfigurasi TLS (test).
	RootTLS *tls.Config
}

// SMTPMailer implements port.Mailer.
type SMTPMailer struct {
	cfg  SMTPConfig
	from *mail.Address
}

func NewSMTPMailer(cfg SMTPConfig) (*SMTPMailer, error) {
	from, err := mail.ParseAddress(cfg.From)
	if err != nil {
		return nil, fmt.Errorf("mail: MAIL_FROM tidak valid: %w", err)
	}
	return &SMTPMailer{cfg: cfg, from: from}, nil
}

func (m *SMTPMailer) Send(ctx context.Context, msg port.MailMessage) error {
	to, err := mail.ParseAddress(msg.To)
	if err != nil {
		return errors.New("mail: alamat tujuan tidak valid")
	}
	body, err := m.build(to, msg)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(ctx, m.cfg.Timeout)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", net.JoinHostPort(m.cfg.Host, m.cfg.Port))
	if err != nil {
		return fmt.Errorf("mail: koneksi: %w", err)
	}
	defer conn.Close()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	tlsCfg := m.cfg.RootTLS
	if tlsCfg == nil {
		tlsCfg = &tls.Config{ServerName: m.cfg.Host, MinVersion: tls.VersionTLS12}
	}
	if m.cfg.TLS == TLSImplicit {
		conn = tls.Client(conn, tlsCfg)
	}
	c, err := smtp.NewClient(conn, m.cfg.Host)
	if err != nil {
		return fmt.Errorf("mail: smtp: %w", err)
	}
	defer c.Close()
	if m.cfg.TLS == TLSStartTLS {
		// Tanpa STARTTLS pengiriman dibatalkan, tidak diturunkan ke koneksi polos.
		if err := c.StartTLS(tlsCfg); err != nil {
			return fmt.Errorf("mail: starttls: %w", err)
		}
	}
	if m.cfg.Username != "" {
		if err := c.Auth(smtp.PlainAuth("", m.cfg.Username, m.cfg.Password, m.cfg.Host)); err != nil {
			return fmt.Errorf("mail: auth: %w", err)
		}
	}
	if err := c.Mail(m.from.Address); err != nil {
		return fmt.Errorf("mail: from: %w", err)
	}
	if err := c.Rcpt(to.Address); err != nil {
		return fmt.Errorf("mail: rcpt: %w", err)
	}
	w, err := c.Data()
	if err != nil {
		return fmt.Errorf("mail: data: %w", err)
	}
	if _, err := w.Write(body); err != nil {
		return fmt.Errorf("mail: data: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("mail: data: %w", err)
	}
	// Pesan sudah diterima server; kegagalan QUIT tidak boleh memicu kirim ulang.
	_ = c.Quit()
	return nil
}

func (m *SMTPMailer) build(to *mail.Address, msg port.MailMessage) ([]byte, error) {
	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		return nil, fmt.Errorf("mail: message id: %w", err)
	}
	domain := m.from.Address[strings.LastIndex(m.from.Address, "@")+1:]

	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for _, h := range [][2]string{
		{"From", m.from.String()},
		{"To", to.String()},
		// QEncoding meng-encode CR/LF, sehingga subjek tidak bisa menyisipkan header.
		{"Subject", mime.QEncoding.Encode("utf-8", msg.Subject)},
		{"Date", time.Now().UTC().Format(time.RFC1123Z)},
		{"Message-ID", "<" + hex.EncodeToString(id) + "@" + domain + ">"},
		{"MIME-Version", "1.0"},
		{"Auto-Submitted", "auto-generated"},
		{"Content-Type", "multipart/alternative; boundary=" + w.Boundary()},
	} {
		fmt.Fprintf(&buf, "%s: %s\r\n", h[0], h[1])
	}
	buf.WriteString("\r\n")
	for _, part := range [][2]string{{"text/plain", msg.Text}, {"text/html", msg.HTML}} {
		pw, err := w.CreatePart(textproto.MIMEHeader{
			"Content-Type":              {part[0] + "; charset=utf-8"},
			"Content-Transfer-Encoding": {"quoted-printable"},
		})
		if err != nil {
			return nil, fmt.Errorf("mail: part: %w", err)
		}
		qp := quotedprintable.NewWriter(pw)
		if _, err := qp.Write([]byte(part[1])); err != nil {
			return nil, fmt.Errorf("mail: part: %w", err)
		}
		if err := qp.Close(); err != nil {
			return nil, fmt.Errorf("mail: part: %w", err)
		}
	}
	if err := w.Close(); err != nil {
		return nil, fmt.Errorf("mail: part: %w", err)
	}
	return buf.Bytes(), nil
}

// LogMailer menulis email ke log, termasuk link-nya. Hanya untuk development tanpa SMTP.
type LogMailer struct {
	log *slog.Logger
}

func NewLogMailer(log *slog.Logger) *LogMailer { return &LogMailer{log: log} }

func (m *LogMailer) Send(_ context.Context, msg port.MailMessage) error {
	m.log.Info("email (SMTP belum diatur)", slog.String("to", msg.To), slog.String("subject", msg.Subject), slog.String("text", msg.Text))
	return nil
}
