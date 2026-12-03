package executor

import (
	"time"
)

// metrics instrumentor
type Observer interface {
	// Time taken to dispatch all targets
	ObserveProducerDuration(duration time.Duration)

	// individual enqueue duration
	ObserveEnqueueLatency(duration time.Duration)

	// current sampled queue depth
	ObserveQueueDepth(depth int)

	ObserveNotify()
}

// no-op implementation
type noopObserver struct{}

func (n noopObserver) ObserveProducerDuration(duration time.Duration) {}
func (n noopObserver) ObserveEnqueueLatency(duration time.Duration)   {}
func (n noopObserver) ObserveQueueDepth(depth int)                    {}
func (n noopObserver) ObserveNotify()                                 {}
