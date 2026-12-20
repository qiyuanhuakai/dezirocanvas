//go:build !windows

package touchpad

import (
	"sync"
	"sync/atomic"
	"time"
)

// Reader provides the Precision Touchpad Raw Input API on non-Windows platforms.
// Because Windows Precision Touchpad Raw Input HID is Windows-only, this stub
// safely reports Available() == false while keeping all configuration methods
// and lifecycle calls valid and race-free.
type Reader struct {
	mu             sync.RWMutex
	enabled        atomic.Bool
	suppressMouse  atomic.Bool
	preserveAspect atomic.Bool
	target         MappingTarget
	onSample       func(Sample)
}

// NewReader creates a non-Windows stub touchpad Reader.
func NewReader(cfg Config) *Reader {
	r := &Reader{
		target: cfg.Target,
		onSample: cfg.OnSample,
	}
	r.enabled.Store(cfg.Enabled)
	r.suppressMouse.Store(cfg.SuppressMouseWhileContact)
	r.preserveAspect.Store(cfg.PreserveAspect)
	return r
}

// Start is a no-op on non-Windows platforms and returns nil.
func (r *Reader) Start() error {
	return nil
}

// Stop disables the reader on non-Windows platforms for mouse safety parity.
func (r *Reader) Stop() {
	r.enabled.Store(false)
}

// Close stops the reader and implements io.Closer.
func (r *Reader) Close() error {
	r.Stop()
	return nil
}

// SetEnabled enables or disables touchpad tablet mode.
func (r *Reader) SetEnabled(enabled bool) {
	r.enabled.Store(enabled)
}

// IsEnabled reports whether touchpad tablet mode is currently enabled.
func (r *Reader) IsEnabled() bool {
	return r.enabled.Load()
}

// SetSuppressMouseWhileContact configures mouse suppression while touching.
func (r *Reader) SetSuppressMouseWhileContact(suppress bool) {
	r.suppressMouse.Store(suppress)
}

// SuppressMouseWhileContact reports whether mouse suppression while touching is configured.
func (r *Reader) SuppressMouseWhileContact() bool {
	return r.suppressMouse.Load()
}

// SetTarget sets the active MappingTarget.
func (r *Reader) SetTarget(target MappingTarget) {
	r.mu.Lock()
	r.target = target
	r.mu.Unlock()
}

// Target returns the active MappingTarget.
func (r *Reader) Target() MappingTarget {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.target
}

// SetPreserveAspect sets whether the reader's Mapper preserves touchpad aspect ratio.
func (r *Reader) SetPreserveAspect(preserve bool) {
	r.preserveAspect.Store(preserve)
}

// PreserveAspect reports whether aspect-ratio preservation is enabled.
func (r *Reader) PreserveAspect() bool {
	return r.preserveAspect.Load()
}

// SetOnSample updates the sample callback.
func (r *Reader) SetOnSample(fn func(Sample)) {
	r.mu.Lock()
	r.onSample = fn
	r.mu.Unlock()
}

// Available always returns false on non-Windows platforms.
func (r *Reader) Available() bool {
	return false
}

// DeviceInfo returns an unavailable DeviceInfo on non-Windows platforms.
func (r *Reader) DeviceInfo() DeviceInfo {
	return DeviceInfo{Available: false}
}

// IsContactDown always returns false on non-Windows platforms.
func (r *Reader) IsContactDown() bool {
	return false
}

// LastHIDTime always returns the zero time on non-Windows platforms.
func (r *Reader) LastHIDTime() time.Time {
	return time.Time{}
}

// Mapper returns a Mapper reflecting the reader's current settings and device info.
func (r *Reader) Mapper() Mapper {
	return NewMapper(r.Target(), r.PreserveAspect(), r.DeviceInfo())
}
