package constant

import domainerr "platform-service/internal/domain/errors"

const (
	CodeRoleNotFound             domainerr.Code = "DOMAIN_ROLE_NOT_FOUND"
	CodeRoleCodeDuplicate        domainerr.Code = "DOMAIN_ROLE_CODE_DUPLICATE"
	CodeRoleCodeInvalid          domainerr.Code = "DOMAIN_ROLE_CODE_INVALID"
	CodeRoleNameInvalid          domainerr.Code = "DOMAIN_ROLE_NAME_INVALID"
	CodeRoleSystemImmutable      domainerr.Code = "DOMAIN_ROLE_SYSTEM_IMMUTABLE"
	CodeRoleCompanyNotSubscribed domainerr.Code = "DOMAIN_ROLE_COMPANY_NOT_SUBSCRIBED"
	CodeRolePermissionUnknown    domainerr.Code = "DOMAIN_ROLE_PERMISSION_UNKNOWN"
	CodeRolePermissionDuplicate  domainerr.Code = "DOMAIN_ROLE_PERMISSION_DUPLICATE"
	CodeRolePermissionDeprecated domainerr.Code = "DOMAIN_ROLE_PERMISSION_DEPRECATED"
	// CodeRolePermissionScopeInvalid — scope_type permission role tidak dikenal / deprecated.
	CodeRolePermissionScopeInvalid domainerr.Code = "DOMAIN_ROLE_PERMISSION_SCOPE_INVALID"
	// CodeRoleScopeInUse — scope_type baru pada role yang sudah diberikan: assignment lama tidak
	// punya nilainya, sehingga permission itu akan hilang diam-diam.
	CodeRoleScopeInUse        domainerr.Code = "DOMAIN_ROLE_SCOPE_IN_USE"
	CodeRolePersistenceFailed domainerr.Code = "DOMAIN_ROLE_PERSISTENCE_FAILED"
	CodeRoleQueryFailed       domainerr.Code = "DOMAIN_ROLE_QUERY_FAILED"
)

const (
	CodeMaxLength = 100
	NameMaxLength = 255
)
