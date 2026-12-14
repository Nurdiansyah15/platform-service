// Package constant berisi kode galat, kode galat per path, dan batas impor company dari
// solution standalone (docs/domain/solution-import.md).
package constant

import domainerr "platform-service/internal/domain/errors"

// Galat tingkat request.
const (
	// CodeImportMalformed — body bukan JSON yang terbaca (sintaks, kedalaman berlebih).
	CodeImportMalformed domainerr.Code = "DOMAIN_SOLUTION_IMPORT_MALFORMED"
	// CodeImportSchemaUnsupported — schema_version tidak dikenal platform.
	CodeImportSchemaUnsupported domainerr.Code = "DOMAIN_SOLUTION_IMPORT_SCHEMA_UNSUPPORTED"
	// CodeImportTooLarge — ukuran body atau jumlah bagian utama melewati batas.
	CodeImportTooLarge domainerr.Code = "DOMAIN_SOLUTION_IMPORT_TOO_LARGE"
	// CodeImportInvalid — ada galat per path; rinciannya dikembalikan sebagai FieldErrors.
	CodeImportInvalid domainerr.Code = "DOMAIN_SOLUTION_IMPORT_INVALID"
	// CodeImportNotFound — impor tidak ada atau milik solution lain.
	CodeImportNotFound domainerr.Code = "DOMAIN_SOLUTION_IMPORT_NOT_FOUND"
	// CodeImportInProgress — impor company yang sama masih memegang kunci melewati batas tunggu.
	CodeImportInProgress domainerr.Code = "DOMAIN_SOLUTION_IMPORT_IN_PROGRESS"
	// CodeImportAlreadyCompleted — impor sudah completed; hanya bundle identik yang diterima.
	CodeImportAlreadyCompleted domainerr.Code = "DOMAIN_SOLUTION_IMPORT_ALREADY_COMPLETED"
	// CodeImportStale — exported_at lebih tua dari run sebelumnya.
	CodeImportStale domainerr.Code = "DOMAIN_SOLUTION_IMPORT_STALE"
	// CodeImportStatusInvalid — transisi status tidak sah (mis. complete setelah revert).
	CodeImportStatusInvalid domainerr.Code = "DOMAIN_SOLUTION_IMPORT_STATUS_INVALID"
	// CodeImportCompanyTaken — company atau kunci sumber sudah punya impor live lain.
	CodeImportCompanyTaken domainerr.Code = "DOMAIN_SOLUTION_IMPORT_COMPANY_TAKEN"
	// CodeImportRefConflict — ref atau entitas platform sudah dipetakan ke pasangan lain.
	CodeImportRefConflict domainerr.Code = "DOMAIN_SOLUTION_IMPORT_REF_CONFLICT"
	// CodeImportPlanChanged — rencana yang dihitung ulang berbeda dari expect_plan_fingerprint (R16).
	CodeImportPlanChanged domainerr.Code = "DOMAIN_SOLUTION_IMPORT_PLAN_CHANGED"
	// CodeImportRevertBlocked — company sudah berubah di luar impor sesudah impor dibuat (event tanpa
	// import_id impor ini), atau revert akan menghapus company_admin aktif terakhir.
	CodeImportRevertBlocked domainerr.Code = "DOMAIN_SOLUTION_IMPORT_REVERT_BLOCKED"
	// CodeImportRequiresTx — kunci impor hanya bermakna di dalam transaksi.
	CodeImportRequiresTx domainerr.Code = "DOMAIN_SOLUTION_IMPORT_REQUIRES_TX"
	// CodeImportForbidden — pelaku tidak boleh mengimpor ke solution ini (solution lain, console).
	CodeImportForbidden domainerr.Code = "DOMAIN_SOLUTION_IMPORT_FORBIDDEN"
	// CodeImportActivateForbidden — existing_accounts: activate hanya untuk platform admin.
	CodeImportActivateForbidden domainerr.Code = "DOMAIN_SOLUTION_IMPORT_ACTIVATE_FORBIDDEN"
	CodeImportPersistenceFailed domainerr.Code = "DOMAIN_SOLUTION_IMPORT_PERSISTENCE_FAILED"
	CodeImportQueryFailed       domainerr.Code = "DOMAIN_SOLUTION_IMPORT_QUERY_FAILED"
)

