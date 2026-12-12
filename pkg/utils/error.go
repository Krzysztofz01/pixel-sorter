package utils

import (
	"sync/atomic"
)

// ErrorTrap is a atomic error trap which can be used to capture the first error across multiple goroutines.
type ErrorTrap struct {
	p atomic.Pointer[error]
}

// Set sets the error value. If an error has been already set the new value will be discarded.
func (et *ErrorTrap) Set(err error) bool {
	if err == nil || et.p.Load() != nil {
		return false
	}

	e := err
	return et.p.CompareAndSwap(nil, &e)
}

// IsSet checks whether an error has been set.
func (et *ErrorTrap) IsSet() bool {
	return et.p.Load() != nil
}

// Error returns the captured error
func (et *ErrorTrap) Error() error {
	if p := et.p.Load(); p != nil {
		return *p
	}

	return nil
}
