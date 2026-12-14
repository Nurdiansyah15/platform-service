package persistence_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	planconstant "platform-service/internal/domain/plan/constant"
	planentity "platform-service/internal/domain/plan/entity"
	"platform-service/internal/domain/solutionimport/constant"
	"platform-service/internal/domain/solutionimport/entity"
	vo "platform-service/internal/domain/solutionimport/valueobject"
	"platform-service/internal/infrastructure/persistence"
	"platform-service/internal/testhelper"
)

type importFixture struct {
	solutionID, clientID string
}

func seedImportFixture(t *testing.T, ctx context.Context) importFixture {
	t.Helper()
	sol := seedSolutionTx(t, ctx)
	var client string
	require.NoError(t, persistence.TxFromContext(ctx).QueryRowContext(ctx, `INSERT INTO solution_clients
		(solution_id, name, client_id, client_secret_hash) VALUES ($1, 'c', $2, 'h') RETURNING id`,
		sol, "cli_"+uuid.NewString()[:8]).Scan(&client))
	return importFixture{solutionID: sol, clientID: client}
}

func seedCompanyTx(t *testing.T, ctx context.Context) string {
	t.Helper()
	var id string
	require.NoError(t, persistence.TxFromContext(ctx).QueryRowContext(ctx,
		`INSERT INTO companies (name, slug) VALUES ('C', $1) RETURNING id`, testhelper.UniqueCode("c")).Scan(&id))
	return id
}

func newTestImport(t *testing.T, f importFixture, companyID, instance, ref string, exportedAt time.Time) *entity.Import {
	t.Helper()
	i, err := entity.NewImport(entity.NewImportParams{
		SolutionID: f.solutionID, CompanyID: companyID, BundleHash: "sha256:" + uuid.NewString(),
		Actor: entity.Actor{ClientID: &f.clientID},
		Bundle: vo.Bundle{Mode: vo.ModeCreate, Company: vo.Company{Ref: ref},
			Source: vo.Source{System: "acme-app", Instance: instance, ExportedAt: exportedAt}},
	}, time.Now())
	require.NoError(t, err)
	return i
}

func savepoint(t *testing.T, ctx context.Context, fn func()) {
	t.Helper()
	tx := persistence.TxFromContext(ctx)
	_, err := tx.ExecContext(ctx, `SAVEPOINT sp`)
	require.NoError(t, err)
	fn()
	_, err = tx.ExecContext(ctx, `ROLLBACK TO SAVEPOINT sp`)
	require.NoError(t, err)
}

// ── Imports ─────────────────────────────────────────────────────────────────

func TestImportRepository_SaveFindUpdate(t *testing.T) {
	testhelper.WithTestTx(t, testDB, func(ctx context.Context) {
		f := seedImportFixture(t, ctx)
		repo := persistence.NewPostgresImportRepository(testDB, 0)
		exported := time.Date(2026, 12, 1, 8, 0, 0, 0, time.FixedZone("WIB", 7*3600))

		i := newTestImport(t, f, seedCompanyTx(t, ctx), "inst", "12", exported)
		require.NoError(t, repo.Save(ctx, i))

		got, err := repo.FindLiveByKey(ctx, f.solutionID, "inst", "12")
		require.NoError(t, err)
		assert.Equal(t, i.ID, got.ID)
		assert.Equal(t, entity.StatusApplied, got.Status)
		assert.Equal(t, vo.ModeCreate, got.Mode)
		assert.True(t, exported.Equal(got.LastExportedAt))
		assert.Equal(t, f.clientID, *got.Actor.ClientID)
		assert.Nil(t, got.Actor.UserID)

		_, err = repo.FindByID(ctx, seedSolutionTx(t, ctx), i.ID)
		testhelper.AssertDomainError(t, err, constant.CodeImportNotFound)

		require.NoError(t, i.RecordRun("sha256:new", exported.Add(time.Hour), time.Now()))
		_, err = i.Complete(time.Now())
		require.NoError(t, err)
		require.NoError(t, repo.Update(ctx, i))
		got, err = repo.FindByIDForUpdate(ctx, f.solutionID, i.ID)
		require.NoError(t, err)
		assert.Equal(t, entity.StatusCompleted, got.Status)
		assert.Equal(t, "sha256:new", got.LastBundleHash)
		assert.NotNil(t, got.CompletedAt)

		ghost := newTestImport(t, f, seedCompanyTx(t, ctx), "inst", "ghost", exported)
		testhelper.AssertDomainError(t, repo.Update(ctx, ghost), constant.CodeImportNotFound)
	})
}

