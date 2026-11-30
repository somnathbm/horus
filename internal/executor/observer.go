package executor

import (
	"sync"
	"time"
)

type Observer interface {
	ObserveProducerDuration()
	// ObserveEnqueueLatency()
	// ObserveQueueDepth()
}

type testObserver struct {
	mu sync.Mutex

	producerDuration time.Duration
	totalEnqueueTime time.Duration
	maxQueueDepth    int
}

func (t *testObserver) ObserveProducerDuration() {}

// no-op implementation
type NoOpObserver struct{}

func (n *NoOpObserver) ObserveProducerDuration() {}
