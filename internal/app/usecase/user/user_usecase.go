package user

import (
	"context"
	"time"

	"platform-service/internal/app/dto"
	"platform-service/internal/app/port"
	"platform-service/internal/app/principal"
	"platform-service/internal/app/usecase/password"
	"platform-service/internal/app/usecase/session"
	auditconstant "platform-service/internal/domain/audit/constant"
	sessionevent "platform-service/internal/domain/authsession/event"
	domainerr "platform-service/internal/domain/errors"
	"platform-service/internal/domain/user/constant"
	"platform-service/internal/domain/user/entity"
	"platform-service/internal/domain/user/event"
	userrepo "platform-service/internal/domain/user/repository"
	"platform-service/internal/domain/user/service"
	"platform-service/internal/domain/user/valueobject"
)

// AccountChanger mengubah identifier beserta akibatnya (token dibatalkan, alamat lama diberi tahu);
// diimplementasikan usecase recovery. Dipanggil di dalam transaksi dengan user terkunci.
type AccountChanger interface {
	// ApplyIdentifiers — companyID kosong bila bukan oleh company (untuk audit).
	ApplyIdentifiers(ctx context.Context, u *entity.User, change service.Change, companyID, locale string) error
	// RequestEmailChange mengembalikan email yang menunggu konfirmasi ("" bila tidak berubah).
	RequestEmailChange(ctx context.Context, u *entity.User, email, solutionCode, locale string) (string, error)
}

type UserDeps struct {
	Identifiers service.Identifiers
	Accounts    AccountChanger
	Repo        userrepo.UserRepository
	Hasher      port.PasswordHasher
	// Outbox, Query, Revoker, Guard, Tokens, dan Accounts tidak dipakai seeder (EnsurePlatformAdmin).
	Tx     port.Transactor
	Outbox port.EventOutbox
	Query  port.UserQueryReadModel
	// Revoker mencabut sesi saat password berubah; Guard = lockout pemeriksaan password.
	Revoker *session.Revoker
	Guard   port.LoginGuard
	// Passwords — aturan & riwayat password. Tokens dibatalkan saat password / email berubah.
	Passwords *password.Manager
	Tokens    userrepo.UserTokenRepository
	Audit     port.AuditLog
}

type UserUseCase struct {
	deps UserDeps
	now  func() time.Time
}

func NewUserUseCase(deps UserDeps) *UserUseCase {
	return &UserUseCase{deps: deps, now: time.Now}
}

// Create membuat user baru.
//
// Required — auth: user (platform admin) | scope: -
func (uc *UserUseCase) Create(ctx context.Context, req dto.CreateUserRequest) (*dto.UserResponse, error) {
	hash, err := uc.prepareOptional(ctx, nil, req.Password)
	if err != nil {
		return nil, mapUserDomainError(err)
	}
	ids, err := uc.deps.Identifiers.Build(service.Change{Email: req.Email, Phone: req.Phone, Username: req.Username})
	if err != nil {
		return nil, mapUserDomainError(err)
	}
	u, err := entity.NewUser(entity.NewUserParams{
		Identifiers:     ids,
		Name:            req.Name,
		PasswordHash:    hash,
		Status:          req.Status,
		IsPlatformAdmin: req.IsPlatformAdmin,
	}, uc.now())
	if err != nil {
		return nil, mapUserDomainError(err)
	}
	err = uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		if err := uc.deps.Repo.Save(ctx, u); err != nil {
			return err
		}
		if err := uc.deps.Audit.Record(ctx, AuditEntry(auditconstant.ActionUserCreated, u.ID, map[string]any{"is_platform_admin": u.IsPlatformAdmin})); err != nil || hash == nil {
			return err
		}
		return uc.deps.Passwords.Record(ctx, u.ID, *hash, uc.now())
	})
	if err != nil {
		return nil, mapUserDomainError(err)
	}
	resp := ToUserResponse(u)
	return &resp, nil
}