func TestImportRepository_LiveUniqueness(t *testing.T) {
	testhelper.WithTestTx(t, testDB, func(ctx context.Context) {
		f := seedImportFixture(t, ctx)
		repo := persistence.NewPostgresImportRepository(testDB, 0)
		now := time.Now()
		company := seedCompanyTx(t, ctx)

		first := newTestImport(t, f, company, "inst", "12", now)
		require.NoError(t, repo.Save(ctx, first))

		savepoint(t, ctx, func() {
			testhelper.AssertDomainError(t, repo.Save(ctx, newTestImport(t, f, seedCompanyTx(t, ctx), "inst", "12", now)),
				constant.CodeImportCompanyTaken)
		})
		savepoint(t, ctx, func() {
			testhelper.AssertDomainError(t, repo.Save(ctx, newTestImport(t, f, company, "inst", "13", now)),
				constant.CodeImportCompanyTaken)
		})

		// Setelah reverted, kunci & company boleh dipakai impor baru.
		_, err := first.Revert(now)
		require.NoError(t, err)
		require.NoError(t, repo.Update(ctx, first))
		second := newTestImport(t, f, company, "inst", "12", now)
		require.NoError(t, repo.Save(ctx, second))
		got, err := repo.FindLiveByKey(ctx, f.solutionID, "inst", "12")
		require.NoError(t, err)
		assert.Equal(t, second.ID, got.ID)
	})
}

func TestImportRepository_Runs(t *testing.T) {
	testhelper.WithTestTx(t, testDB, func(ctx context.Context) {
		f := seedImportFixture(t, ctx)
		repo := persistence.NewPostgresImportRepository(testDB, 0)
		i := newTestImport(t, f, seedCompanyTx(t, ctx), "inst", "12", time.Now())
		require.NoError(t, repo.Save(ctx, i))

		_, err := repo.LastRun(ctx, i.ID)
		testhelper.AssertDomainError(t, err, constant.CodeImportNotFound)

		for n := 1; n <= 2; n++ {
			run := &entity.Run{ImportID: i.ID, BundleHash: "sha256:x", SchemaVersion: "1", ExportedAt: time.Now(),
				Actor: i.Actor, CreatedAt: time.Now()}
			if n == 2 {
				run.Counts = map[string]map[string]int{"branches": {"created": 2}}
				run.Warnings = vo.FieldErrors{{Path: "/users/0", Code: constant.FieldInvalid}}
			}
			require.NoError(t, repo.AppendRun(ctx, run))
			assert.Equal(t, n, run.Run)
		}
		last, err := repo.LastRun(ctx, i.ID)
		require.NoError(t, err)
		assert.Equal(t, 2, last.Run)
		assert.Equal(t, 2, last.Counts["branches"]["created"])
		require.Len(t, last.Warnings, 1)
		assert.Equal(t, constant.FieldInvalid, last.Warnings[0].Code)

		savepoint(t, ctx, func() {
			err := repo.AppendRun(ctx, &entity.Run{ImportID: uuid.NewString(), BundleHash: "h", SchemaVersion: "1",
				ExportedAt: time.Now(), Actor: i.Actor, CreatedAt: time.Now()})
			testhelper.AssertDomainError(t, err, constant.CodeImportNotFound)
		})
	})
}

