// Package service berisi aturan impor company yang murni (tanpa DB).
package service

import (
	"strconv"

	"platform-service/internal/domain/solutionimport/constant"
	vo "platform-service/internal/domain/solutionimport/valueobject"
	uservo "platform-service/internal/domain/user/valueobject"
)

// BundleValidator memeriksa isi bundle yang sudah lolos DecodeBundle: rujukan antar-bagian,
// keunikan ref/code/identifier (setelah normalisasi yang sama dengan login), status yang cocok,
// kelengkapan scope penugasan untuk role di bundle, dan periode langganan.
//
// Yang butuh keadaan platform (katalog, plan, identifier yang sudah dipakai, kursi) tidak
// diperiksa di sini.
type BundleValidator struct {
	callingCode string
}

// NewBundleValidator — callingCode = kode negara untuk normalisasi telepon (config, mis. "62").
func NewBundleValidator(callingCode string) BundleValidator {
	return BundleValidator{callingCode: callingCode}
}

// Validate mengembalikan semua galat, terurut path. Kosong = bundle sah secara isi.
func (v BundleValidator) Validate(b vo.Bundle) vo.FieldErrors {
	var errs vo.FieldErrors
	add := func(path string, code constant.FieldCode) {
		errs = append(errs, vo.FieldError{Path: path, Code: code})
	}

	branches := v.branches(b.Branches, add)
	roles := v.roles(b.Roles, add)
	users := v.users(b.Users, add)

	for i, ref := range b.Owners {
		p := index("owners", i)
		u, ok := users[ref]
		switch {
		case !ok:
			add(p, constant.RefUnknown)
		case u.MemberStatus != "active":
			add(p, constant.OwnerNotActive)
		}
	}

	seenAssignment := map[string]bool{}
	for i, a := range b.Assignments {
		p := index("assignments", i)
		ok := true
		if u, found := users[a.UserRef]; !found {
			add(p+".user_ref", constant.RefUnknown)
			ok = false
		} else if !u.CanHoldRoles() {
			add(p+".user_ref", constant.AssignmentUserNotActive)
			ok = false
		}
		var role *vo.Role
		if a.Role.Ref != "" {
			r, found := roles[a.Role.Ref]
			if !found {
				add(p+".role.ref", constant.RefUnknown)
				ok = false
			} else {
				role = &r
			}
		}
		if sv, has := a.ScopeValues[vo.ScopeBranch]; has {
			br, found := branches[sv.Ref]
			switch {
			case !found:
				add(p+".scope_values.branch.ref", constant.RefUnknown)
				ok = false
			case !br.Active():
				add(p+".scope_values.branch.ref", constant.BranchNotActive)
				ok = false
			}
		}
		if role != nil && !scopeValuesMatch(p, *role, a.ScopeValues, add) {
			ok = false
		}
		if ok {
			key := a.AssignmentRef()
			if seenAssignment[key] {
				add(p, constant.AssignmentDuplicate)
			}
			seenAssignment[key] = true
		}
	}

	for i, ref := range b.ActiveBranches {
		p := index("active_branches", i)
		br, found := branches[ref]
		switch {
		case !found:
			add(p, constant.RefUnknown)
		case !br.Active():
			add(p, constant.BranchNotActive)
		}
	}

	if s := b.Subscription; s != nil {
		switch s.Status {
		case "active":
			// trial_ends_at pada active = trial yang sudah terpakai; boleh kapan pun (sama dengan
			// entity subscription).
			if s.CurrentPeriodEnd != nil && !s.CurrentPeriodEnd.After(s.CurrentPeriodStart) {
				add("subscription.current_period_end", constant.PeriodInvalid)
			}
		case "trialing":
			if s.TrialEndsAt != nil && !s.TrialEndsAt.After(s.CurrentPeriodStart) {
				add("subscription.trial_ends_at", constant.PeriodInvalid)
			}
		}
	}

	return errs.Sort()
}

func (v BundleValidator) branches(list []vo.Branch, add func(string, constant.FieldCode)) map[string]vo.Branch {
	byRef := map[string]vo.Branch{}
	codes := map[string]bool{}
	for i, br := range list {
		p := index("branches", i)
		if _, dup := byRef[br.Ref]; dup {
			add(p+".ref", constant.RefDuplicate)
		} else {
			byRef[br.Ref] = br
		}
		if codes[br.Code] {
			add(p+".code", constant.BranchCodeDuplicate)
		}
		codes[br.Code] = true
	}
	return byRef
}

func (v BundleValidator) roles(list []vo.Role, add func(string, constant.FieldCode)) map[string]vo.Role {
	byRef := map[string]vo.Role{}
	codes := map[string]bool{}
	for i, r := range list {
		p := index("roles", i)
		if _, dup := byRef[r.Ref]; dup {
			add(p+".ref", constant.RefDuplicate)
		} else {
			byRef[r.Ref] = r
		}
		if codes[r.Code] {
			add(p+".code", constant.RoleCodeDuplicate)
		}
		codes[r.Code] = true
		perms := map[string]bool{}
		for j, perm := range r.Permissions {
			if perms[perm.Code] {
				add(index(p+".permissions", j)+".code", constant.PermissionDuplicate)
			}
			perms[perm.Code] = true
		}
	}
	return byRef
}

// users memeriksa ref unik dan identifier: bentuk sah dan unik per jenis setelah normalisasi
// (email huruf kecil, telepon E.164, username huruf kecil) — aturan yang sama dengan login.
func (v BundleValidator) users(list []vo.User, add func(string, constant.FieldCode)) map[string]vo.User {
	byRef := map[string]vo.User{}
	seen := map[string]map[string]bool{"email": {}, "phone": {}, "username": {}}
	check := func(path, kind string, normalized string, err error) {
		if err != nil {
			add(path, constant.IdentifierInvalid)
			return
		}
		if seen[kind][normalized] {
			add(path, constant.IdentifierDuplicate)
		}
		seen[kind][normalized] = true
	}
	for i, u := range list {
		p := index("users", i)
		if _, dup := byRef[u.Ref]; dup {
			add(p+".ref", constant.RefDuplicate)
		} else {
			byRef[u.Ref] = u
		}
		if u.Email != nil {
			e, err := uservo.NewEmail(*u.Email)
			check(p+".email", "email", e.Value(), err)
		}
		if u.Phone != nil {
			ph, err := uservo.NewPhone(*u.Phone, v.callingCode)
			check(p+".phone", "phone", ph.Value(), err)
		}
		if u.Username != nil {
			un, err := uservo.NewUsername(*u.Username)
			check(p+".username", "username", un.Value(), err)
		}
	}
	return byRef
}

// scopeValuesMatch — penugasan role di bundle wajib memberi nilai untuk setiap scope_type
// non-company yang dipakai permission role itu, dan tidak boleh memberi kunci lain.
func scopeValuesMatch(path string, r vo.Role, values map[string]vo.ScopeValue, add func(string, constant.FieldCode)) bool {
	need := map[string]bool{}
	for _, p := range r.Permissions {
		if p.ScopeType != vo.ScopeCompany {
			need[p.ScopeType] = true
		}
	}
	ok := true
	for k := range values {
		if !need[k] {
			add(path+".scope_values."+k, constant.ScopeNotAllowed)
			ok = false
		}
	}
	for k := range need {
		if _, has := values[k]; !has {
			add(path+".scope_values", constant.ScopeValuesIncomplete)
			return false
		}
	}
	return ok
}

func index(path string, i int) string { return path + "[" + strconv.Itoa(i) + "]" }
