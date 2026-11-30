package executor

import (
	"time"
)

type Observer interface {
	ObserveProducerDuration(duration time.Duration)
	ObserveEnqueueLatency(duration time.Duration)
	ObserveQueueDepth(depth int)
}

// no-op implementation
type noopObserver struct{}

func (n noopObserver) ObserveProducerDuration(duration time.Duration) {}
func (n noopObserver) ObserveEnqueueLatency(duration time.Duration)   {}
func (n noopObserver) ObserveQueueDepth(depth int)                    {}
