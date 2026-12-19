package touchpad

import (
	"math"
	"strings"
	"sync"
	"time"
)

const (
	// DefaultTouchpadAspect is the default physical aspect ratio (16:10) assumed
	// when a touchpad device does not report physical or logical dimensions.
	DefaultTouchpadAspect = 1.6

	// DefaultSuppressTimeout is the ironclad fail-safe duration after which mouse
	// suppression automatically disengages if no fresh HID packet has arrived.
	DefaultSuppressTimeout = 80 * time.Millisecond

	// multiTouchStaleGap resets multi-touch lockout if no HID events arrive for
	// this duration and a fresh single-finger contact begins (protects against
	// dropped firmware lift packets).
	multiTouchStaleGap = 250 * time.Millisecond
)

// MappingTarget selects which screen region absolute touchpad coordinates map onto.
type MappingTarget int

const (
	// MapToZoomBox maps the touchpad onto the Local Zoom Box writing pad when open,
	// falling back to the canvas region when the Zoom Box is closed.
	MapToZoomBox MappingTarget = iota
	// MapToCanvas maps the touchpad onto the main canvas region.
	MapToCanvas
)

// String returns the canonical string identifier for a MappingTarget.
func (t MappingTarget) String() string {
	switch t {
	case MapToCanvas:
		return "canvas"
	default:
		return "zoombox"
	}
}

// ParseMappingTarget parses a string identifier ("zoombox" / "canvas") into a MappingTarget.
// Unknown values default to MapToZoomBox.
func ParseMappingTarget(s string) MappingTarget {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "canvas":
		return MapToCanvas
	default:
		return MapToZoomBox
	}
}

// Sample represents a single normalized precision touchpad contact report.
type Sample struct {
	NormX        float64   // Normalized horizontal position strictly in [0.0, 1.0].
	NormY        float64   // Normalized vertical position strictly in [0.0, 1.0].
	Contact      bool      // True while the finger tip switch is down.
	ContactID    uint32    // Hardware contact identifier from HID digitizer report.
	ContactCount int       // Active contact count reported by the touchpad packet.
	Timestamp    time.Time // Timestamp when the HID report was captured.
}

// Normalized returns a copy of s with NormX and NormY strictly clamped to [0.0, 1.0].
func (s Sample) Normalized() Sample {
	s.NormX = ClampNorm(s.NormX)
	s.NormY = ClampNorm(s.NormY)
	return s
}

// ClampNorm strictly clamps v to [0.0, 1.0], mapping NaN and -Inf to 0.0 and +Inf to 1.0.
func ClampNorm(v float64) float64 {
	if math.IsNaN(v) || v <= 0 {
		return 0
	}
	if math.IsInf(v, 1) || v >= 1 {
		return 1
	}
	return v
}

// NormalizeCoord maps a raw integer HID coordinate in [minVal, maxVal] to [0.0, 1.0].
// Returns 0.0 if maxVal <= minVal.
func NormalizeCoord(val, minVal, maxVal int32) float64 {
	if maxVal <= minVal {
		return 0
	}
	span := float64(maxVal) - float64(minVal)
	return ClampNorm((float64(val) - float64(minVal)) / span)
}

// DeviceInfo describes the detected Precision Touchpad hardware capabilities.
type DeviceInfo struct {
	Name           string
	LogicalMinX    int32
	LogicalMaxX    int32
	LogicalMinY    int32
	LogicalMaxY    int32
	PhysicalWidth  float64 // Physical width in millimeters, if reported by HID descriptor.
	PhysicalHeight float64 // Physical height in millimeters, if reported by HID descriptor.
	Available      bool
}

// AspectRatio returns the touchpad's width-to-height aspect ratio.
// It prefers physical dimensions when valid, falls back to logical range aspect,
// and finally defaults to DefaultTouchpadAspect (16:10).
func (d DeviceInfo) AspectRatio() float64 {
	if isValidAspectPair(d.PhysicalWidth, d.PhysicalHeight) {
		return clampAspect(d.PhysicalWidth / d.PhysicalHeight)
	}
	logW := float64(d.LogicalMaxX) - float64(d.LogicalMinX)
	logH := float64(d.LogicalMaxY) - float64(d.LogicalMinY)
	if isValidAspectPair(logW, logH) {
		return clampAspect(logW / logH)
	}
	return DefaultTouchpadAspect
}

