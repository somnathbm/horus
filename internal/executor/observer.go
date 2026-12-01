package executor

import (
	"time"
)

// metrics instrumentor
type Observer interface {
	// Time taken to dispatch all targets
	ObserveProducerDuration(duration time.Duration)

	// Total elapsed time spent attempting channel sends
	ObserveEnqueueLatency(duration time.Duration)

	// Highest observed number of buffered targets
	ObserveQueueDepth(depth int)
}

// no-op implementation
type noopObserver struct{}

func (n noopObserver) ObserveProducerDuration(duration time.Duration) {}
func (n noopObserver) ObserveEnqueueLatency(duration time.Duration)   {}
func (n noopObserver) ObserveQueueDepth(depth int)                    {}
