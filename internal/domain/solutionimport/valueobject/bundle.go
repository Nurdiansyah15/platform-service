package valueobject

import "time"

// Mode impor.
type Mode string

const (
	ModeCreate Mode = "create"
	ModeMerge  Mode = "merge"
)

// ExistingAccounts — perlakuan akun yang identifier-nya sudah ada di platform.
type ExistingAccounts string

const (
	ExistingAccountsInvite   ExistingAccounts = "invite"
	ExistingAccountsActivate ExistingAccounts = "activate"
)

// Bundle — bundle impor v1 hasil DecodeBundle. Teks sudah di-trim dan dinormalisasi NFC, waktu
// dalam UTC, nilai default terisi. Identifier user belum dinormalisasi (itu tugas validator,
// karena butuh kode negara). Tag JSON dipakai untuk bentuk kanonik (Hash), bukan untuk decode.
type Bundle struct {
	SchemaVersion    string           `json:"schema_version"`
	Source           Source           `json:"source"`
	Mode             Mode             `json:"mode"`
	TargetCompanyID  *string          `json:"target_company_id"`
	ExistingAccounts ExistingAccounts `json:"existing_accounts"`
	Company          Company          `json:"company"`
	Branches         []Branch         `json:"branches"`
	Roles            []Role           `json:"roles"`
	Users            []User           `json:"users"`
	Owners           []string         `json:"owners"`
	Assignments      []Assignment     `json:"assignments"`
	Subscription     *Subscription    `json:"subscription"`
	// ActiveBranches — nil bila tidak dikirim atau null (aturan otomatis); slice kosong bila [].
	ActiveBranches []string `json:"active_branches"`
}

type Source struct {
	System     string    `json:"system"`
	Instance   string    `json:"instance"`
	ExportedAt time.Time `json:"exported_at"`
}

type Company struct {
	Ref      string  `json:"ref"`
	Name     string  `json:"name"`
	Slug     *string `json:"slug"`
	Timezone *string `json:"timezone"`
}

type Branch struct {
	Ref      string  `json:"ref"`
	Code     string  `json:"code"`
	Name     string  `json:"name"`
	Status   string  `json:"status"`
	Timezone *string `json:"timezone"`
}

// Active — cabang berstatus active.
func (b Branch) Active() bool { return b.Status == "active" }

type Role struct {
	Ref         string           `json:"ref"`
	Code        string           `json:"code"`
	Name        string           `json:"name"`
	Description *string          `json:"description"`
	Permissions []RolePermission `json:"permissions"`
}

type RolePermission struct {
	Code      string `json:"code"`
	ScopeType string `json:"scope_type"`
}

type User struct {
	Ref          string    `json:"ref"`
	Name         string    `json:"name"`
	Email        *string   `json:"email"`
	Phone        *string   `json:"phone"`
	Username     *string   `json:"username"`
	Password     *Password `json:"password"`
	MemberStatus string    `json:"member_status"`
}

// CanHoldRoles — member yang boleh menerima penugasan role (active atau suspended).
func (u User) CanHoldRoles() bool { return u.MemberStatus == "active" || u.MemberStatus == "suspended" }

// Algoritma hash password yang diterima.
const (
	PasswordBcrypt   = "bcrypt"
	PasswordArgon2id = "argon2id"
)

// Password — hash dari sistem asal: bcrypt ($2a$/$2b$/$2y$) atau Argon2id format PHC (versi 19, parameter
// dalam batas user/valueobject.ParseArgon2id).
type Password struct {
	Algorithm string `json:"algorithm"`
	Hash      string `json:"hash"`
}

type Assignment struct {
	UserRef     string                `json:"user_ref"`
	Role        RoleRef               `json:"role"`
	ScopeValues map[string]ScopeValue `json:"scope_values"`
}

// RoleRef — tepat satu terisi: Ref (role di bundle) atau SystemCode (role sistem/global solution).
type RoleRef struct {
	Ref        string `json:"ref,omitempty"`
	SystemCode string `json:"system_code,omitempty"`
}

// ScopeValue — untuk scope branch hanya Ref terisi; untuk scope custom Value (dan Label opsional).
type ScopeValue struct {
	Ref   string  `json:"ref,omitempty"`
	Value string  `json:"value,omitempty"`
	Label *string `json:"label,omitempty"`
}

type Subscription struct {
	PlanCode           string     `json:"plan_code"`
	Cycle              string     `json:"cycle"`
	Status             string     `json:"status"`
	CurrentPeriodStart time.Time  `json:"current_period_start"`
	CurrentPeriodEnd   *time.Time `json:"current_period_end"`
	TrialEndsAt        *time.Time `json:"trial_ends_at"`
}

// ScopeBranch — kunci scope_values untuk cabang.
const ScopeBranch = "branch"

// ScopeCompany — scope level company; tidak pernah menjadi kunci scope_values.
const ScopeCompany = "company"
