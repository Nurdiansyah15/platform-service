// Package importclient adalah klien referensi impor company (docs/domain/solution-import.md, panduan
// web/content/docs/16.impor-company.md). Perilakunya meniru adapter solution yang benar: dry run lalu apply
// dengan expect_plan_fingerprint, retry dengan bundle yang sama persis, lalu menyimpan refs sebelum
// complete. Dipakai uji kontrak end-to-end (F9); bukan bagian aplikasi.
package importclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

// Client memanggil API impor satu solution dengan satu token (service org:import atau platform admin).
type Client struct {
	BaseURL    string // mis. http://127.0.0.1:1234 (tanpa /api/v1)
	SolutionID string
	Token      string
	HTTP       *http.Client
	// MaxAttempts — percobaan per apply (default 5). Backoff awal (default 50 ms), dilipatgandakan.
	MaxAttempts int
	Backoff     time.Duration
}

// FieldError — galat / peringatan per path.
type FieldError struct {
	Path string `json:"path"`
	Code string `json:"code"`
}

// PlanEntry — satu baris rencana.
type PlanEntry struct {
	Ref        string   `json:"ref"`
	Action     string   `json:"action"`
	PlatformID *string  `json:"platform_id"`
	Fields     []string `json:"fields"`
	Kept       []string `json:"kept"`
}

// Result — isi data respons apply / dry run / detail / complete / revert.
type Result struct {
	HTTPStatus      int                        `json:"-"`
	Attempts        int                        `json:"-"`
	DryRun          bool                       `json:"dry_run"`
	Valid           bool                       `json:"valid"`
	PlanFingerprint string                     `json:"plan_fingerprint"`
	Plan            map[string]json.RawMessage `json:"plan"`
	ErrorCode       string                     `json:"error_code"`
	Errors          []FieldError               `json:"errors"`
	ImportID        string                     `json:"import_id"`
	Status          string                     `json:"status"`
	CompanyID       string                     `json:"company_id"`
	Run             int                        `json:"run"`
	Replay          bool                       `json:"replay"`
	Counts          map[string]map[string]int  `json:"counts"`
	Warnings        []FieldError               `json:"warnings"`
	Refs            struct {
		Company  map[string]*string `json:"company"`
		Branches map[string]*string `json:"branches"`
		Roles    map[string]*string `json:"roles"`
		Users    map[string]*string `json:"users"`
	} `json:"refs"`
	RevertCounts map[string]int `json:"revert_counts"`
}

// Entries membaca rencana satu jenis entitas (company, branches, roles, users, assignments).
func (r *Result) Entries(kind string) []PlanEntry {
	var out []PlanEntry
	_ = json.Unmarshal(r.Plan[kind], &out)
	return out
}

// APIError — respons galat platform ({error_code, errors}).
type APIError struct {
	HTTPStatus int
	ErrorCode  string
	Errors     json.RawMessage
}

func (e *APIError) Error() string {
	return fmt.Sprintf("importclient: HTTP %d %s %s", e.HTTPStatus, e.ErrorCode, string(e.Errors))
}

// FieldErrors — errors sebagai daftar {path, code} (IMPORT_INVALID); nil untuk bentuk lain.
func (e *APIError) FieldErrors() []FieldError {
	var out []FieldError
	_ = json.Unmarshal(e.Errors, &out)
	return out
}

// Code mengembalikan error_code bila err adalah APIError.
func Code(err error) string {
	var ae *APIError
	if errors.As(err, &ae) {
		return ae.ErrorCode
	}
	return ""
}

func (c *Client) path(suffix string) string {
	return c.BaseURL + "/api/v1/solutions/" + c.SolutionID + "/imports" + suffix
}

func (c *Client) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return http.DefaultClient
}

