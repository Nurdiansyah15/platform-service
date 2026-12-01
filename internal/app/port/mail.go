package port

import (
	"context"
	"time"
)

// Jenis pekerjaan di antrean email.
const (
	// MailJobForgot — permintaan lupa password. Akun dicari di worker, bukan di request, sehingga
	// langkah dan waktu respons request sama untuk akun yang ada maupun tidak.
	MailJobForgot = "password_forgot"
	// MailJobRegister — permintaan pendaftaran mandiri; sama seperti lupa password, akun dicari di worker.
	MailJobRegister = "register"
	MailJobMessage  = "message"
)

// Template email (teks di locales/*.json dengan awalan MAIL_<TEMPLATE>_).
const (
	MailTemplatePasswordReset = "PASSWORD_RESET"
	MailTemplateVerifyEmail   = "VERIFY_EMAIL"
	MailTemplateActivation    = "ACTIVATION"
	MailTemplateInvitation    = "INVITATION"
	MailTemplateEmailChange   = "EMAIL_CHANGE"
	MailTemplateRegister      = "REGISTER"
	// MailTemplateAccountExists — pendaftaran memakai email yang sudah punya akun (tanpa token).
	MailTemplateAccountExists = "ACCOUNT_EXISTS"
	// MailTemplateTrialEnding — pemberitahuan trial akan berakhir (tanpa token).
	MailTemplateTrialEnding = "TRIAL_ENDING"
	// MailTemplateEmailChanged — pemberitahuan ke alamat lama (tanpa token).
	MailTemplateEmailChanged = "EMAIL_CHANGED"
)

// MailJob — isi satu baris antrean (disimpan terenkripsi).
type MailJob struct {
	Kind   string `json:"kind"`
	Locale string `json:"locale"`
	// MailJobForgot, MailJobRegister
	Identifier string `json:"identifier,omitempty"`
	Solution   string `json:"solution,omitempty"`
	// MailJobMessage
	Template string `json:"template,omitempty"`
	To       string `json:"to,omitempty"`
	Name     string `json:"name,omitempty"`
	App      string `json:"app,omitempty"`
	Link     string `json:"link,omitempty"`
	Minutes  int    `json:"minutes,omitempty"`
	// Days — angka di isi email (MailTemplateTrialEnding).
	Days int `json:"days,omitempty"`
}

// MailQueue menaruh pekerjaan ke antrean; ikut transaksi di context.
type MailQueue interface {
	// Enabled = false bila pengiriman email dimatikan (mis. on-prem tanpa SMTP).
	Enabled() bool
	Enqueue(ctx context.Context, job MailJob, expiresAt time.Time) error
}

type QueuedMail struct {
	ID           string
	Job          MailJob
	AttemptCount int
	ExpiresAt    time.Time
}

// MailOutbox dipakai worker.
type MailOutbox interface {
	// ClaimDue mengambil pekerjaan jatuh tempo dan menyembunyikannya selama lease. Payload yang
	// tidak bisa dibaca langsung ditandai dead.
	ClaimDue(ctx context.Context, now time.Time, lease time.Duration, limit int) ([]QueuedMail, error)
	MarkSent(ctx context.Context, id string, now time.Time) error
	// MarkFailed menjadwalkan ulang; nextAttempt nil = dead.
	MarkFailed(ctx context.Context, id, reason string, nextAttempt *time.Time, now time.Time) error
}

type MailMessage struct {
	To, Subject, Text, HTML string
}

// Mailer mengirim satu email.
type Mailer interface {
	Send(ctx context.Context, m MailMessage) error
}

// MailRenderer menyusun isi email dari pekerjaan sesuai bahasa.
type MailRenderer interface {
	Render(job MailJob) (MailMessage, error)
}