// FieldCode — kode galat per path di bundle. Key terjemahannya "import.<kode>".
type FieldCode string

// Bentuk (decoder).
const (
	FieldRequired         FieldCode = "FIELD_REQUIRED"
	FieldUnknown          FieldCode = "FIELD_UNKNOWN"
	FieldInvalid          FieldCode = "FIELD_INVALID"
	TooFewItems           FieldCode = "TOO_FEW_ITEMS"
	TooManyItems          FieldCode = "TOO_MANY_ITEMS"
	JSONDuplicateKey      FieldCode = "JSON_DUPLICATE_KEY"
	TextInvalid           FieldCode = "TEXT_INVALID"
	TimeInvalid           FieldCode = "TIME_INVALID"
	RefInvalid            FieldCode = "REF_INVALID"
	IdentifierRequired    FieldCode = "IDENTIFIER_REQUIRED"
	PasswordHashInvalid   FieldCode = "PASSWORD_HASH_INVALID"
	PasswordPlaintextUsed FieldCode = "PASSWORD_PLAINTEXT_FORBIDDEN"
	ScopeNotAllowed       FieldCode = "SCOPE_NOT_ALLOWED"
)

// Isi (validator murni, tanpa DB).
const (
	RefDuplicate            FieldCode = "REF_DUPLICATE"
	RefUnknown              FieldCode = "REF_UNKNOWN"
	IdentifierInvalid       FieldCode = "IDENTIFIER_INVALID"
	IdentifierDuplicate     FieldCode = "IDENTIFIER_DUPLICATE"
	OwnerNotActive          FieldCode = "OWNER_NOT_ACTIVE"
	BranchCodeDuplicate     FieldCode = "BRANCH_CODE_DUPLICATE"
	BranchNotActive         FieldCode = "BRANCH_NOT_ACTIVE"
	RoleCodeDuplicate       FieldCode = "ROLE_CODE_DUPLICATE"
	PermissionDuplicate     FieldCode = "PERMISSION_DUPLICATE"
	ScopeValuesIncomplete   FieldCode = "SCOPE_VALUES_INCOMPLETE"
	AssignmentUserNotActive FieldCode = "ASSIGNMENT_USER_NOT_ACTIVE"
	AssignmentDuplicate     FieldCode = "ASSIGNMENT_DUPLICATE"
	PeriodInvalid           FieldCode = "PERIOD_INVALID"
)

// Keadaan platform (dicek di dalam transaksi impor).
const (
	SlugTaken                 FieldCode = "SLUG_TAKEN"
	PlanUnknown               FieldCode = "PLAN_UNKNOWN"
	CycleUnknown              FieldCode = "CYCLE_UNKNOWN"
	SubscriptionRequired      FieldCode = "SUBSCRIPTION_REQUIRED"
	SubscriptionLiveExists    FieldCode = "SUBSCRIPTION_LIVE_EXISTS"
	SeatLimitReached          FieldCode = "SEAT_LIMIT_REACHED"
	BranchLimitReached        FieldCode = "BRANCH_LIMIT_REACHED"
	PermissionUnknown         FieldCode = "PERMISSION_UNKNOWN"
	PermissionDeprecated      FieldCode = "PERMISSION_DEPRECATED"
	RoleForeign               FieldCode = "ROLE_FOREIGN"
	IdentifierAccountConflict FieldCode = "IDENTIFIER_ACCOUNT_CONFLICT"
	// RefIdentityChanged — ref yang sudah dipetakan kini membawa identitas lain (code, identifier): id
	// lokal dipakai ulang di sumber (R5).
	RefIdentityChanged FieldCode = "REF_IDENTITY_CHANGED"
	// RefPlatformGone — entitas yang dipetakan sudah dihapus / ditutup di platform (R17). Galat untuk
	// company dan rujukan baru; peringatan untuk entitas itu sendiri.
	RefPlatformGone FieldCode = "REF_PLATFORM_GONE"
	// TargetCompanyUnavailable — company tujuan merge tidak ada, tidak active, atau tidak boleh diakses
	// pelaku (tidak dibedakan).
	TargetCompanyUnavailable FieldCode = "TARGET_COMPANY_UNAVAILABLE"
)