func TestImportRepository_LockRequiresTx(t *testing.T) {
	repo := persistence.NewPostgresImportRepository(testDB, 0)
	testhelper.AssertDomainError(t, repo.Lock(context.Background(), "s", "i", "r"), constant.CodeImportRequiresTx)
}

func TestImportRepository_LockBlocksSameKey(t *testing.T) {
	repo := persistence.NewPostgresImportRepository(testDB, 200*time.Millisecond)
	key := uuid.NewString()

	testhelper.WithTestTx(t, testDB, func(ctx context.Context) {
		require.NoError(t, repo.Lock(ctx, key, "inst", "12"))
		var timeout string
		require.NoError(t, persistence.TxFromContext(ctx).QueryRowContext(ctx, `SELECT current_setting('lock_timeout')`).Scan(&timeout))
		assert.Equal(t, "0", timeout, "lock_timeout dipulihkan setelah kunci didapat")

		other, err := testDB.BeginTx(context.Background(), nil)
		require.NoError(t, err)
		defer func() { _ = other.Rollback() }()
		otherCtx := persistence.NewTxContext(context.Background(), other)

		start := time.Now()
		testhelper.AssertDomainError(t, repo.Lock(otherCtx, key, "inst", "12"), constant.CodeImportInProgress)
		assert.Less(t, time.Since(start), 5*time.Second)

		other2, err := testDB.BeginTx(context.Background(), nil)
		require.NoError(t, err)
		defer func() { _ = other2.Rollback() }()
		assert.NoError(t, repo.Lock(persistence.NewTxContext(context.Background(), other2), key, "inst", "13"),
			"company_ref lain tidak terkunci")
	})
}

// ── External refs ───────────────────────────────────────────────────────────

func TestExternalRefRepository_UpsertFindDelete(t *testing.T) {
	testhelper.WithTestTx(t, testDB, func(ctx context.Context) {
		f := seedImportFixture(t, ctx)
		imports := persistence.NewPostgresImportRepository(testDB, 0)
		refs := persistence.NewPostgresExternalRefRepository(testDB)
		i := newTestImport(t, f, seedCompanyTx(t, ctx), "inst", "12", time.Now())
		require.NoError(t, imports.Save(ctx, i))

		branchA, branchB := uuid.NewString(), uuid.NewString()
		mk := func(ref, platformID string, hashes map[string]string) *entity.ExternalRef {
			return &entity.ExternalRef{SolutionID: f.solutionID, SourceInstance: "inst", EntityType: entity.EntityBranch,
				ExternalRef: ref, PlatformID: platformID, Origin: entity.OriginCreated, IdentityHash: "id:" + ref,
				AppliedHashes: hashes, ImportID: i.ID, UpdatedAt: time.Now()}
		}
		require.NoError(t, refs.Upsert(ctx, []*entity.ExternalRef{mk("1", branchA, map[string]string{"name": "h1"}), mk("2", branchB, nil)}))

		// Jalan ulang dengan platform_id sama memperbarui hash.
		require.NoError(t, refs.Upsert(ctx, []*entity.ExternalRef{mk("1", branchA, map[string]string{"name": "h2"})}))
		got, err := refs.FindMany(ctx, f.solutionID, "inst", entity.EntityBranch, []string{"1", "2", "3"})
		require.NoError(t, err)
		require.Len(t, got, 2)
		assert.Equal(t, "h2", got["1"].AppliedHashes["name"])
		assert.Equal(t, entity.OriginCreated, got["1"].Origin)
		assert.Empty(t, got["2"].AppliedHashes)

		empty, err := refs.FindMany(ctx, f.solutionID, "inst", entity.EntityRole, []string{"1"})
		require.NoError(t, err)
		assert.Empty(t, empty, "jenis entitas terpisah")

		savepoint(t, ctx, func() {
			testhelper.AssertDomainError(t, refs.Upsert(ctx, []*entity.ExternalRef{mk("1", uuid.NewString(), nil)}),
				constant.CodeImportRefConflict)
		})
		savepoint(t, ctx, func() {
			testhelper.AssertDomainError(t, refs.Upsert(ctx, []*entity.ExternalRef{mk("9", branchA, nil)}),
				constant.CodeImportRefConflict)
		})

		list, err := refs.FindByImport(ctx, i.ID)
		require.NoError(t, err)
		require.Len(t, list, 2)
		assert.Equal(t, "1", list[0].ExternalRef)

		require.NoError(t, refs.Delete(ctx, f.solutionID, "inst", entity.EntityBranch, []string{"2"}))
		require.NoError(t, refs.Delete(ctx, f.solutionID, "inst", entity.EntityBranch, nil))
		list, err = refs.FindByImport(ctx, i.ID)
		require.NoError(t, err)
		assert.Len(t, list, 1)

		require.NoError(t, refs.DeleteByImport(ctx, i.ID))
		list, err = refs.FindByImport(ctx, i.ID)
		require.NoError(t, err)
		assert.Empty(t, list)
	})
}

