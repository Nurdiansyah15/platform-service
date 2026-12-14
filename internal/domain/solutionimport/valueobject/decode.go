package valueobject

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	domainerr "platform-service/internal/domain/errors"
	"platform-service/internal/domain/solutionimport/constant"
	uservo "platform-service/internal/domain/user/valueobject"
)

// Pola sama dengan docs/reference/import-bundle.v1.schema.json, yang sama dengan value object platform.
var (
	refPattern        = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,100}$`)
	sourceNamePattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	uuidPattern       = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	slugPattern       = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	branchCodePattern = regexp.MustCompile(`^[A-Z0-9][A-Z0-9._-]*$`)
	roleCodePattern   = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)
	permissionPattern = regexp.MustCompile(`^[a-z][a-z0-9_-]*([.:][a-z0-9_-]+)*$`)
	scopeTypePattern  = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	planCodePattern   = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	cyclePattern      = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)
	timezonePattern   = regexp.MustCompile(`^[A-Za-z_]+(/[A-Za-z0-9_+-]+)*$`)
	dateTimePattern   = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?(Z|[+-][0-9]{2}:[0-9]{2})$`)
	bcryptPattern     = regexp.MustCompile(`^\$2[aby]\$(0[4-9]|[12][0-9]|3[01])\$[./A-Za-z0-9]{53}$`)
)

var errMalformed = errors.New("malformed json")

// validPasswordHash — hash cocok dengan algoritmanya. Algoritma tidak dikenal (sudah dilaporkan) diperiksa
// sebagai bcrypt.
func validPasswordHash(algorithm, hash string) bool {
	if algorithm == PasswordArgon2id {
		_, err := uservo.ParseArgon2id(hash)
		return err == nil
	}
	return bcryptPattern.MatchString(hash)
}

// DecodeBundle membaca bundle v1 secara ketat.
//
// Galat tingkat request dikembalikan sebagai error (*domainerr.DomainError): body bukan JSON yang
// terbaca (CodeImportMalformed), versi tidak dikenal (CodeImportSchemaUnsupported), atau melewati
// batas (CodeImportTooLarge). Galat per path dikembalikan lengkap dan terurut sebagai FieldErrors;
// bila ada, Bundle bernilai nol.
func DecodeBundle(raw []byte) (Bundle, FieldErrors, error) {
	if len(raw) > constant.MaxBodyBytes {
		return Bundle{}, nil, domainerr.New(constant.CodeImportTooLarge)
	}
	if !utf8.Valid(raw) {
		return Bundle{}, FieldErrors{{Path: "", Code: constant.TextInvalid}}, nil
	}
	d := &decoder{}
	tree, err := d.parse(raw)
	if err != nil {
		return Bundle{}, nil, domainerr.Wrap(constant.CodeImportMalformed, err)
	}
	root, ok := tree.(map[string]any)
	if !ok {
		return Bundle{}, FieldErrors{{Path: "", Code: constant.FieldInvalid}}, nil
	}
	if v, ok := root["schema_version"]; ok {
		if s, isStr := v.(string); !isStr || s != constant.SchemaVersion1 {
			return Bundle{}, nil, domainerr.New(constant.CodeImportSchemaUnsupported)
		}
	}
	if tooLarge(root) {
		return Bundle{}, nil, domainerr.New(constant.CodeImportTooLarge)
	}

	b := d.bundle(root)
	if len(d.errs) > 0 {
		return Bundle{}, d.errs.Sort(), nil
	}
	return b, nil, nil
}

// tooLarge — jumlah bagian utama melewati batas. Diperiksa sebelum isi agar bundle raksasa tidak
// diproses sama sekali.
func tooLarge(root map[string]any) bool {
	limits := map[string]int{
		"branches":        constant.MaxBranches,
		"roles":           constant.MaxRoles,
		"users":           constant.MaxUsers,
		"assignments":     constant.MaxAssignments,
		"active_branches": constant.MaxActiveBranches,
	}
	for key, max := range limits {
		if arr, ok := root[key].([]any); ok && len(arr) > max {
			return true
		}
	}
	return false
}

type decoder struct {
	errs FieldErrors
	dec  *json.Decoder
}

