package services

import (
	"backend/internal/models"
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

type mockCardStore struct {
	calls atomic.Int32
	cards []*models.Card
}

func (m *mockCardStore) GetCardBySet(_ context.Context, _ string) ([]*models.Card, error) {
	m.calls.Add(1)
	// Simulate a slow MongoDB Atlas round-trip so all 50 goroutines collide inside the cold-cache window.
	time.Sleep(25 * time.Millisecond)
	return m.cards, nil
}

func makeTestSet() []*models.Card {
	cards := make([]*models.Card, 0, 15)
	rarities := []struct {
		rarity string
		count  int
	}{
		{rarity: "mythic", count: 1},
		{rarity: "rare", count: 1},
		{rarity: "uncommon", count: 3},
		{rarity: "common", count: 10},
	}

	for _, r := range rarities {
		for i := range r.count {
			cards = append(cards, &models.Card{
				ID:      bson.NewObjectID(),
				SetCode: "BLB",
				Rarity:  r.rarity,
				Name:    fmt.Sprintf("%s Card %d", r.rarity, i),
			})
		}
	}
	return cards
}

func TestPackServiceDoubleCheckedLocking(t *testing.T) {
	mockRepo := &mockCardStore{cards: makeTestSet()}
	svc := NewPackService(mockRepo, nil)

	const workers = 50
	startGate := make(chan struct{})
	errCh := make(chan error, workers)
	var wg sync.WaitGroup

	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-startGate

			pack, err := svc.OpenPack(context.Background(), "BLB", "user1")
			if err != nil {
				errCh <- err
				return
			}
			if len(pack) != 14 {
				errCh <- fmt.Errorf("expected 14 cards in booster pack, got %d", len(pack))
			}
		}()
	}

	close(startGate)
	wg.Wait()
	close(errCh)

	for err := range errCh {
		t.Errorf("concurrent OpenPack error: %v", err)
	}

	if got := mockRepo.calls.Load(); got != 1 {
		t.Fatalf("expected exactly 1 DB query via double-checked locking, got %d", got)
	}
}
