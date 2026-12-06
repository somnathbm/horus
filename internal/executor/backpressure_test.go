package executor

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/somnathbm/horus/internal/health"
	"github.com/somnathbm/horus/internal/target"
)

// test observer
type testObserver struct {
	mu sync.Mutex

	// main metrics
	producerDuration time.Duration
	totalEnqueueTime time.Duration
	maxQueueDepth    int

	// test only counters/signals
	dispatchCount           int
	producerCompletionCount int
	twoDispatchedCh         chan struct{} // to signal main to wait
}

func (to *testObserver) ObserveProducerDuration(duration time.Duration) {
	to.mu.Lock()
	defer to.mu.Unlock()
	to.producerDuration = duration
	to.producerCompletionCount++
}
func (to *testObserver) ObserveEnqueueLatency(duration time.Duration) {
	to.mu.Lock()
	defer to.mu.Unlock()
	to.totalEnqueueTime += duration
}
func (to *testObserver) ObserveQueueDepth(depth int) {
	to.mu.Lock()
	defer to.mu.Unlock()
	to.maxQueueDepth = max(to.maxQueueDepth, depth)
	to.dispatchCount += 1
	// only close channel if channel is initialized and 2 targets are dispatched
	if to.twoDispatchedCh != nil && to.dispatchCount == 2 {
		close(to.twoDispatchedCh)
	}
}

// thread safe getters
func (to *testObserver) getProducerDuration() time.Duration {
	to.mu.Lock()
	defer to.mu.Unlock()
	return to.producerDuration
}
func (to *testObserver) getEnqueueLatency() time.Duration {
	to.mu.Lock()
	defer to.mu.Unlock()
	return to.totalEnqueueTime
}

func (to *testObserver) getQueueDepth() int {
	to.mu.Lock()
	defer to.mu.Unlock()
	return to.maxQueueDepth
}

func (to *testObserver) getDispatchCount() int {
	to.mu.Lock()
	defer to.mu.Unlock()
	return to.dispatchCount
}
func (to *testObserver) getProducerCompletionCount() int {
	to.mu.Lock()
	defer to.mu.Unlock()
	return to.producerCompletionCount
}

// a slow evaluator
type slowEvaluator struct {
	mu             sync.RWMutex
	evaluationTime time.Duration
	calls          map[string]int
	status         health.WorkloadStatus
	err            error
}

func (se *slowEvaluator) Evaluate(ctx context.Context, t target.Target) (health.WorkloadStatus, error) {
	time.Sleep(se.evaluationTime)

	se.mu.Lock()
	defer se.mu.Unlock()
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
				evaluationTime: 100 * time.Millisecond,
				calls:          make(map[string]int, cap(targets)),
			}

			to := &testObserver{}
			// options
			opts := []Option{
				WithObserver(to),
			}

			excutr, err := New(2, tc.queueCapacity, se, opts...)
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
			t.Logf("Total duration: %fs\n", endTime)
			t.Logf("Total evaluation: %d\n", se.TotalCallCount())
			t.Logf("Total target processed: %d\n", totalTargetProcessedCount)

			// additional metrics
			t.Logf("Producer total duration: %v\n", to.getProducerDuration())
			t.Logf("Producer total enqueue duration: %v\n", to.getEnqueueLatency())
			t.Logf("Producer max queue occupancy: %v\n", to.getQueueDepth())

			// assertions
			if se.TotalCallCount() != len(targets) {
				t.Errorf("expecting %v total calls, got %v", len(targets), se.TotalCallCount())
			}
			if totalTargetProcessedCount != len(targets) {
				t.Errorf("expecting %v result count, got %v", len(targets), totalTargetProcessedCount)
			}
			if to.getQueueDepth() > tc.queueCapacity {
				t.Errorf("expecting max queue depth within capacity, got %v", to.getQueueDepth())
			}
			if to.getProducerDuration() <= 0 {
				t.Errorf("expecting positive producer duration, got %v", to.getProducerDuration())
			}
			if to.getEnqueueLatency() > to.getProducerDuration() {
				t.Errorf("expecting queue latency to be within producer duration, got %v", to.getEnqueueLatency())
			}
		})
	}
}

// slow consumer test
func TestBackpressure_SlowConsumer(t *testing.T) {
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
		consumerDelay time.Duration
	}{
		{
			name:          "fast-consumer",
			consumerDelay: 0 * time.Millisecond,
		},
		{
			name:          "slow-consumer",
			consumerDelay: 200 * time.Millisecond,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// constructor
			se := &slowEvaluator{
				evaluationTime: 100 * time.Millisecond,
				calls:          make(map[string]int, cap(targets)),
			}

			to := &testObserver{}
			// options
			opts := []Option{
				WithObserver(to),
			}

			excutr, err := New(2, 2, se, opts...)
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
				// simulate latency here
				time.Sleep(tc.consumerDelay)
				totalTargetProcessedCount++
			}
			endTime := time.Since(startTime).Seconds()
			t.Logf("Total duration: %fs\n", endTime)
			t.Logf("Total evaluation: %d\n", se.TotalCallCount())
			t.Logf("Total target processed: %d\n", totalTargetProcessedCount)

			// additional metrics
			t.Logf("Producer total duration: %v\n", to.getProducerDuration())
			t.Logf("Producer total enqueue duration: %v\n", to.getEnqueueLatency())
			t.Logf("Producer max queue occupancy: %v\n", to.getQueueDepth())

			// assertions
			if se.TotalCallCount() != len(targets) {
				t.Errorf("expecting %v total calls, got %v", len(targets), se.TotalCallCount())
			}
			if totalTargetProcessedCount != len(targets) {
				t.Errorf("expecting %v result count, got %v", len(targets), totalTargetProcessedCount)
			}
			if to.getQueueDepth() > 2 {
				t.Errorf("expecting max queue depth within capacity, got %v", to.getQueueDepth())
			}
			if to.getProducerDuration() <= 0 {
				t.Errorf("expecting positive producer duration, got %v", to.getProducerDuration())
			}
			if to.getEnqueueLatency() > to.getProducerDuration() {
				t.Errorf("expecting queue latency to be within producer duration, got %v", to.getEnqueueLatency())
			}
		})
	}
}