// ── Pohon JSON ──────────────────────────────────────────────────────────────

// parse membangun pohon JSON dari token agar kunci ganda terdeteksi (encoding/json diam-diam
// mengambil nilai terakhir). Angka dibiarkan sebagai json.Number.
func (d *decoder) parse(raw []byte) (any, error) {
	d.dec = json.NewDecoder(bytes.NewReader(raw))
	d.dec.UseNumber()
	v, err := d.value("", 0)
	if err != nil {
		return nil, err
	}
	if _, err := d.dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errMalformed
	}
	return v, nil
}

func (d *decoder) value(path string, depth int) (any, error) {
	if depth > constant.MaxDepth {
		return nil, errMalformed
	}
	tok, err := d.dec.Token()
	if err != nil {
		return nil, errMalformed
	}
	delim, ok := tok.(json.Delim)
	if !ok {
		return tok, nil
	}
	switch delim {
	case '{':
		obj := map[string]any{}
		for d.dec.More() {
			kt, err := d.dec.Token()
			if err != nil {
				return nil, errMalformed
			}
			key, _ := kt.(string)
			v, err := d.value(child(path, key), depth+1)
			if err != nil {
				return nil, err
			}
			if _, dup := obj[key]; dup {
				d.errs.add(child(path, key), constant.JSONDuplicateKey)
			}
			obj[key] = v
		}
		_, err = d.dec.Token()
		return obj, err
	case '[':
		arr := []any{}
		for i := 0; d.dec.More(); i++ {
			v, err := d.value(index(path, i), depth+1)
			if err != nil {
				return nil, err
			}
			arr = append(arr, v)
		}
		_, err = d.dec.Token()
		return arr, err
	default:
		return nil, errMalformed
	}
}

// ── Bagian bundle ───────────────────────────────────────────────────────────

func (d *decoder) bundle(root map[string]any) Bundle {
	d.keys("", root,
		[]string{"schema_version", "source", "mode", "company", "branches", "users", "owners"},
		[]string{"target_company_id", "existing_accounts", "roles", "assignments", "subscription", "active_branches"})

	b := Bundle{SchemaVersion: constant.SchemaVersion1, ExistingAccounts: ExistingAccountsInvite}
	if v, ok := root["source"]; ok {
		b.Source = d.source("source", v)
	}
	if v, ok := root["mode"]; ok {
		b.Mode = Mode(d.enum("mode", v, string(ModeCreate), string(ModeMerge)))
	}
	b.TargetCompanyID = d.target(root, b.Mode)
	if v, ok := root["existing_accounts"]; ok {
		b.ExistingAccounts = ExistingAccounts(d.enum("existing_accounts", v,
			string(ExistingAccountsInvite), string(ExistingAccountsActivate)))
	}
	if v, ok := root["company"]; ok {
		b.Company = d.company("company", v)
	}
	if v, ok := root["branches"]; ok {
		for i, item := range d.array("branches", v, 1, 0) {
			b.Branches = append(b.Branches, d.branch(index("branches", i), item))
		}
	}
	if v, ok := root["roles"]; ok {
		for i, item := range d.array("roles", v, 0, 0) {
			b.Roles = append(b.Roles, d.role(index("roles", i), item))
		}
	}
	if v, ok := root["users"]; ok {
		for i, item := range d.array("users", v, 1, 0) {
			b.Users = append(b.Users, d.user(index("users", i), item))
		}
	}
	if v, ok := root["owners"]; ok {
		b.Owners = d.refList("owners", v, 1, constant.MaxOwners)
	}
	if v, ok := root["assignments"]; ok {
		for i, item := range d.array("assignments", v, 0, 0) {
			b.Assignments = append(b.Assignments, d.assignment(index("assignments", i), item))
		}
	}
	if v, ok := root["subscription"]; ok && v != nil {
		b.Subscription = d.subscription("subscription", v)
	}
	if v, ok := root["active_branches"]; ok && v != nil {
		b.ActiveBranches = d.refList("active_branches", v, 0, 0)
		if b.ActiveBranches == nil {
			b.ActiveBranches = []string{}
		}
	}
	return b
}

