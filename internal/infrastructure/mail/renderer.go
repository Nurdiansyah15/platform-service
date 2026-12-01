// Package mail berisi penyusun dan pengirim email.
package mail

import (
	"bytes"
	"fmt"
	"html/template"
	"strings"

	"platform-service/internal/app/port"
	"platform-service/internal/infrastructure/i18n"
)

// Renderer implements port.MailRenderer. Teks berasal dari locales (MAIL_<TEMPLATE>_*).
type Renderer struct {
	bundle *i18n.Bundle
}

func NewRenderer(bundle *i18n.Bundle) *Renderer { return &Renderer{bundle: bundle} }

var htmlTemplate = template.Must(template.New("mail").Parse(`<!doctype html>
<html><body style="font-family:Arial,sans-serif;color:#1f2937;line-height:1.5">
<p>{{.Greeting}}</p>
<p>{{.Body}}</p>
<p><a href="{{.Link}}" style="display:inline-block;padding:10px 18px;background:#2563eb;color:#ffffff;text-decoration:none;border-radius:6px">{{.Button}}</a></p>
<p style="font-size:13px;color:#6b7280">{{.Expiry}}<br>{{.Ignore}}</p>
</body></html>
`))

func (r *Renderer) Render(job port.MailJob) (port.MailMessage, error) {
	t := func(key string) string { return r.bundle.Translate(job.Locale, "MAIL_"+key) }
	name, app := clean(job.Name), clean(job.App)
	if app == "" {
		app = t("DEFAULT_APP")
	}
	v := struct{ Greeting, Body, Link, Button, Expiry, Ignore string }{
		Greeting: fmt.Sprintf(t("GREETING"), name),
		Body:     fmt.Sprintf(t(job.Template+"_BODY"), app),
		Link:     job.Link,
		Button:   t(job.Template + "_BUTTON"),
	}
	if job.Days > 0 {
		v.Body = fmt.Sprintf(t(job.Template+"_BODY"), app, job.Days)
	}
	if name == "" {
		v.Greeting = t("GREETING_ANONYMOUS")
	}
	if job.Minutes > 0 {
		v.Expiry, v.Ignore = fmt.Sprintf(t("EXPIRY"), job.Minutes), t("IGNORE")
		if days := job.Minutes / (24 * 60); days >= 2 {
			v.Expiry = fmt.Sprintf(t("EXPIRY_DAYS"), days)
		}
	}
	var html bytes.Buffer
	if err := htmlTemplate.Execute(&html, v); err != nil {
		return port.MailMessage{}, fmt.Errorf("mail: render: %w", err)
	}
	text := strings.TrimRight(strings.Join([]string{v.Greeting, v.Body, v.Link, v.Expiry, v.Ignore}, "\n\n"), "\n") + "\n"
	return port.MailMessage{To: job.To, Subject: fmt.Sprintf(t(job.Template+"_SUBJECT"), app), Text: text, HTML: html.String()}, nil
}

// clean — nama user, company, dan aplikasi tidak boleh menyisipkan baris atau tautan palsu ke email.
func clean(raw string) string {
	r := strings.NewReplacer("://", " ", "www.", " ", "<", " ", ">", " ")
	return strings.Join(strings.Fields(r.Replace(raw)), " ")
}