func isValidAspectPair(w, h float64) bool {
	return !math.IsNaN(w) && !math.IsNaN(h) && !math.IsInf(w, 0) && !math.IsInf(h, 0) && w > 0 && h > 0
}

func clampAspect(r float64) float64 {
	if math.IsNaN(r) || math.IsInf(r, 0) || r <= 0 {
		return DefaultTouchpadAspect
	}
	if r < 0.25 {
		return 0.25
	}
	if r > 4.0 {
		return 4.0
	}
	return r
}

// Config configures the Precision Touchpad absolute-coordinate tablet reader.
type Config struct {
	Enabled                   bool
	Target                    MappingTarget
	PreserveAspect            bool
	SuppressMouseWhileContact bool
	OnSample                  func(Sample)
}

// DefaultConfig returns sensible defaults for Precision Touchpad tablet mode.
func DefaultConfig() Config {
	return Config{
		Enabled:                   false,
		Target:                    MapToZoomBox,
		PreserveAspect:            true,
		SuppressMouseWhileContact: true,
	}
}

// ShouldSuppressMouse evaluates the fail-safe mouse-emulation suppression condition.
// It returns true ONLY when touchpad mode is enabled, suppression is enabled, a finger
// is currently in contact, and the most recent HID packet arrived strictly within timeout.
// Any missing timestamp, clock skew, or timeout >= limit fails open (returns false)
// so the user's OS mouse can never become stuck.
func ShouldSuppressMouse(enabled, suppressMouse, contactDown bool, lastHIDMonoNano, nowMonoNano int64, timeout time.Duration) bool {
	if !enabled || !suppressMouse || !contactDown {
		return false
	}
	if timeout <= 0 {
		timeout = DefaultSuppressTimeout
	}
	if lastHIDMonoNano <= 0 || nowMonoNano < lastHIDMonoNano {
		return false
	}
	return (nowMonoNano - lastHIDMonoNano) < timeout.Nanoseconds()
}

// FilterAction describes the state transition produced by FilterSingleFinger.
type FilterAction int

const (
	// FilterIgnore indicates the sample should be ignored (secondary finger, palm, multi-touch).
	FilterIgnore FilterAction = iota
	// FilterDown indicates the primary writing finger just touched down.
	FilterDown
	// FilterMove indicates the locked primary writing finger moved while in contact.
	FilterMove
	// FilterUp indicates the locked primary writing finger lifted cleanly.
	FilterUp
	// FilterCancel indicates an active primary stroke was canceled by multi-finger/palm input.
	FilterCancel
)

// String returns a human-readable label for a FilterAction.
func (a FilterAction) String() string {
	switch a {
	case FilterDown:
		return "down"
	case FilterMove:
		return "move"
	case FilterUp:
		return "up"
	case FilterCancel:
		return "cancel"
	default:
		return "ignore"
	}
}

// FilterSingleFinger tracks touchpad contact state so only a single primary
// writing finger drives drawing, while multi-finger scroll/pinch/palm contacts
// are cleanly rejected or cancel an active stroke without leaving stray lines.
type FilterSingleFinger struct {
	mu sync.Mutex

	locked            bool
	primaryID         uint32
	lastSample        Sample
	multiTouchBlocked bool
	downIDs           map[uint32]struct{}
	lastEventTime     time.Time
}

// NewFilterSingleFinger creates a ready-to-use single-finger state tracker.
func NewFilterSingleFinger() *FilterSingleFinger {
	return &FilterSingleFinger{
		downIDs: make(map[uint32]struct{}, 8),
	}
}

// Reset clears all active finger locks and multi-touch rejection state.
func (f *FilterSingleFinger) Reset() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.locked = false
	f.primaryID = 0
	f.lastSample = Sample{}
	f.multiTouchBlocked = false
	clear(f.downIDs)
	f.lastEventTime = time.Time{}
}

// IsLocked reports whether a primary writing finger is currently active.
func (f *FilterSingleFinger) IsLocked() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.locked
}

// PrimaryContactID returns the currently locked primary finger ContactID, if any.
func (f *FilterSingleFinger) PrimaryContactID() (uint32, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.primaryID, f.locked
}

// IsMultiTouchBlocked reports whether the filter is currently suppressing input
// due to multi-finger or palm contact until all fingers lift.
func (f *FilterSingleFinger) IsMultiTouchBlocked() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.multiTouchBlocked
}

