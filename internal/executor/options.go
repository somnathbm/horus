package executor

type Option func(*Executor)

// with optional observer
func WithObserver(ob Observer) Option {
	return func(ex *Executor) {
		if ob != nil {
			ex.observer = ob
		}
	}
}
