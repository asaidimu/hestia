package abstract

// DispatcherProvider returns the dispatcher to use for in-process message
// dispatch. Implementations may return a late-bound/chained dispatcher.
type DispatcherProvider func() Dispatcher
