package recovery

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"

	"platform-service/internal/app/apperror"
	"platform-service/internal/app/principal"
	authzconstant "platform-service/internal/domain/authz/constant"
	domainerr "platform-service/internal/domain/errors"
	orgconstant "platform-service/internal/domain/organization/constant"
	orgservice "platform-service/internal/domain/organization/service"
	"platform-service/internal/domain/user/constant"
)

func mapRecoveryDomainError(err error) error {
	var ae *apperror.AppError
	if errors.As(err, &ae) {
		return ae
	}
	var de *domainerr.DomainError
	if !errors.As(err, &de) {
		return apperror.Internal(string(apperror.CodeInternal), err)
	}
	switch de.Code {
	case constant.CodeUserTokenInvalid:
		return apperror.BadRequest(string(de.Code))
	case constant.CodeUserNotFound, orgconstant.CodeCompanyNotFound, orgconstant.CodeMemberNotFound:
		return apperror.NotFound(string(de.Code))
	case orgconstant.CodeCompanyNotSelected:
		return apperror.Forbidden(apperror.MsgCompanyNotSelected)
	case orgconstant.CodeCompanyAccessDenied, orgconstant.CodeCompanyNotActive, authzconstant.CodeAdminPermissionDenied,
		constant.CodeResetTargetProtected, constant.CodeRegistrationDisabled:
		return apperror.Forbidden(string(de.Code))
	case constant.CodeUserEmailDuplicate, constant.CodeUserPhoneDuplicate, constant.CodeUserUsernameDuplicate:
		return apperror.Conflict(string(de.Code), err)
	case constant.CodeUserNameInvalid, constant.CodeUserEmailInvalid, constant.CodeUserPhoneInvalid, constant.CodeUserUsernameInvalid,
		constant.CodeUserIdentifierRequired, constant.CodeUserEmailMissing,
		constant.CodeUserPasswordInvalid, constant.CodeUserPasswordReused, constant.CodeUserEmailUnverified, constant.CodeMailDisabled:
		return apperror.Unprocessable(string(de.Code), nil, err)
	default:
		return apperror.Internal(string(de.Code), err)
	}
}

func isDomainCode(err error, code domainerr.Code) bool {
	var de *domainerr.DomainError
	return errors.As(err, &de) && de.Code == code
}

func accessorOf(p *principal.Principal) orgservice.Accessor {
	a := orgservice.Accessor{UserID: p.UserID, ActiveCompanyID: p.CompanyID, IsPlatformAdmin: p.IsUser() && p.IsPlatformAdmin}
	if p.IsService() {
		a.ServiceSolutionID = p.SolutionID
	}
	return a
}

// newToken — 256 bit acak; hanya hash SHA-256-nya yang disimpan.
func newToken() (raw, hash string, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", fmt.Errorf("recovery: generate token: %w", err)
	}
	raw = base64.RawURLEncoding.EncodeToString(b)
	return raw, hashToken(raw), nil
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