// EnsurePlatformAdmin memastikan user dengan email tersebut ada dan menjadi
// platform admin. Idempotent: user yang sudah ada hanya diberi flag admin —
// password-nya tidak diubah. Dipakai seeder.
//
// Required — auth: internal (seeder) | scope: -
func (uc *UserUseCase) EnsurePlatformAdmin(ctx context.Context, email, name, password string) (*dto.UserResponse, error) {
	existing, err := uc.deps.Repo.FindByEmail(ctx, email)
	switch {
	case err == nil:
		if !existing.IsPlatformAdmin {
			existing.GrantPlatformAdmin(uc.now())
			err := uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
				if err := uc.deps.Repo.Save(ctx, existing); err != nil {
					return err
				}
				return uc.auditAdminFlag(ctx, existing)
			})
			if err != nil {
				return nil, mapUserDomainError(err)
			}
		}
		resp := ToUserResponse(existing)
		return &resp, nil
	case !isDomainCode(err, constant.CodeUserNotFound):
		return nil, mapUserDomainError(err)
	}

	return uc.Create(ctx, dto.CreateUserRequest{
		Email:           &email,
		Name:            name,
		Password:        &password,
		IsPlatformAdmin: true,
	})
}

// List menampilkan semua user.
//
// Required — auth: user (platform admin) | scope: -
func (uc *UserUseCase) List(ctx context.Context, req dto.ListUserQuery) ([]dto.UserResponse, dto.Meta, error) {
	items, meta, err := uc.deps.Query.List(ctx, port.UserListReadQuery{
		Status: req.Status, IsPlatformAdmin: req.IsPlatformAdmin, Search: req.Search, SearchPhone: uc.searchPhone(req.Search), PaginationParams: req.PaginationParams,
	})
	if err != nil {
		return nil, dto.Meta{}, mapUserDomainError(err)
	}
	return items, meta, nil
}

// Get mengambil detail user beserta keanggotaan company-nya.
//
// Required — auth: user (platform admin) | scope: -
func (uc *UserUseCase) Get(ctx context.Context, id string) (*dto.UserDetailResponse, error) {
	u, err := uc.deps.Repo.FindByID(ctx, id)
	if err != nil {
		return nil, mapUserDomainError(err)
	}
	memberships, err := uc.deps.Query.ListMemberships(ctx, id)
	if err != nil {
		return nil, mapUserDomainError(err)
	}
	return &dto.UserDetailResponse{UserResponse: ToUserResponse(u), Memberships: memberships}, nil
}

// Update mengubah email, nama, flag platform admin, atau me-reset password user.
// Admin tidak boleh mencabut flag admin dirinya sendiri.
//
// Required — auth: user (platform admin) | scope: -
func (uc *UserUseCase) Update(ctx context.Context, actor *principal.Principal, id string, req dto.UpdateUserRequest, locale string) (*dto.UserResponse, error) {
	if id == actor.UserID && req.IsPlatformAdmin != nil && !*req.IsPlatformAdmin {
		return nil, mapUserDomainError(domainerr.New(constant.CodeUserSelfChangeForbidden))
	}
	hash, err := uc.prepareFor(ctx, id, req.Password)
	if err != nil {
		return nil, mapUserDomainError(err)
	}
	// Admin yang mengganti password-nya sendiri tetap masuk di sesi ini.
	keep := ""
	if id == actor.UserID {
		keep = actor.SessionID
	}
	resp, err := uc.mutate(ctx, id, event.TypeUserUpdated, func(ctx context.Context, u *entity.User, now time.Time) (bool, error) {
		if err := u.Update(req.Name, now); err != nil {
			return false, err
		}
		if err := uc.deps.Accounts.ApplyIdentifiers(ctx, u, service.Change{Email: req.Email, Phone: req.Phone, Username: req.Username}, "", locale); err != nil {
			return false, err
		}
		if req.IsPlatformAdmin != nil {
			changed := u.IsPlatformAdmin != *req.IsPlatformAdmin
			u.SetPlatformAdmin(*req.IsPlatformAdmin, now)
			if changed {
				if err := uc.auditAdminFlag(ctx, u); err != nil {
					return false, err
				}
			}
		}
		return true, uc.applyPassword(ctx, u, hash, keep, sessionevent.ReasonPasswordReset, now)
	})
	if err != nil {
		return nil, err
	}
	if hash != nil {
		if err := uc.deps.Guard.Clear(ctx, port.UserGuardKey(id)); err != nil {
			return nil, mapUserDomainError(err)
		}
	}
	return resp, nil
}

