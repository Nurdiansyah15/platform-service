// Package service berisi aturan domain sesi yang melibatkan data di luar entity sesi.
package service

// BranchGrants adalah dasar pemilihan cabang aktif seorang user pada company dan solution
// sesi: assignment level company (atau company_admin) memberi semua cabang, assignment
// ber-scope cabang memberi cabang-cabang itu.
type BranchGrants struct {
	AllBranches bool
	BranchIDs   []string
}

// BranchSelection menentukan cabang aktif yang boleh dipilih (claim bid). Cabang aktif
// hanya konteks sesi, bukan hak: "semua cabang" (nil) selalu boleh, dan memilih cabang
// tertentu hanya mempersempit.
type BranchSelection struct {
	PlatformAdmin bool
	Grants        BranchGrants
	// Active adalah cabang aktif (belum dihapus, status active) milik company sesi.
	Active []string
}

// All melaporkan apakah user boleh memilih cabang mana pun milik company.
func (b BranchSelection) All() bool {
	return b.PlatformAdmin || b.Grants.AllBranches
}

// Selectable mengembalikan cabang yang boleh dipilih, berurutan sesuai Active.
func (b BranchSelection) Selectable() []string {
	out := []string{}
	if b.All() {
		return append(out, b.Active...)
	}
	own := make(map[string]bool, len(b.Grants.BranchIDs))
	for _, id := range b.Grants.BranchIDs {
		own[id] = true
	}
	for _, id := range b.Active {
		if own[id] {
			out = append(out, id)
		}
	}
	return out
}

// Allows melaporkan apakah branchID boleh menjadi cabang aktif. nil (semua cabang) selalu boleh.
func (b BranchSelection) Allows(branchID *string) bool {
	if branchID == nil {
		return true
	}
	for _, id := range b.Selectable() {
		if id == *branchID {
			return true
		}
	}
	return false
}