/*
Cancellation under blocking producer backpressure / saturation.
Test objective - graceful pipeline termination under cancellation in backpressure.
Test sequence:
 1. block main -> assert evaluate have 1 in-progress target
 2. block main -> assert 2 targets are dispatched
 3. cancel
 4. assert pipeline shutdown
*/
func TestBackpressure_Cancellation(t *testing.T) {
	// ============= 1. Set up ===============
	// context
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	// to protect other signal reads from being indefinitely blocked
	watchdogCtx, stopWatchdog := context.WithTimeout(t.Context(), 5*time.Second)
	defer stopWatchdog()

	// 3 targets
	targets := []target.Target{
		{ID: "target01"},
		{ID: "target02"},
		{ID: "target03"},
	}

	// test params
	workerCount := 1   // <- only 1 worker can pickup incoming target
	queueCapacity := 1 // <- only 1 pending target can be buffered i.e. 1 -> in-process; 1 -> buffered; 1 -> waiting

	// constructor
	be := &blockingEvaluator{
		calls:   make(map[string]int, cap(targets)),
		started: make(chan string),
	}

	to := &testObserver{
		twoDispatchedCh: make(chan struct{}),
	}
	// options
	opts := []Option{
		WithObserver(to),
	}

	excutr, err := New(workerCount, queueCapacity, be, opts...)
	if err != nil {
		t.Fatalf("expecting nil error, but got %v", err)
	}
	if excutr == nil {
		t.Fatalf("expecting non-nil executor, but got nil")
	}

	// ============= 2. Run ===============
	resultCh := excutr.Run(ctx, targets)

	// ============= 3. Sync to worker routine's do-test signal ===============
	select {
	case <-be.started:
	case <-watchdogCtx.Done():
		t.Fatal("timed out waiting for evaluation to start")
	}

	// ============= 4. Begin pre-cancellation assertion ==============
	// assert - 1 target is curently being evaluated
	if calls := be.TotalCallCount(); calls != 1 {
		t.Fatalf("expecting exactly 1 in-progress target, got %v", calls)
	}

	// ============ 5. Block test goroutine to let producer routine complete first ============
	select {
	case <-to.twoDispatchedCh:
	case <-watchdogCtx.Done():
		t.Fatal("timed out waiting for 2 targets to be dispatched dignal")
	}

	// assert - 2 targets are correctly dispatched
	if dspatchCount := to.getDispatchCount(); dspatchCount != 2 {
		t.Fatalf("expecting exactly 2 dispatched targets, got %v", dspatchCount)
	}
	// assert - max 1 queue occupancy
	if maxQOccupancy := to.getQueueDepth(); maxQOccupancy != 1 {
		t.Fatalf("expecting max 1 queue occupancy, got %v", maxQOccupancy)
	}
	// assert - 0 producer completion count
	if prodCompletionCount := to.getProducerCompletionCount(); prodCompletionCount != 0 {
		t.Fatalf("expecting 0 producer completion count, got %v", prodCompletionCount)
	}
	// twoDispatchedCh channel eventually get closed inside producer routine after 2 dispatch count

	// =========== 6. Cancel context ===================
	cancel()

	// =========== 7. Continue draining resultCh ================
	totalResultCount := 0

drainLoop:
	for {
		select {
		case _, ok := <-resultCh:
			if !ok {
				break drainLoop
			}
			totalResultCount++
		case <-watchdogCtx.Done():
			t.Fatal("timed out waiting for resultCh")
		}
	}

	// ========== 8. post-cancellation assertion ===============
	// assert - zero emitted results
	if totalResultCount != 0 {
		t.Errorf("expecting no emitted results, got: %d", totalResultCount)
	}
	// assert - 1 target evaluation count
	if calls := be.TotalCallCount(); calls != 1 {
		t.Fatalf("expecting exactly 1 evaluation invocation.	, got %v", calls)
	}
	// assert - 2 targets were correctly dispatched
	if dspatchCount := to.getDispatchCount(); dspatchCount != 2 {
		t.Fatalf("expecting exactly 2 dispatched targets, got %v", dspatchCount)
	}
	// assert - max 1 queue occupancy
	if maxQOccupancy := to.getQueueDepth(); maxQOccupancy != 1 {
		t.Fatalf("expecting max 1 queue occupancy, got %v", maxQOccupancy)
	}
	// assert - producer completion reported exactly once
	if prodCompletionCount := to.getProducerCompletionCount(); prodCompletionCount != 1 {
		t.Errorf("expecting exactly 1 producer completion, got: %d", prodCompletionCount)
	}
}