// ChangeStatus mengubah status user. User yang tidak active langsung tidak bisa memakai
// token-nya (ResolveUserPrincipal mengecek status di setiap request).
// Admin tidak boleh menonaktifkan dirinya sendiri.
//
// Required — auth: user (platform admin) | scope: -
func (uc *UserUseCase) ChangeStatus(ctx context.Context, actor *principal.Principal, id string, req dto.UpdateUserStatusRequest) (*dto.UserResponse, error) {
	if id == actor.UserID && req.Status != valueobject.UserStatusActive.String() {
		return nil, mapUserDomainError(domainerr.New(constant.CodeUserSelfChangeForbidden))
	}
	return uc.mutate(ctx, id, event.TypeUserStatusChanged, func(_ context.Context, u *entity.User, now time.Time) (bool, error) {
		return u.ChangeStatus(req.Status, now)
	})
}

// Me mengambil data user yang sedang login.
//
// Required — auth: user | scope: -
func (uc *UserUseCase) Me(ctx context.Context, actor *principal.Principal) (*dto.UserResponse, error) {
	u, err := uc.deps.Repo.FindByID(ctx, actor.UserID)
	if err != nil {
		return nil, mapUserDomainError(err)
	}
	resp := ToUserResponse(u)
	return &resp, nil
}

// UpdateMe mengubah profil user yang sedang login. Ganti password atau email wajib menyertakan
// password lama; email baru aktif setelah dikonfirmasi.
//
// Required — auth: user | scope: -
func (uc *UserUseCase) UpdateMe(ctx context.Context, actor *principal.Principal, req dto.UpdateMeRequest, locale string) (*dto.UpdateMeResponse, error) {
	var (
		hash     *string
		verified string
	)
	sensitive := req.Password != nil || req.Email != nil
	if sensitive {
		u, err := uc.deps.Repo.FindByID(ctx, actor.UserID)
		if err != nil {
			return nil, mapUserDomainError(err)
		}
		if err := uc.verifyCurrentPassword(ctx, u, req.CurrentPassword); err != nil {
			return nil, mapUserDomainError(err)
		}
		verified = *u.PasswordHash
		if hash, err = uc.prepareOptional(ctx, u, req.Password); err != nil {
			return nil, mapUserDomainError(err)
		}
	}
	var pending string
	// Bahasa pilihan bukan data yang dibagikan ke solution: tanpa user.updated bila hanya itu yang diganti.
	eventType := event.TypeUserUpdated
	if req.OnlyLocale() {
		eventType = ""
	}
	resp, err := uc.mutate(ctx, actor.UserID, eventType, func(ctx context.Context, u *entity.User, now time.Time) (bool, error) {
		// Password yang diganti pihak lain setelah diperiksa membatalkan perubahan ini.
		if sensitive && (!u.HasPassword() || *u.PasswordHash != verified) {
			return false, domainerr.New(constant.CodeUserCurrentPasswordInvalid)
		}
		if err := u.Update(req.Name, now); err != nil {
			return false, err
		}
		if req.Locale != nil {
			if err := u.SetLocale(*req.Locale, now); err != nil {
				return false, err
			}
		}
		if err := uc.deps.Accounts.ApplyIdentifiers(ctx, u, service.Change{Phone: req.Phone, Username: req.Username}, "", u.MailLocale(locale)); err != nil {
			return false, err
		}
		if err := uc.applyPassword(ctx, u, hash, actor.SessionID, sessionevent.ReasonPasswordChanged, now); err != nil {
			return false, err
		}
		if req.Email == nil {
			return true, nil
		}
		// Setelah applyPassword, yang membatalkan semua token.
		var err error
		pending, err = uc.deps.Accounts.RequestEmailChange(ctx, u, *req.Email, actor.SolutionCode, u.MailLocale(locale))
		return true, err
	})
	if err != nil {
		return nil, err
	}
	out := &dto.UpdateMeResponse{UserResponse: *resp}
	if pending != "" {
		out.PendingEmail = &pending
	}
	return out, nil
}

// searchPhone — nomor E.164 bila kata pencarian berupa nomor telepon.
func (uc *UserUseCase) searchPhone(search *string) string {
	if search == nil {
		return ""
	}
	return uc.deps.Identifiers.NormalizePhone(*search)
}

