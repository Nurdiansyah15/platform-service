package user

import (
	"errors"

	"platform-service/internal/app/apperror"
	"platform-service/internal/app/dto"
	"platform-service/internal/app/port"
	auditconstant "platform-service/internal/domain/audit/constant"
	domainerr "platform-service/internal/domain/errors"
	"platform-service/internal/domain/user/constant"
	"platform-service/internal/domain/user/entity"
	"platform-service/internal/domain/user/event"
)

func mapUserDomainError(err error) error {
	var ae *apperror.AppError
	if errors.As(err, &ae) {
		return ae
	}
	var de *domainerr.DomainError
	if !errors.As(err, &de) {
		return apperror.Internal(string(apperror.CodeInternal), err)
	}
	switch de.Code {
	case constant.CodeUserNotFound:
		return apperror.NotFound(string(de.Code))
	case constant.CodeUserSelfChangeForbidden:
		return apperror.Forbidden(string(de.Code))
	case constant.CodeUserEmailDuplicate, constant.CodeUserPhoneDuplicate, constant.CodeUserUsernameDuplicate:
		return apperror.Conflict(string(de.Code), err)
	case constant.CodeUserPhoneInvalid, constant.CodeUserUsernameInvalid, constant.CodeUserIdentifierRequired, constant.CodeMailDisabled,
		constant.CodeUserEmailInvalid, constant.CodeUserNameInvalid, constant.CodeUserLocaleInvalid,
		constant.CodeUserPasswordInvalid, constant.CodeUserPasswordReused, constant.CodeUserStatusInvalid, constant.CodeUserCurrentPasswordInvalid:
		return apperror.Unprocessable(string(de.Code), nil, err)
	default:
		return apperror.Internal(string(de.Code), err)
	}
}

func isDomainCode(err error, code domainerr.Code) bool {
	var de *domainerr.DomainError
	return errors.As(err, &de) && de.Code == code
}

// ToUserResponse dipakai juga oleh usecase auth (GET /auth/me).
func ToUserResponse(u *entity.User) dto.UserResponse {
	return dto.UserResponse{
		ID:              u.ID,
		Email:           u.Email.Ptr(),
		Phone:           u.Phone.Ptr(),
		Username:        u.Username.Ptr(),
		Name:            u.Name,
		Status:          u.Status.String(),
		IsPlatformAdmin: u.IsPlatformAdmin,
		HasPassword:     u.HasPassword(),
		CreatedAt:       u.CreatedAt,
		UpdatedAt:       u.UpdatedAt,
		EmailVerifiedAt: u.EmailVerifiedAt,
		Locale:          u.Locale,
	}
}

// AuditEntry menyusun catatan audit ber-target user (dipakai juga usecase recovery).
func AuditEntry(action, userID string, meta map[string]any) port.AuditEntry {
	return port.AuditEntry{Action: action, TargetType: auditconstant.TargetUser, TargetID: userID, Metadata: meta}
}

// Event menyusun event user.* (dipakai juga usecase recovery).
func Event(eventType string, u *entity.User) port.OutboxEvent {
	return port.OutboxEvent{
		EventType: eventType,
		Payload: event.UserPayload{
			UserID: u.ID, Email: u.Email.Ptr(), Phone: u.Phone.Ptr(), Username: u.Username.Ptr(), Name: u.Name, Status: u.Status.String(),
			IsPlatformAdmin: u.IsPlatformAdmin, UpdatedAt: u.UpdatedAt,
		},
		OccurredAt: u.UpdatedAt,
	}
}
