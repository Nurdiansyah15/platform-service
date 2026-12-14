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
var DomainCodes = []domainerr.Code{CodeImportMalformed, CodeImportSchemaUnsupported, CodeImportTooLarge, CodeImportInvalid}

// FieldCodes — semua kode galat per path (dipakai test terjemahan).
var FieldCodes = []FieldCode{
	FieldRequired, FieldUnknown, FieldInvalid, TooFewItems, TooManyItems, JSONDuplicateKey, TextInvalid,
	TimeInvalid, RefInvalid, IdentifierRequired, PasswordHashInvalid, PasswordPlaintextUsed, ScopeNotAllowed,
	RefDuplicate, RefUnknown, IdentifierInvalid, IdentifierDuplicate, OwnerNotActive, BranchCodeDuplicate,
	BranchNotActive, RoleCodeDuplicate, PermissionDuplicate, ScopeValuesIncomplete, AssignmentUserNotActive,
	AssignmentDuplicate, PeriodInvalid,
}

// TranslationKey — key locales untuk kode galat per path.
func (c FieldCode) TranslationKey() string { return "import." + string(c) }
