package solutionimport

import (
	"context"

	orgvo "platform-service/internal/domain/organization/valueobject"
	"platform-service/internal/domain/solutionimport/entity"
	vo "platform-service/internal/domain/solutionimport/valueobject"
	userentity "platform-service/internal/domain/user/entity"
)

// Impor ulang sesudah revert (docs/domain/solution-import.md#siklus-hidup): revert menonaktifkan akun yang
// dibuat impor tetapi menyimpan pemetaan user-nya. Impor berikutnya dengan kunci sumber yang sama memakai
// kembali akun itu bila identifier bundle masih menunjuknya — akun diaktifkan lagi dan diperlakukan seperti
// akun yang dibuat impor ini (boleh menjadi owner active), bukan akun yang sudah ada (invited).

// checkReleased mencari pemetaan user milik impor ter-revert untuk ref user bundle yang belum dipetakan.
// Akun yang masih ditunjuk identifier bundle dipakai kembali; pemetaan lain dilepas sebelum ditulis.
func (a *applier) checkReleased(ctx context.Context) error {
	var refs []string
	for _, u := range a.b.Users {
		if a.mapped(entity.EntityUser, u.Ref) == nil {
			refs = append(refs, u.Ref)
		}
	}
	a.reclaimed = make([]*userentity.User, len(a.b.Users))
	if len(refs) == 0 {
		return nil
	}
	found, err := a.uc.deps.Refs.FindMany(ctx, a.sol.ID, a.b.Source.Instance, entity.EntityUser, refs)
	if err != nil {
		return err
	}
	reverted := map[string]bool{}
	for i, u := range a.b.Users {
		r := found[u.Ref]
		if r == nil || a.mapped(entity.EntityUser, u.Ref) != nil || (a.imp != nil && r.ImportID == a.imp.ID) {
			continue
		}
		ok, seen := reverted[r.ImportID]
		if !seen {
			prev, err := a.uc.deps.Imports.FindByID(ctx, a.sol.ID, r.ImportID)
			if err != nil {
				return err
			}
			ok = prev.Status == entity.StatusReverted
			reverted[r.ImportID] = ok
		}
		if !ok {
			continue // pemetaan impor live lain: aturan biasa (Upsert menolak bila berbeda)
		}
		if acc := a.accounts[i]; acc != nil && acc.ID == r.PlatformID {
			a.reclaimed[i], a.accounts[i] = acc, nil
			continue
		}
		a.releasedRefs = append(a.releasedRefs, u.Ref)
	}
	return nil
}

func (a *applier) reclaimedAccount(i int) *userentity.User {
	if a.reclaimed == nil {
		return nil
	}
	return a.reclaimed[i]
}

// reclaim memakai kembali akun yang dibuat impor ter-revert: diaktifkan lagi bila masih inactive (status
// lain dari platform admin dipertahankan), lalu diberi keanggotaan seperti akun baru.
func (a *applier) reclaim(ctx context.Context, i int, acc *userentity.User, status orgvo.MemberStatus) error {
	path, u := index("users", i), a.b.Users[i]
	if _, err := a.uc.deps.Accounts.ReactivateForImport(ctx, acc.ID); err != nil {
		return a.fail(path, err)
	}
	m, err := a.newMember(acc.ID, status)
	if err != nil {
		return a.fail(path+".member_status", err)
	}
	m.CreatedAccount = status != orgvo.MemberStatusInactive
	if err := a.uc.deps.Org.AddMember(ctx, m); err != nil {
		return a.fail(path, err)
	}
	a.users[u.Ref] = acc.ID
	a.counts["users"]["created"]++
	e := planned(u.Ref, actionCreate, acc.ID)
	e.MemberStatus = memberStatusPtr(string(status))
	a.plan(planUsers, e)
	a.ref(entity.EntityUser, u.Ref, acc.ID, identityHash(a.ids[i]), map[string]string{
		"name": vo.ValueHash(acc.Name), "member_status": memberHash(status),
	})
	return nil
}