// Revert melepas semua pemetaan kecuali user yang dibuat impor (dipakai kembali impor berikutnya).
func TestExternalRefRepository_ReleaseByImport(t *testing.T) {
	testhelper.WithTestTx(t, testDB, func(ctx context.Context) {
		f := seedImportFixture(t, ctx)
		imports := persistence.NewPostgresImportRepository(testDB, 0)
		refs := persistence.NewPostgresExternalRefRepository(testDB)
		i := newTestImport(t, f, seedCompanyTx(t, ctx), "inst", "12", time.Now())
		require.NoError(t, imports.Save(ctx, i))
		mk := func(t entity.EntityType, ref string, origin entity.Origin) *entity.ExternalRef {
			return &entity.ExternalRef{SolutionID: f.solutionID, SourceInstance: "inst", EntityType: t, ExternalRef: ref,
				PlatformID: uuid.NewString(), Origin: origin, IdentityHash: "id", ImportID: i.ID, UpdatedAt: time.Now()}
		}
		require.NoError(t, refs.Upsert(ctx, []*entity.ExternalRef{
			mk(entity.EntityCompany, "12", entity.OriginCreated), mk(entity.EntityBranch, "1", entity.OriginCreated),
			mk(entity.EntityUser, "1", entity.OriginCreated), mk(entity.EntityUser, "2", entity.OriginMatched),
		}))

		require.NoError(t, refs.ReleaseByImport(ctx, i.ID))
		list, err := refs.FindByImport(ctx, i.ID)
		require.NoError(t, err)
		require.Len(t, list, 1)
		assert.Equal(t, entity.EntityUser, list[0].EntityType)
		assert.Equal(t, "1", list[0].ExternalRef)
	})
}

// Penghalang revert: event company sejak impor dibuat yang tidak memuat import_id impor itu.
func TestImportRepository_HasForeignEvents(t *testing.T) {
	testhelper.WithTestTx(t, testDB, func(ctx context.Context) {
		imports := persistence.NewPostgresImportRepository(testDB, 0)
		company, importID := seedCompanyTx(t, ctx), uuid.NewString()
		since := time.Now().Add(-time.Minute)
		insert := func(payload string, at time.Time) {
			_, err := persistence.TxFromContext(ctx).ExecContext(ctx,
				`INSERT INTO events (event_type, company_id, payload, occurred_at) VALUES ('x', $1, $2, $3)`, company, payload, at)
			require.NoError(t, err)
		}
		insert(`{"id": "lama"}`, since.Add(-time.Hour)) // sebelum impor
		insert(`{"origin": "import", "import_id": "`+importID+`"}`, since.Add(time.Second))
		got, err := imports.HasForeignEvents(ctx, company, importID, since)
		require.NoError(t, err)
		assert.False(t, got)

		insert(`{"origin": "import", "import_id": "`+uuid.NewString()+`"}`, since.Add(time.Second))
		got, err = imports.HasForeignEvents(ctx, company, importID, since)
		require.NoError(t, err)
		assert.True(t, got, "impor lain")
	})
}