// Process feeds a raw touchpad Sample into the single-finger tracker and returns
// the sanitized output sample alongside the resulting FilterAction.
// Callers should only forward samples when action != FilterIgnore.
func (f *FilterSingleFinger) Process(raw Sample) (Sample, FilterAction) {
	f.mu.Lock()
	defer f.mu.Unlock()

	s := raw.Normalized()

	// Stale-gap recovery: if a long time has elapsed since the previous packet
	// and a clean single-finger contact begins, clear any stale multi-touch lock
	// left behind by a dropped firmware lift report.
	if f.multiTouchBlocked && !s.Timestamp.IsZero() && !f.lastEventTime.IsZero() {
		if s.Timestamp.Sub(f.lastEventTime) >= multiTouchStaleGap && s.ContactCount <= 1 {
			f.multiTouchBlocked = false
			clear(f.downIDs)
		}
	}
	if !s.Timestamp.IsZero() {
		f.lastEventTime = s.Timestamp
	}

	if f.downIDs == nil {
		f.downIDs = make(map[uint32]struct{}, 8)
	}

	// Maintain set of active hardware contacts.
	if s.Contact {
		f.downIDs[s.ContactID] = struct{}{}
	} else {
		delete(f.downIDs, s.ContactID)
	}
	if s.ContactCount == 0 && !s.Contact {
		clear(f.downIDs)
	}

	// Detect multi-finger / palm input: either hardware reports >= 2 contacts
	// or we observe more than 1 distinct active contact ID simultaneously.
	isMulti := s.ContactCount >= 2 || len(f.downIDs) >= 2
	if isMulti {
		f.multiTouchBlocked = true
		if f.locked {
			cancel := f.lastSample
			cancel.Contact = false
			cancel.ContactID = f.primaryID
			cancel.ContactCount = s.ContactCount
			if !s.Timestamp.IsZero() {
				cancel.Timestamp = s.Timestamp
			}
			f.locked = false
			// If all contacts are already lifted in this packet, unblock immediately.
			if !s.Contact && len(f.downIDs) == 0 {
				f.multiTouchBlocked = false
			}
			return cancel, FilterCancel
		}
		if !s.Contact && len(f.downIDs) == 0 {
			f.multiTouchBlocked = false
		}
		return Sample{}, FilterIgnore
	}

	// While blocked from a prior multi-touch gesture, remain silent until all
	// remaining fingers have lifted completely (prevents stray strokes during
	// staggered 2-finger scroll release).
	if f.multiTouchBlocked {
		if !s.Contact && len(f.downIDs) == 0 {
			f.multiTouchBlocked = false
		}
		return Sample{}, FilterIgnore
	}

	// Single-finger state machine.
	if !f.locked {
		if !s.Contact {
			return Sample{}, FilterIgnore
		}
		f.locked = true
		f.primaryID = s.ContactID
		f.lastSample = s
		return s, FilterDown
	}

	// A primary finger is locked; ignore packets for any unrelated ContactID.
	if s.ContactID != f.primaryID {
		return Sample{}, FilterIgnore
	}

	if s.Contact {
		f.lastSample = s
		return s, FilterMove
	}

	// Primary finger lifted cleanly.
	f.locked = false
	f.lastSample = s
	return s, FilterUp
}

// decodeHIDPhysicalSpanMM converts HID physical min/max + unit fields into millimeters.
// Returns 0 if the descriptor does not encode a valid linear physical span.
func decodeHIDPhysicalSpanMM(physMin, physMax int32, units, unitsExp uint32) float64 {
	if physMax <= physMin {
		return 0
	}
	system := units & 0x0F
	lengthNibble := (units >> 4) & 0x0F
	if lengthNibble != 1 {
		return 0
	}
	var baseMM float64
	switch system {
	case 1: // SI Linear (centimeters)
		baseMM = 10.0
	case 3: // English Linear (inches)
		baseMM = 25.4
	default:
		return 0
	}

	var exp int
	if unitsExp <= 7 {
		exp = int(unitsExp)
	} else if unitsExp <= 15 {
		exp = int(unitsExp) - 16
	} else {
		exp = int(int32(unitsExp))
	}
	if exp < -8 || exp > 7 {
		return 0
	}

	spanMM := float64(physMax-physMin) * baseMM * math.Pow10(exp)
	if math.IsNaN(spanMM) || math.IsInf(spanMM, 0) || spanMM <= 0 {
		return 0
	}
	return spanMM
}