func (d *decoder) source(path string, v any) Source {
	o, ok := d.object(path, v)
	if !ok {
		return Source{}
	}
	d.keys(path, o, []string{"system", "instance", "exported_at"}, nil)
	var s Source
	if v, ok := o["system"]; ok {
		s.System = d.pattern(child(path, "system"), v, sourceNamePattern, 50)
	}
	if v, ok := o["instance"]; ok {
		s.Instance = d.pattern(child(path, "instance"), v, sourceNamePattern, 50)
	}
	if v, ok := o["exported_at"]; ok {
		s.ExportedAt = d.time(child(path, "exported_at"), v)
	}
	return s
}

// target — target_company_id: wajib (bukan null) untuk merge, harus null/tidak ada untuk create.
func (d *decoder) target(root map[string]any, mode Mode) *string {
	const path = "target_company_id"
	v, present := root[path]
	var id *string
	if present && v != nil {
		s := d.pattern(path, v, uuidPattern, 36)
		id = &s
	}
	switch {
	case mode == ModeMerge && id == nil:
		d.errs.add(path, constant.FieldRequired)
	case mode == ModeCreate && id != nil:
		d.errs.add(path, constant.FieldInvalid)
	}
	return id
}

func (d *decoder) company(path string, v any) Company {
	o, ok := d.object(path, v)
	if !ok {
		return Company{}
	}
	d.keys(path, o, []string{"ref", "name"}, []string{"slug", "timezone"})
	var c Company
	if v, ok := o["ref"]; ok {
		c.Ref = d.ref(child(path, "ref"), v)
	}
	if v, ok := o["name"]; ok {
		c.Name = d.text(child(path, "name"), v, 255)
	}
	if v, ok := o["slug"]; ok && v != nil {
		s := d.pattern(child(path, "slug"), v, slugPattern, 100)
		c.Slug = &s
	}
	c.Timezone = d.timezone(child(path, "timezone"), o["timezone"])
	return c
}

func (d *decoder) branch(path string, v any) Branch {
	o, ok := d.object(path, v)
	if !ok {
		return Branch{}
	}
	d.keys(path, o, []string{"ref", "code", "name", "status"}, []string{"timezone"})
	var b Branch
	if v, ok := o["ref"]; ok {
		b.Ref = d.ref(child(path, "ref"), v)
	}
	if v, ok := o["code"]; ok {
		b.Code = d.pattern(child(path, "code"), v, branchCodePattern, 100)
	}
	if v, ok := o["name"]; ok {
		b.Name = d.text(child(path, "name"), v, 255)
	}
	if v, ok := o["status"]; ok {
		b.Status = d.enum(child(path, "status"), v, "active", "inactive")
	}
	b.Timezone = d.timezone(child(path, "timezone"), o["timezone"])
	return b
}

func (d *decoder) role(path string, v any) Role {
	o, ok := d.object(path, v)
	if !ok {
		return Role{}
	}
	d.keys(path, o, []string{"ref", "code", "name", "permissions"}, []string{"description"})
	var r Role
	if v, ok := o["ref"]; ok {
		r.Ref = d.ref(child(path, "ref"), v)
	}
	if v, ok := o["code"]; ok {
		r.Code = d.pattern(child(path, "code"), v, roleCodePattern, 100)
	}
	if v, ok := o["name"]; ok {
		r.Name = d.text(child(path, "name"), v, 255)
	}
	r.Description = d.optionalText(child(path, "description"), o["description"], 1000)
	if v, ok := o["permissions"]; ok {
		pp := child(path, "permissions")
		r.Permissions = []RolePermission{}
		for i, item := range d.array(pp, v, 0, constant.MaxPermissionsPerRole) {
			r.Permissions = append(r.Permissions, d.permission(index(pp, i), item))
		}
	}
	return r
}

func (d *decoder) permission(path string, v any) RolePermission {
	o, ok := d.object(path, v)
	if !ok {
		return RolePermission{}
	}
	d.keys(path, o, []string{"code", "scope_type"}, nil)
	var p RolePermission
	if v, ok := o["code"]; ok {
		p.Code = d.pattern(child(path, "code"), v, permissionPattern, 150)
	}
	if v, ok := o["scope_type"]; ok {
		p.ScopeType = d.pattern(child(path, "scope_type"), v, scopeTypePattern, 30)
	}
	return p
}