// do mengirim satu request dan mengurai envelope. Galat transport dikembalikan apa adanya.
func (c *Client) do(ctx context.Context, method, url string, body []byte, out any) (int, error) {
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, rd)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return resp.StatusCode, err
	}
	var env struct {
		Data      json.RawMessage `json:"data"`
		Meta      json.RawMessage `json:"meta"`
		ErrorCode string          `json:"error_code"`
		Errors    json.RawMessage `json:"errors"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return resp.StatusCode, fmt.Errorf("importclient: respons bukan JSON (HTTP %d): %w", resp.StatusCode, err)
	}
	if resp.StatusCode >= 300 {
		return resp.StatusCode, &APIError{HTTPStatus: resp.StatusCode, ErrorCode: env.ErrorCode, Errors: env.Errors}
	}
	if out != nil {
		if m, ok := out.(*page); ok {
			m.data, m.meta = env.Data, env.Meta
			return resp.StatusCode, nil
		}
		if err := json.Unmarshal(env.Data, out); err != nil {
			return resp.StatusCode, err
		}
	}
	return resp.StatusCode, nil
}

// DryRun — tanpa efek; bundle yang ditolak tetap Result dengan Valid = false.
func (c *Client) DryRun(ctx context.Context, bundle []byte) (*Result, error) {
	var r Result
	status, err := c.do(ctx, http.MethodPost, c.path("/dry-run"), bundle, &r)
	r.HTTPStatus, r.Attempts = status, 1
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// retryable — galat yang aman diulang dengan bundle yang sama: transport (respons hilang), 5xx, kunci
// impor masih dipegang.
func retryable(err error) bool {
	var ae *APIError
	if !errors.As(err, &ae) {
		return true
	}
	return ae.HTTPStatus >= 500 || ae.ErrorCode == "IMPORT_IN_PROGRESS"
}

// Apply mengirim bundle (byte yang sama di setiap percobaan). Galat transport, 5xx, dan IMPORT_IN_PROGRESS
// diulang dengan backoff; galat lain dikembalikan. fingerprint kosong = tanpa kunci rencana.
func (c *Client) Apply(ctx context.Context, bundle []byte, fingerprint string) (*Result, error) {
	target := c.path("")
	if fingerprint != "" {
		target += "?expect_plan_fingerprint=" + url.QueryEscape(fingerprint)
	}
	attempts, backoff := c.MaxAttempts, c.Backoff
	if attempts <= 0 {
		attempts = 5
	}
	if backoff <= 0 {
		backoff = 50 * time.Millisecond
	}
	var lastErr error
	for i := 1; i <= attempts; i++ {
		var r Result
		status, err := c.do(ctx, http.MethodPost, target, bundle, &r)
		if err == nil {
			r.HTTPStatus, r.Attempts = status, i
			return &r, nil
		}
		if !retryable(err) {
			return nil, err
		}
		lastErr = err
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(backoff):
		}
		backoff *= 2
	}
	return nil, fmt.Errorf("importclient: menyerah setelah %d percobaan: %w", attempts, lastErr)
}

// Migrate — langkah 3–5 panduan: dry run (harus valid), apply dengan plan_fingerprint, lalu seluruh refs.
func (c *Client) Migrate(ctx context.Context, bundle []byte) (*Result, []Ref, error) {
	dry, err := c.DryRun(ctx, bundle)
	if err != nil {
		return nil, nil, err
	}
	if !dry.Valid {
		return dry, nil, fmt.Errorf("importclient: dry run tidak valid: %s %v", dry.ErrorCode, dry.Errors)
	}
	res, err := c.Apply(ctx, bundle, dry.PlanFingerprint)
	if err != nil {
		return nil, nil, err
	}
	refs, err := c.Refs(ctx, res.ImportID, "")
	if err != nil {
		return res, nil, err
	}
	return res, refs, nil
}

// Get — detail impor.
func (c *Client) Get(ctx context.Context, importID string) (*Result, error) {
	var r Result
	status, err := c.do(ctx, http.MethodGet, c.path("/"+importID), nil, &r)
	r.HTTPStatus = status
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// Complete — langkah 6 panduan. Idempotent.
func (c *Client) Complete(ctx context.Context, importID string) (*Result, error) {
	return c.action(ctx, importID, "complete")
}

// Revert — hanya token platform admin.
func (c *Client) Revert(ctx context.Context, importID string) (*Result, error) {
	return c.action(ctx, importID, "revert")
}

func (c *Client) action(ctx context.Context, importID, action string) (*Result, error) {
	var r Result
	status, err := c.do(ctx, http.MethodPost, c.path("/"+importID+"/"+action), nil, &r)
	r.HTTPStatus = status
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// Ref — satu pemetaan ref → id platform.
type Ref struct {
	EntityType  string `json:"entity_type"`
	ExternalRef string `json:"external_ref"`
	PlatformID  string `json:"platform_id"`
	Origin      string `json:"origin"`
}

type page struct {
	data, meta json.RawMessage
}

// Refs membaca seluruh halaman refs (entityType kosong = semua jenis).
func (c *Client) Refs(ctx context.Context, importID, entityType string) ([]Ref, error) {
	var out []Ref
	for p := 1; ; p++ {
		q := url.Values{"page": {fmt.Sprint(p)}, "limit": {"500"}}
		if entityType != "" {
			q.Set("entity_type", entityType)
		}
		var pg page
		if _, err := c.do(ctx, http.MethodGet, c.path("/"+importID+"/refs?"+q.Encode()), nil, &pg); err != nil {
			return nil, err
		}
		var items []Ref
		var meta struct {
			TotalPages int `json:"total_pages"`
		}
		if err := json.Unmarshal(pg.data, &items); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(pg.meta, &meta); err != nil {
			return nil, err
		}
		out = append(out, items...)
		if p >= meta.TotalPages {
			return out, nil
		}
	}
}
