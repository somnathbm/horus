package executor

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/somnathbm/horus/internal/health"
	"github.com/somnathbm/horus/internal/target"
)

var (
	errNoWorkers                 = errors.New("no available workers")
	errInsufficientQueueCapacity = errors.New("insufficient queue capacity")
	errNoEvaluator               = errors.New("no target evaluator")
)

// evaluation result envelope
type Result struct {
	TargetID string
	Status   health.WorkloadStatus
	Err      error
}

// an evaluator interface that will actually evaluate a target
type Evaluator interface {
	Evaluate(ctx context.Context, t target.Target) (health.WorkloadStatus, error)
}

// =================== Executor ================
// executor type
type Executor struct {
	workerCount   int
	queueCapacity int
	evaluator     Evaluator
	observer      Observer
}

// constructor
func New(wc int, qc int, ev Evaluator, opts ...Option) (*Executor, error) {
	if wc <= 0 {
		return nil, fmt.Errorf("config error: %w", errNoWorkers)
	}
	if qc < 0 {
		return nil, fmt.Errorf("config error: %w", errInsufficientQueueCapacity)
	}
	if ev == nil {
		return nil, fmt.Errorf("config error: %w", errNoEvaluator)
	}

	// default parameters
	ex := &Executor{
		workerCount:   wc,
		queueCapacity: qc,
		evaluator:     ev,
		observer:      noopObserver{},
	}

	// iterate through optional parameters
	for _, option := range opts {
		if option != nil {
			option(ex)
		}
	}

	// now return the final executor
	return ex, nil
}

// worker function
func worker(ctx context.Context, eval Evaluator, targetQueue <-chan target.Target, resultCh chan<- Result) {
	for {
		select {
		case <-ctx.Done():
			return
		case target, ok := <-targetQueue:
			if !ok {
				return
			}
			status, err := eval.Evaluate(ctx, target)
			// for in-flight requests, result must not ommit
			if err := ctx.Err(); err != nil {
				return
			}
			// construct result
			result := Result{
				TargetID: target.ID,
				Status:   status,
				Err:      err,
			}

			// protects results from forever blocking
			select {
			case <-ctx.Done():
				return
			case resultCh <- result:
			}
		}
	}
}

// workerpool orchestrator
func (ex *Executor) Run(ctx context.Context, targets []target.Target) <-chan Result {
	// result channel
	resultCh := make(chan Result)

	// if context is cancelled even before workers are called
	if err := ctx.Err(); err != nil {
		close(resultCh)
		return resultCh
	}

	// queue and worker group
	targetQueue := make(chan target.Target, ex.queueCapacity)
	var wg sync.WaitGroup

	// tell waitgroups to also watch for producer
	wg.Add(1)
	// producer
	go func() {
		var producerDurationStart time.Time

		// cleanup function
		cleanup := func() {
			producerDurationEnd := time.Since(producerDurationStart)
			ex.observer.ObserveProducerDuration(producerDurationEnd)
			close(targetQueue)
			wg.Done()
		}
		defer cleanup()

		producerDurationStart = time.Now()
		for _, target := range targets {
			producerEnqueueDurationStart := time.Now()
			select {
			case <-ctx.Done():
				return
			case targetQueue <- target:
				producerEnqueueDurationEnd := time.Since(producerEnqueueDurationStart)
				ex.observer.ObserveEnqueueLatency(producerEnqueueDurationEnd)
				ex.observer.ObserveQueueDepth(len(targetQueue))
			}
		}
	}()

	// consumer
	for range ex.workerCount {
		// spin off worker
		wg.Go(func() {
			worker(ctx, ex.evaluator, targetQueue, resultCh)
		})
	}

	// co-ordinator
	go func() {
		wg.Wait()
		// producer instrumentation is done, when queue is closed
		// that means when queue is closed, its guaranteed that producer is done with instrumentation
		// and its time to close the result channel as well
		select {
		case <-ctx.Done():
			return
		case _, ok := <-targetQueue:
			if !ok {
				close(resultCh)
			}
		}
	}()

	// process
	return resultCh
}
