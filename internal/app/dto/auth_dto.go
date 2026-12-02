package dto

import "time"

type LoginRequest struct {
	// Identifier — email, nomor telepon, atau username.
	Identifier string `json:"identifier" binding:"required_without=Email,excluded_with=Email,max=255"`
	// Email — nama lama untuk identifier; isi salah satu saja.
	Email    string `json:"email" binding:"required_without=Identifier,max=255"`
	Password string `json:"password" binding:"required,max=72"`
	// Solution adalah solutions.code tujuan login (menjadi aud token).
	Solution string `json:"solution" binding:"required,max=100"`
}

type RefreshTokenRequest struct {
	RefreshToken string `json:"refresh_token" binding:"required,max=200"`
}

// ClientInfo dicatat di auth_sessions untuk daftar sesi aktif.
type ClientInfo struct {
	UserAgent string
	IPAddress string
}

type AuthTokenResponse struct {
	AccessToken           string    `json:"access_token"`
	TokenType             string    `json:"token_type"`
	ExpiresIn             int64     `json:"expires_in"`
	AccessTokenExpiresAt  time.Time `json:"access_token_expires_at"`
	RefreshToken          string    `json:"refresh_token"`
	RefreshTokenExpiresAt time.Time `json:"refresh_token_expires_at"`
	SessionID             string    `json:"session_id"`
	// CompanyID company aktif; null bila user belum memilih company (diisi mulai Fase 10).
	CompanyID *string `json:"company_id"`
}

type MeResponse struct {
	User    UserResponse    `json:"user"`
	Session SessionResponse `json:"session"`
}

type SessionResponse struct {
	ID        string          `json:"id"`
	Solution  SolutionSummary `json:"solution"`
	CompanyID *string         `json:"company_id"`
	// BranchID — cabang aktif sesi (claim bid); null = seluruh company.
	BranchID  *string   `json:"branch_id"`
	ExpiresAt time.Time `json:"expires_at"`
	CreatedAt time.Time `json:"created_at"`
}

type SolutionSummary struct {
	ID   string `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
}

type SwitchCompanyRequest struct {
	CompanyID string `json:"company_id" binding:"required,uuid"`
}

type SelectableCompanyResponse struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Slug   string `json:"slug"`
	Status string `json:"status"`
	// IsActive — company ini adalah company aktif token saat ini.
	IsActive bool `json:"is_active"`
	// IsLast — company yang terakhir dipilih user (di solution mana pun); saran untuk pemilih company.
	IsLast bool `json:"is_last"`
	// SubscriptionRequired — solution mewajibkan langganan; company tidak dapat dipilih sampai berlangganan.
	SubscriptionRequired bool `json:"subscription_required"`
}

// AuthorizeRequest — langkah 1 SSO console → solution (OAuth2 authorization code + PKCE).
// Dipanggil halaman /authorize console dengan token sesi console.
type AuthorizeRequest struct {
	// Solution adalah solutions.code tujuan (menjadi aud token hasil tukar kode).
	Solution    string `json:"solution" binding:"required,max=100"`
	RedirectURI string `json:"redirect_uri" binding:"required,max=2000"`
	// CodeChallenge = BASE64URL(SHA256(code_verifier)), dibuat solution.
	CodeChallenge       string `json:"code_challenge" binding:"required,len=43"`
	CodeChallengeMethod string `json:"code_challenge_method" binding:"required,oneof=S256"`
	// State dikembalikan apa adanya ke redirect_uri (proteksi CSRF di sisi solution).
	State string `json:"state" binding:"max=500"`
	// CompanyID company aktif sesi baru. Kosong → company aktif console, atau satu-satunya
	// company yang bisa dipilih; selain itu sesi dibuat tanpa company.
	CompanyID *string `json:"company_id" binding:"omitempty,uuid"`
}

type AuthorizeResponse struct {
	// RedirectTo = redirect_uri + ?code=...&state=...; console langsung mengarahkan browser ke sini.
	RedirectTo string    `json:"redirect_to"`
	Code       string    `json:"code"`
	ExpiresAt  time.Time `json:"expires_at"`
}

// SwitchBranchRequest — cabang aktif sesi; null = seluruh company.
type SwitchBranchRequest struct {
	BranchID *string `json:"branch_id" binding:"omitempty,uuid"`
}

// SessionBranchesResponse — cabang yang boleh dipilih sebagai cabang aktif sesi.
type SessionBranchesResponse struct {
	// AllBranches — user boleh memilih cabang mana pun milik company (hak level company).
	AllBranches bool `json:"all_branches"`
	// ActiveBranchID — cabang aktif sesi saat ini; null = seluruh company.
	ActiveBranchID *string                 `json:"active_branch_id"`
	Branches       []SessionBranchResponse `json:"branches"`
}

type SessionBranchResponse struct {
	ID   string `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
}

// TokenExchangeRequest — langkah 2 SSO: solution menukar code menjadi sesi & token.
type TokenExchangeRequest struct {
	Code         string `json:"code" binding:"required,max=200"`
	CodeVerifier string `json:"code_verifier" binding:"required,min=43,max=128"`
	// RedirectURI harus sama persis dengan saat authorize.
	RedirectURI string `json:"redirect_uri" binding:"required,max=2000"`
}

// AppResponse — satu shortcut di launcher console / menu apps solution.
type AppResponse struct {
	ID          string  `json:"id"`
	Code        string  `json:"code"`
	Name        string  `json:"name"`
	Description *string `json:"description"`
	IconURL     *string `json:"icon_url"`
	LaunchURL   string  `json:"launch_url"`
	// IsCurrent — solution token yang sedang dipakai (aud).
	IsCurrent bool `json:"is_current"`
	// SubscriptionRequired — solution mewajibkan langganan dan company belum berlangganan.
	SubscriptionRequired bool `json:"subscription_required"`
}

type ListSessionQuery struct {
	PaginationParams
}

type SessionIDParam struct {
	SessionID string `uri:"sessionId" binding:"required,uuid"`
}

// ActiveSessionResponse — satu sesi aktif milik user.
type ActiveSessionResponse struct {
	ID        string          `json:"id"`
	Solution  SolutionSummary `json:"solution"`
	CompanyID *string         `json:"company_id"`
	// ParentSessionID — sesi console asal bila sesi dibuat lewat SSO.
	ParentSessionID *string    `json:"parent_session_id"`
	UserAgent       *string    `json:"user_agent"`
	IPAddress       *string    `json:"ip_address"`
	CreatedAt       time.Time  `json:"created_at"`
	LastUsedAt      *time.Time `json:"last_used_at"`
	ExpiresAt       time.Time  `json:"expires_at"`
	// IsCurrent — sesi token yang sedang dipakai.
	IsCurrent bool `json:"is_current"`
}