// verifyCurrentPassword memeriksa password lama dengan lockout yang sama dengan login.
func (uc *UserUseCase) verifyCurrentPassword(ctx context.Context, u *entity.User, current *string) error {
	invalid := domainerr.New(constant.CodeUserCurrentPasswordInvalid)
	// User tanpa password (diundang) belum bisa login, jadi selalu punya password di sini.
	if current == nil || !u.HasPassword() {
		return invalid
	}
	key := port.UserGuardKey(u.ID)
	unlocked, err := uc.deps.Guard.Reserve(ctx, key)
	if err != nil {
		return err
	}
	if matched := uc.deps.Hasher.Verify(*u.PasswordHash, *current); !matched || !unlocked {
		uc.deps.Audit.RecordDetached(ctx, AuditEntry(auditconstant.ActionUserPasswordCheckFailed, u.ID, map[string]any{"locked": !unlocked}))
		return invalid
	}
	return uc.deps.Guard.Clear(ctx, key)
}

// applyPassword memasang hash baru: riwayat dicatat, token lain dibatalkan, dan sesi dicabut
// (kecuali keepSessionID dan induknya). hash nil = tidak ada perubahan.
func (uc *UserUseCase) applyPassword(ctx context.Context, u *entity.User, hash *string, keepSessionID, reason string, now time.Time) error {
	if hash == nil {
		return nil
	}
	u.SetPassword(*hash, now)
	if err := uc.deps.Passwords.Record(ctx, u.ID, *hash, now); err != nil {
		return err
	}
	if err := uc.deps.Tokens.InvalidateAll(ctx, u.ID, now); err != nil {
		return err
	}
	if err := uc.deps.Audit.Record(ctx, AuditEntry(auditconstant.ActionUserPasswordChanged, u.ID, map[string]any{"method": reason})); err != nil {
		return err
	}
	return uc.deps.Revoker.User(ctx, u.ID, keepSessionID, reason, now)
}

func (uc *UserUseCase) auditAdminFlag(ctx context.Context, u *entity.User) error {
	return uc.deps.Audit.Record(ctx, AuditEntry(auditconstant.ActionUserPlatformAdminChanged, u.ID, map[string]any{"is_platform_admin": u.IsPlatformAdmin}))
}

// mutate memuat user dengan kunci baris, menjalankan fn, lalu menyimpan beserta event-nya dalam
// satu transaksi. Kunci mencegah perubahan bersamaan saling menimpa (mis. ganti nama menimpa
// password baru). fn mengembalikan false bila tidak ada yang berubah.
func (uc *UserUseCase) mutate(ctx context.Context, id, eventType string,
	fn func(ctx context.Context, u *entity.User, now time.Time) (bool, error)) (*dto.UserResponse, error) {
	var resp dto.UserResponse
	err := uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		u, err := uc.deps.Repo.FindByIDForUpdate(ctx, id)
		if err != nil {
			return err
		}
		changed, err := fn(ctx, u, uc.now())
		if err != nil {
			return err
		}
		if changed {
			if err := uc.deps.Repo.Save(ctx, u); err != nil {
				return err
			}
			// eventType "" = disimpan tanpa event (perubahan yang tidak dibagikan ke solution).
			if eventType != "" {
				if err := uc.deps.Outbox.Append(ctx, Event(eventType, u)); err != nil {
					return err
				}
			}
		}
		resp = ToUserResponse(u)
		return nil
	})
	if err != nil {
		return nil, mapUserDomainError(err)
	}
	return &resp, nil
}

// prepareFor seperti prepareOptional untuk user yang sudah ada.
func (uc *UserUseCase) prepareFor(ctx context.Context, id string, raw *string) (*string, error) {
	if raw == nil {
		return nil, nil
	}
	u, err := uc.deps.Repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	return uc.prepareOptional(ctx, u, raw)
}

func (uc *UserUseCase) prepareOptional(ctx context.Context, u *entity.User, raw *string) (*string, error) {
	if raw == nil {
		return nil, nil
	}
	h, err := uc.deps.Passwords.Prepare(ctx, u, *raw)
	if err != nil {
		return nil, err
	}
	return &h, nil
}