func (d *decoder) user(path string, v any) User {
	o, ok := d.object(path, v)
	if !ok {
		return User{}
	}
	d.keys(path, o, []string{"ref", "name", "email", "phone", "username", "password", "member_status"}, nil)
	var u User
	if v, ok := o["ref"]; ok {
		u.Ref = d.ref(child(path, "ref"), v)
	}
	if v, ok := o["name"]; ok {
		u.Name = d.text(child(path, "name"), v, 255)
	}
	u.Email = d.identifier(child(path, "email"), o["email"], 3, 255)
	u.Phone = d.identifier(child(path, "phone"), o["phone"], 6, 30)
	u.Username = d.identifier(child(path, "username"), o["username"], 3, 50)
	_, hasEmail := o["email"]
	_, hasPhone := o["phone"]
	_, hasUsername := o["username"]
	if hasEmail && hasPhone && hasUsername && o["email"] == nil && o["phone"] == nil && o["username"] == nil {
		d.errs.add(path, constant.IdentifierRequired)
	}
	if v, ok := o["password"]; ok {
		u.Password = d.password(child(path, "password"), v)
	}
	if v, ok := o["member_status"]; ok {
		u.MemberStatus = d.enum(child(path, "member_status"), v, "active", "invited", "suspended", "inactive")
	}
	return u
}

func (d *decoder) password(path string, v any) *Password {
	switch val := v.(type) {
	case nil:
		return nil
	case string:
		d.errs.add(path, constant.PasswordPlaintextUsed)
		return nil
	case map[string]any:
		d.keys(path, val, []string{"algorithm", "hash"}, nil)
		var p Password
		if a, ok := val["algorithm"]; ok {
			if s, isStr := a.(string); isStr && (s == PasswordBcrypt || s == PasswordArgon2id) {
				p.Algorithm = s
			} else {
				d.errs.add(child(path, "algorithm"), constant.PasswordHashInvalid)
			}
		}
		if h, ok := val["hash"]; ok {
			if s, isStr := h.(string); isStr && validPasswordHash(p.Algorithm, s) {
				p.Hash = s
			} else {
				d.errs.add(child(path, "hash"), constant.PasswordHashInvalid)
			}
		}
		return &p
	default:
		d.errs.add(path, constant.FieldInvalid)
		return nil
	}
}

func (d *decoder) assignment(path string, v any) Assignment {
	o, ok := d.object(path, v)
	if !ok {
		return Assignment{}
	}
	d.keys(path, o, []string{"user_ref", "role", "scope_values"}, nil)
	var a Assignment
	if v, ok := o["user_ref"]; ok {
		a.UserRef = d.ref(child(path, "user_ref"), v)
	}
	if v, ok := o["role"]; ok {
		a.Role = d.roleRef(child(path, "role"), v)
	}
	if v, ok := o["scope_values"]; ok {
		a.ScopeValues = d.scopeValues(child(path, "scope_values"), v)
	}
	return a
}

func (d *decoder) roleRef(path string, v any) RoleRef {
	o, ok := d.object(path, v)
	if !ok {
		return RoleRef{}
	}
	d.keys(path, o, nil, []string{"ref", "system_code"})
	ref, hasRef := o["ref"]
	code, hasCode := o["system_code"]
	if hasRef == hasCode {
		d.errs.add(path, constant.FieldInvalid)
		return RoleRef{}
	}
	if hasRef {
		return RoleRef{Ref: d.ref(child(path, "ref"), ref)}
	}
	return RoleRef{SystemCode: d.pattern(child(path, "system_code"), code, roleCodePattern, 100)}
}

