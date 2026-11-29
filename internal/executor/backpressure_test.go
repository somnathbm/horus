package executor

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/somnathbm/horus/internal/health"
	"github.com/somnathbm/horus/internal/target"
)

// a slow evaluator
type slowEvaluator struct {
	mu             sync.RWMutex
	evaluationTime int
	calls          map[string]int
	status         health.WorkloadStatus
	err            error
}

func (se *slowEvaluator) Evaluate(ctx context.Context, t target.Target) (health.WorkloadStatus, error) {
	defer se.mu.Unlock()
	time.Sleep(time.Duration(se.evaluationTime) * time.Millisecond)

	se.mu.Lock()
	se.calls[t.ID]++
	return se.status, se.err
}

func (se *slowEvaluator) TotalCallCount() int {
	defer se.mu.RUnlock()
	se.mu.RLock()

	totalCount := 0
	for _, v := range se.calls {
		totalCount += v
	}
	return totalCount
}

func TestBackpressure_QueueCapacity(t *testing.T) {
	// 20 targets
	targets := []target.Target{
		{ID: "target01"},
		{ID: "target02"},
		{ID: "target03"},
		{ID: "target04"},
		{ID: "target05"},
		{ID: "target06"},
		{ID: "target07"},
		{ID: "target08"},
		{ID: "target09"},
		{ID: "target10"},
		{ID: "target11"},
		{ID: "target12"},
		{ID: "target13"},
		{ID: "target14"},
		{ID: "target15"},
		{ID: "target16"},
		{ID: "target17"},
		{ID: "target18"},
		{ID: "target19"},
		{ID: "target20"},
	}

	// test cases
	tests := []struct {
		name          string
		queueCapacity int
	}{
		{
			name:          "queue-size-zero",
			queueCapacity: 0,
		},
		{
			name:          "queue-size-two",
			queueCapacity: 2,
		},
		{
			name:          "queue-size-twenty",
			queueCapacity: 20,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// constructor
			se := &slowEvaluator{
				evaluationTime: 100,
				calls:          make(map[string]int, cap(targets)),
			}

			excutr, err := New(2, tc.queueCapacity, se)
			if err != nil {
				t.Fatalf("expecting nil error, but got %v", err)
			}
			if excutr == nil {
				t.Fatalf("expecting non-nil executor, but got nil")
			}

			// run
			startTime := time.Now()
			resultCh := excutr.Run(t.Context(), targets)

			// metrics
			totalTargetProcessedCount := 0

			for range resultCh {
				totalTargetProcessedCount++
			}
			endTime := time.Since(startTime).Seconds()
			fmt.Println("+++++++++")
			fmt.Printf("Total duration: %fs\n", endTime)
			fmt.Printf("Total evaluation: %d\n", se.TotalCallCount())
			fmt.Printf("Total target processed: %d\n", totalTargetProcessedCount)
		})
	}
}