// ── Pendukung impor di repository lain ──────────────────────────────────────

func TestPlanRepository_FindByCodeForShare(t *testing.T) {
	testhelper.WithTestTx(t, testDB, func(ctx context.Context) {
		sol := seedSolutionTx(t, ctx)
		plans := persistence.NewPostgresPlanRepository(testDB)
		p, err := planentity.NewPlan(planentity.NewPlanParams{SolutionID: sol, Code: "pro", Name: "Pro",
			Cycles: []planentity.CycleParams{{Code: "monthly", Months: 1, Price: "10"}}}, time.Now())
		require.NoError(t, err)
		require.NoError(t, plans.Save(ctx, p))

		got, err := plans.FindByCodeForShare(ctx, sol, "pro")
		require.NoError(t, err)
		assert.Equal(t, p.ID, got.ID)
		require.Len(t, got.Cycles, 1)

		_, err = plans.FindByCodeForShare(ctx, seedSolutionTx(t, ctx), "pro")
		testhelper.AssertDomainError(t, err, planconstant.CodePlanNotFound)

		_, err = persistence.TxFromContext(ctx).ExecContext(ctx, `UPDATE plans SET deleted_at = NOW() WHERE id = $1`, p.ID)
		require.NoError(t, err)
		_, err = plans.FindByCodeForShare(ctx, sol, "pro")
		testhelper.AssertDomainError(t, err, planconstant.CodePlanNotFound)
	})
}

func TestUserRepository_FindByIdentifiers(t *testing.T) {
	testhelper.WithTestTx(t, testDB, func(ctx context.Context) {
		tx := persistence.TxFromContext(ctx)
		suffix := uuid.NewString()[:8]
		email, username := "imp-"+suffix+"@example.com", "imp_"+suffix
		phone := "+628110" + phoneDigits(suffix)
		ids := make([]string, 3)
		require.NoError(t, tx.QueryRowContext(ctx, `INSERT INTO users (email, name) VALUES ($1, 'A') RETURNING id`, email).Scan(&ids[0]))
		require.NoError(t, tx.QueryRowContext(ctx, `INSERT INTO users (phone, name) VALUES ($1, 'B') RETURNING id`, phone).Scan(&ids[1]))
		require.NoError(t, tx.QueryRowContext(ctx, `INSERT INTO users (username, name) VALUES ($1, 'C') RETURNING id`, username).Scan(&ids[2]))

		repo := persistence.NewPostgresUserRepository(testDB)
		none, err := repo.FindByIdentifiers(ctx, nil, nil, nil)
		require.NoError(t, err)
		assert.Empty(t, none)

		got, err := repo.FindByIdentifiers(ctx, []string{email, "nobody-" + suffix + "@example.com"}, []string{phone}, []string{username})
		require.NoError(t, err)
		found := map[string]bool{}
		for _, u := range got {
			found[u.ID] = true
		}
		assert.Len(t, got, 3)
		for _, id := range ids {
			assert.True(t, found[id], id)
		}

		got, err = repo.FindByIdentifiers(ctx, nil, nil, []string{username})
		require.NoError(t, err)
		require.Len(t, got, 1)
		assert.Equal(t, ids[2], got[0].ID)
	})
}

// phoneDigits — 7 digit dari prefix uuid agar nomor unik per test.
func phoneDigits(s string) string {
	out := make([]byte, 0, 7)
	for i := 0; len(out) < 7; i++ {
		out = append(out, '0'+s[i%len(s)]%10)
	}
	return string(out)
}