func (d *decoder) scopeValues(path string, v any) map[string]ScopeValue {
	o, ok := d.object(path, v)
	if !ok {
		return nil
	}
	keys := make([]string, 0, len(o))
	for k := range o {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make(map[string]ScopeValue, len(o))
	for _, k := range keys {
		kp := child(path, k)
		switch {
		case k == ScopeCompany:
			d.errs.add(kp, constant.ScopeNotAllowed)
		case len(k) > 30 || !scopeTypePattern.MatchString(k):
			d.errs.add(kp, constant.FieldInvalid)
		case k == ScopeBranch:
			vo, ok := d.object(kp, o[k])
			if !ok {
				continue
			}
			d.keys(kp, vo, []string{"ref"}, nil)
			if r, ok := vo["ref"]; ok {
				out[k] = ScopeValue{Ref: d.ref(child(kp, "ref"), r)}
			}
		default:
			vo, ok := d.object(kp, o[k])
			if !ok {
				continue
			}
			d.keys(kp, vo, []string{"value"}, []string{"label"})
			var sv ScopeValue
			if val, ok := vo["value"]; ok {
				sv.Value = d.text(child(kp, "value"), val, 100)
			}
			sv.Label = d.optionalText(child(kp, "label"), vo["label"], 255)
			out[k] = sv
		}
	}
	return out
}

func (d *decoder) subscription(path string, v any) *Subscription {
	o, ok := d.object(path, v)
	if !ok {
		return nil
	}
	d.keys(path, o, []string{"plan_code", "cycle", "status", "current_period_start", "current_period_end", "trial_ends_at"}, nil)
	var s Subscription
	if v, ok := o["plan_code"]; ok {
		s.PlanCode = d.pattern(child(path, "plan_code"), v, planCodePattern, 100)
	}
	if v, ok := o["cycle"]; ok {
		s.Cycle = d.pattern(child(path, "cycle"), v, cyclePattern, 30)
	}
	if v, ok := o["status"]; ok {
		s.Status = d.enum(child(path, "status"), v, "active", "trialing")
	}
	if v, ok := o["current_period_start"]; ok {
		s.CurrentPeriodStart = d.time(child(path, "current_period_start"), v)
	}
	s.CurrentPeriodEnd = d.optionalTime(child(path, "current_period_end"), o["current_period_end"])
	s.TrialEndsAt = d.optionalTime(child(path, "trial_ends_at"), o["trial_ends_at"])

	_, hasEnd := o["current_period_end"]
	_, hasTrial := o["trial_ends_at"]
	switch s.Status {
	case "trialing":
		if s.CurrentPeriodEnd != nil {
			d.errs.add(child(path, "current_period_end"), constant.FieldInvalid)
		}
		if hasTrial && o["trial_ends_at"] == nil {
			d.errs.add(child(path, "trial_ends_at"), constant.FieldRequired)
		}
	case "active":
		if hasEnd && o["current_period_end"] == nil {
			d.errs.add(child(path, "current_period_end"), constant.FieldRequired)
		}
	}
	return &s
}

// refList — daftar ref unik (owners, active_branches). max 0 = tanpa batas di sini.
func (d *decoder) refList(path string, v any, min, max int) []string {
	items := d.array(path, v, min, max)
	if items == nil {
		return nil
	}
	out := make([]string, 0, len(items))
	seen := map[string]bool{}
	for i, item := range items {
		ip := index(path, i)
		r := d.ref(ip, item)
		if r == "" {
			continue
		}
		if seen[r] {
			d.errs.add(ip, constant.RefDuplicate)
			continue
		}
		seen[r] = true
		out = append(out, r)
	}
	return out
}

// ── Nilai ───────────────────────────────────────────────────────────────────

// keys — field wajib harus ada (nilai boleh null bila tipenya mengizinkan), field lain ditolak.
func (d *decoder) keys(path string, o map[string]any, required, optional []string) {
	allowed := make(map[string]bool, len(required)+len(optional))
	for _, k := range required {
		allowed[k] = true
		if _, ok := o[k]; !ok {
			d.errs.add(child(path, k), constant.FieldRequired)
		}
	}
	for _, k := range optional {
		allowed[k] = true
	}
	for k := range o {
		if !allowed[k] {
			d.errs.add(child(path, k), constant.FieldUnknown)
		}
	}
}

func (d *decoder) object(path string, v any) (map[string]any, bool) {
	o, ok := v.(map[string]any)
	if !ok {
		d.errs.add(path, constant.FieldInvalid)
	}
	return o, ok
}

// array — min/max jumlah elemen; max 0 = batas diperiksa di tempat lain (tooLarge).
func (d *decoder) array(path string, v any, min, max int) []any {
	arr, ok := v.([]any)
	switch {
	case !ok:
		d.errs.add(path, constant.FieldInvalid)
		return nil
	case len(arr) < min:
		d.errs.add(path, constant.TooFewItems)
		return nil
	case max > 0 && len(arr) > max:
		d.errs.add(path, constant.TooManyItems)
		return nil
	}
	return arr
}

func (d *decoder) ref(path string, v any) string {
	s, ok := v.(string)
	if !ok || !refPattern.MatchString(s) {
		d.errs.add(path, constant.RefInvalid)
		return ""
	}
	return s
}

// pattern — nilai baku tanpa normalisasi: harus persis cocok (tidak di-trim, tidak diubah huruf).
func (d *decoder) pattern(path string, v any, re *regexp.Regexp, maxLen int) string {
	s, ok := v.(string)
	if !ok || len(s) > maxLen || !re.MatchString(s) {
		d.errs.add(path, constant.FieldInvalid)
		return ""
	}
	return s
}

func (d *decoder) enum(path string, v any, values ...string) string {
	if s, ok := v.(string); ok {
		for _, allowed := range values {
			if s == allowed {
				return s
			}
		}
	}
	d.errs.add(path, constant.FieldInvalid)
	return ""
}

// text — teks bebas wajib: tanpa karakter kontrol, di-trim dan NFC, tidak kosong.
func (d *decoder) text(path string, v any, maxLen int) string {
	s, ok := d.cleanText(path, v)
	if !ok {
		return ""
	}
	if s == "" {
		d.errs.add(path, constant.TextInvalid)
		return ""
	}
	if utf8.RuneCountInString(s) > maxLen {
		d.errs.add(path, constant.FieldInvalid)
		return ""
	}
	return s
}

// optionalText — teks bebas boleh tidak ada atau null; kosong setelah trim = tidak diisi.
func (d *decoder) optionalText(path string, v any, maxLen int) *string {
	if v == nil {
		return nil
	}
	s, ok := d.cleanText(path, v)
	if !ok || s == "" {
		return nil
	}
	if utf8.RuneCountInString(s) > maxLen {
		d.errs.add(path, constant.FieldInvalid)
		return nil
	}
	return &s
}

// identifier — email/telepon/username: null atau teks; bentuknya diperiksa validator.
func (d *decoder) identifier(path string, v any, minLen, maxLen int) *string {
	if v == nil {
		return nil
	}
	s, ok := d.cleanText(path, v)
	if !ok {
		return nil
	}
	if n := utf8.RuneCountInString(s); n < minLen || n > maxLen {
		d.errs.add(path, constant.FieldInvalid)
		return nil
	}
	return &s
}

func (d *decoder) cleanText(path string, v any) (string, bool) {
	s, ok := v.(string)
	if !ok {
		d.errs.add(path, constant.FieldInvalid)
		return "", false
	}
	if hasControl(s) {
		d.errs.add(path, constant.TextInvalid)
		return "", false
	}
	return norm.NFC.String(strings.TrimSpace(s)), true
}

// hasControl — karakter kontrol C0 (termasuk NUL), DEL, dan C1.
func hasControl(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) {
			return true
		}
	}
	return false
}

func (d *decoder) timezone(path string, v any) *string {
	if v == nil {
		return nil
	}
	s := d.pattern(path, v, timezonePattern, 64)
	if s == "" {
		return nil
	}
	return &s
}

func (d *decoder) time(path string, v any) time.Time {
	s, ok := v.(string)
	if ok && dateTimePattern.MatchString(s) {
		if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
			return t.UTC()
		}
	}
	d.errs.add(path, constant.TimeInvalid)
	return time.Time{}
}

func (d *decoder) optionalTime(path string, v any) *time.Time {
	if v == nil {
		return nil
	}
	t := d.time(path, v)
	if t.IsZero() {
		return nil
	}
	return &t
}