// Peringatan: tidak menolak impor, dikembalikan di respons sukses.
const (
	WarnUserExistingInvited FieldCode = "IMPORT_USER_EXISTING_INVITED"
	WarnFieldIgnored        FieldCode = "IMPORT_FIELD_IGNORED"
	// WarnPlatformChangedKept — field diubah di platform sesudah run sebelumnya; nilai platform dipertahankan (R7).
	WarnPlatformChangedKept FieldCode = "IMPORT_PLATFORM_CHANGED_KEPT"
	// WarnEntityMissingKept — entitas dari run sebelumnya tidak ada lagi di bundle; tidak dihapus (ID5).
	WarnEntityMissingKept FieldCode = "IMPORT_ENTITY_MISSING_KEPT"
	// WarnBranchMatched — merge: cabang dengan code yang sama sudah ada di company; ditautkan, tidak diubah.
	WarnBranchMatched FieldCode = "IMPORT_BRANCH_MATCHED"
)

// SchemaVersion1 — satu-satunya versi bundle yang dikenal.
const SchemaVersion1 = "1"

// Batas (docs/domain/solution-import.md#batas).
const (
	MaxBodyBytes          = 10 << 20
	MaxBranches           = 1000
	MaxRoles              = 500
	MaxPermissionsPerRole = 5000
	MaxUsers              = 5000
	MaxOwners             = 100
	MaxAssignments        = 20000
	MaxActiveBranches     = 1000
	// MaxDepth — kedalaman JSON terdalam yang sah di bundle v1 adalah 6; sisanya ruang aman.
	MaxDepth = 16
)

// DomainCodes — semua galat tingkat request (dipakai test terjemahan).
var DomainCodes = []domainerr.Code{
	CodeImportMalformed, CodeImportSchemaUnsupported, CodeImportTooLarge, CodeImportInvalid, CodeImportNotFound,
	CodeImportInProgress, CodeImportAlreadyCompleted, CodeImportStale, CodeImportStatusInvalid, CodeImportCompanyTaken,
	CodeImportRefConflict, CodeImportRequiresTx, CodeImportPersistenceFailed, CodeImportQueryFailed,
	CodeImportForbidden, CodeImportActivateForbidden, CodeImportPlanChanged, CodeImportRevertBlocked,
}

// FieldCodes — semua kode galat per path (dipakai test terjemahan).
var FieldCodes = []FieldCode{
	FieldRequired, FieldUnknown, FieldInvalid, TooFewItems, TooManyItems, JSONDuplicateKey, TextInvalid,
	TimeInvalid, RefInvalid, IdentifierRequired, PasswordHashInvalid, PasswordPlaintextUsed, ScopeNotAllowed,
	RefDuplicate, RefUnknown, IdentifierInvalid, IdentifierDuplicate, OwnerNotActive, BranchCodeDuplicate,
	BranchNotActive, RoleCodeDuplicate, PermissionDuplicate, ScopeValuesIncomplete, AssignmentUserNotActive,
	AssignmentDuplicate, PeriodInvalid, SlugTaken, PlanUnknown, CycleUnknown, SubscriptionRequired,
	SubscriptionLiveExists, SeatLimitReached, BranchLimitReached, PermissionUnknown, PermissionDeprecated, RoleForeign,
	IdentifierAccountConflict, RefIdentityChanged, RefPlatformGone, WarnUserExistingInvited, WarnFieldIgnored,
	WarnPlatformChangedKept, WarnEntityMissingKept, TargetCompanyUnavailable, WarnBranchMatched,
}

// TranslationKey — key locales untuk kode galat per path.
func (c FieldCode) TranslationKey() string { return "import." + string(c) }
