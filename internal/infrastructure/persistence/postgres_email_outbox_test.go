package persistence_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"platform-service/internal/app/port"
	"platform-service/internal/infrastructure/crypto"
	"platform-service/internal/infrastructure/persistence"
	"platform-service/internal/testhelper"
)

// Banyak worker mengklaim bersamaan: setiap pekerjaan hanya didapat satu worker.
func TestEmailOutbox_ConcurrentClaimNoDuplicates(t *testing.T) {
	ctx := context.Background()
	cipher, err := crypto.NewAESCipher(testhelper.TestWebhookSecretKey)
	require.NoError(t, err)
	repo := persistence.NewPostgresEmailOutbox(testDB, cipher, true)

	for round := range 10 {
		for range 40 {
			require.NoError(t, repo.Enqueue(ctx, port.MailJob{Kind: port.MailJobMessage, To: "a@b.co"}, time.Now().Add(time.Hour)))
		}
		now := time.Now().Add(time.Minute)
		var (
			wg    sync.WaitGroup
			mu    sync.Mutex
			count = map[string]int{}
			start = make(chan struct{})
		)
		for range 8 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				got, err := repo.ClaimDue(ctx, now, time.Hour, 20)
				assert.NoError(t, err)
				mu.Lock()
				defer mu.Unlock()
				for _, q := range got {
					count[q.ID]++
				}
			}()
		}
		close(start)
		wg.Wait()
		assert.Len(t, count, 40, "putaran %d", round)
		for id, n := range count {
			assert.Equal(t, 1, n, id)
			require.NoError(t, repo.MarkSent(ctx, id, time.Now()))
		}
	}
}
