package constant

import domainerr "platform-service/internal/domain/errors"

const (
	CodeUserNotFound       domainerr.Code = "DOMAIN_USER_NOT_FOUND"
	CodeUserEmailDuplicate domainerr.Code = "DOMAIN_USER_EMAIL_DUPLICATE"
	CodeUserEmailInvalid   domainerr.Code = "DOMAIN_USER_EMAIL_INVALID"
	CodeUserNameInvalid    domainerr.Code = "DOMAIN_USER_NAME_INVALID"
	// CodeUserLocaleInvalid — bahasa pilihan bukan salah satu SupportedLocales.
	CodeUserLocaleInvalid     domainerr.Code = "DOMAIN_USER_LOCALE_INVALID"
	CodeUserPasswordInvalid   domainerr.Code = "DOMAIN_USER_PASSWORD_INVALID"
	CodeUserPhoneDuplicate    domainerr.Code = "DOMAIN_USER_PHONE_DUPLICATE"
	CodeUserPhoneInvalid      domainerr.Code = "DOMAIN_USER_PHONE_INVALID"
	CodeUserUsernameDuplicate domainerr.Code = "DOMAIN_USER_USERNAME_DUPLICATE"
	CodeUserUsernameInvalid   domainerr.Code = "DOMAIN_USER_USERNAME_INVALID"
	// CodeUserIdentifierRequired — minimal satu dari email, telepon, username harus terisi.
	CodeUserIdentifierRequired domainerr.Code = "DOMAIN_USER_IDENTIFIER_REQUIRED"
	CodeUserEmailMissing       domainerr.Code = "DOMAIN_USER_EMAIL_MISSING"
	// CodeUserPasswordReused — sama dengan password sekarang / yang baru dipakai.
	CodeUserPasswordReused domainerr.Code = "DOMAIN_USER_PASSWORD_REUSED"
	// CodeUserTokenInvalid — satu kode untuk token tidak ada, terpakai, kedaluwarsa, atau tidak berlaku lagi.
	// CodeRegistrationDisabled — pendaftaran mandiri dimatikan.
	CodeRegistrationDisabled domainerr.Code = "DOMAIN_USER_REGISTRATION_DISABLED"
	CodeUserTokenInvalid     domainerr.Code = "DOMAIN_USER_TOKEN_INVALID"
	CodeUserEmailUnverified  domainerr.Code = "DOMAIN_USER_EMAIL_UNVERIFIED"
	// CodeResetTargetProtected — company tidak boleh me-reset akun ini.
	CodeResetTargetProtected domainerr.Code = "DOMAIN_USER_RESET_TARGET_PROTECTED"
	CodeMailDisabled         domainerr.Code = "DOMAIN_MAIL_DISABLED"
	CodeUserStatusInvalid    domainerr.Code = "DOMAIN_USER_STATUS_INVALID"
	// CodeUserSelfChangeForbidden — admin tidak boleh menonaktifkan / mencabut flag admin dirinya sendiri.
	CodeUserSelfChangeForbidden domainerr.Code = "DOMAIN_USER_SELF_CHANGE_FORBIDDEN"
	// CodeUserCurrentPasswordInvalid — password lama salah saat user mengganti password-nya sendiri.
	CodeUserCurrentPasswordInvalid domainerr.Code = "DOMAIN_USER_CURRENT_PASSWORD_INVALID"
	CodeUserPersistenceFailed      domainerr.Code = "DOMAIN_USER_PERSISTENCE_FAILED"
	CodeUserQueryFailed            domainerr.Code = "DOMAIN_USER_QUERY_FAILED"
)

// SupportedLocales — bahasa pilihan user (sama dengan CHECK users.locale dan locales/*.json).
var SupportedLocales = []string{"id", "en"}

const (
	EmailMaxLength    = 255
	NameMaxLength     = 255
	PasswordMinLength = 12
	// PassphraseMinLength — mulai panjang ini tidak wajib menggabungkan huruf & angka/simbol.
	PassphraseMinLength = 20
	PasswordHistory     = 5
	// PasswordMaxLength — bcrypt hanya memakai 72 byte pertama.
	PasswordMaxLength = 72
)
