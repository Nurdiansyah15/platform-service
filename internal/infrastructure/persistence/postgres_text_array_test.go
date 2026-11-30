package persistence_test

import (
	"context"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"

	"platform-service/internal/infrastructure/persistence"
	"platform-service/internal/testhelper"
)

// Repository baru dibaca banyak goroutine sekaligus, seperti saat server baru menyala. Diulang
// agar pemindaian bertumpuk: state bersama (mis. pgtype.Map) membuat test ini gagal di -race.
func TestTextArray_ConcurrentReads(t *testing.T) {
	id := testhelper.MustSeedSolution(t, testDB, testhelper.UniqueCode("arr"), "active")
	const workers = 8
	for range 30 {
		repo := persistence.NewPostgresSolutionRepository(testDB)
		start := make(chan struct{})
		var wg sync.WaitGroup
		for range workers {
			wg.Add(1)
			go func() {
				defer wg.Done()
				conn, err := testDB.Conn(context.Background())
				if !assert.NoError(t, err) {
					return
				}
				_ = conn.Close()
				<-start
				for range 5 {
					_, err := repo.FindByID(context.Background(), id)
					assert.NoError(t, err)
				}
			}()
		}
		close(start)
		wg.Wait()
	}
}
