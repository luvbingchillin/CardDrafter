package services

import (
	"backend/internal/models"
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"
)

type mockCardProvider struct {
	cards []*models.Card
}

func (m *mockCardProvider) GetCardBySet(_ context.Context, _ string) ([]*models.Card, error) {
	return m.cards, nil
}

func TestSimulationServiceContextCancellationWhileQueued(t *testing.T) {
	provider := &mockCardProvider{cards: makeTestSet()}
	svc := NewSimulationService(provider)

	// Saturate all semaphore permits to force the next caller to wait in the queue.
	for range maxConcurrentSims {
		svc.sem <- struct{}{}
	}
	defer func() {
		for range maxConcurrentSims {
			<-svc.sem
		}
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()

	_, err := svc.RunSimulation(ctx, "BLB", 100)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected context.DeadlineExceeded while semaphore is saturated, got %v", err)
	}
}

func TestSimulationServiceParallelBurstZeroPermitLeak(t *testing.T) {
	provider := &mockCardProvider{cards: makeTestSet()}
	svc := NewSimulationService(provider)

	const callers = 12
	const packsPerSim = 20000
	startGate := make(chan struct{})
	errCh := make(chan error, callers)
	var wg sync.WaitGroup

	for range callers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-startGate

			res, err := svc.RunSimulation(context.Background(), "BLB", packsPerSim)
			if err != nil {
				errCh <- err
				return
			}
			if res.PacksSimulated != packsPerSim {
				errCh <- fmt.Errorf("expected %d simulated packs, got %d", packsPerSim, res.PacksSimulated)
			}
		}()
	}

	close(startGate)
	wg.Wait()
	close(errCh)

	for err := range errCh {
		t.Errorf("concurrent RunSimulation error: %v", err)
	}

	if leaked := len(svc.sem); leaked != 0 {
		t.Fatalf("expected 0 leaked permits in semaphore channel, got %d", leaked)
	}
}
