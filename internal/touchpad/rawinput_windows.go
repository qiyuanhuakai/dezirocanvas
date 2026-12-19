//go:build windows

package touchpad

import (
	"errors"
	"fmt"
	"runtime"
	"sort"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

// Win32 / HID constants.
const (
	hwndMessage = ^uintptr(2) // HWND_MESSAGE = (HWND)-3

	wmDestroy   = 0x0002
	wmClose     = 0x0010
	wmInput     = 0x00FF
	wmMouseMove = 0x0200
	wmApp       = 0x8000
	wmSyncHook  = wmApp + 1

	whMouseLL = 14

	rimTypeHID        = 2
	ridInput          = 0x10000003
	ridiPreparsedData = 0x20000005
	ridiDeviceName    = 0x20000007
	ridiDeviceInfo    = 0x2000000b

	ridevRemove    = 0x00000001
	ridevInputSink = 0x00000100

	hidUsagePageGenericDesktop = 0x01
	hidUsageGenericX           = 0x30
	hidUsageGenericY           = 0x31

	hidUsagePageDigitizer     = 0x0D
	hidUsageDigitizerTouchPad = 0x05
	hidUsageTipSwitch         = 0x42
	hidUsageConfidence        = 0x47
	hidUsageContactID         = 0x51
	hidUsageContactCount      = 0x54

	hidpInput                 = 0
	hidpStatusSuccess         = 0x00110000
	hidpStatusBufferTooSmall  = 0xC0110005
	hidpStatusValueNotFound   = 0xC0110004
	hidpStatusIncompatibleRpt = 0xC0110006
)

// Lazy-loaded Windows DLLs (Pure Go, ZERO CGO).
var (
	user32DLL   = syscall.NewLazyDLL("user32.dll")
	hidDLL      = syscall.NewLazyDLL("hid.dll")
	kernel32DLL = syscall.NewLazyDLL("kernel32.dll")

	procRegisterClassExW        = user32DLL.NewProc("RegisterClassExW")
	procCreateWindowExW         = user32DLL.NewProc("CreateWindowExW")
	procDestroyWindow           = user32DLL.NewProc("DestroyWindow")
	procDefWindowProcW          = user32DLL.NewProc("DefWindowProcW")
	procGetMessageW             = user32DLL.NewProc("GetMessageW")
	procTranslateMessage        = user32DLL.NewProc("TranslateMessage")
	procDispatchMessageW        = user32DLL.NewProc("DispatchMessageW")
	procPostMessageW            = user32DLL.NewProc("PostMessageW")
	procPostQuitMessage         = user32DLL.NewProc("PostQuitMessage")
	procRegisterRawInputDevices = user32DLL.NewProc("RegisterRawInputDevices")
	procGetRawInputData         = user32DLL.NewProc("GetRawInputData")
	procGetRawInputDeviceInfoW  = user32DLL.NewProc("GetRawInputDeviceInfoW")
	procGetRawInputDeviceList   = user32DLL.NewProc("GetRawInputDeviceList")
	procSetWindowsHookExW       = user32DLL.NewProc("SetWindowsHookExW")
	procUnhookWindowsHookEx     = user32DLL.NewProc("UnhookWindowsHookEx")
	procCallNextHookEx          = user32DLL.NewProc("CallNextHookEx")

	procHidPGetCaps       = hidDLL.NewProc("HidP_GetCaps")
	procHidPGetValueCaps  = hidDLL.NewProc("HidP_GetValueCaps")
	procHidPGetButtonCaps = hidDLL.NewProc("HidP_GetButtonCaps")
	procHidPGetUsageValue = hidDLL.NewProc("HidP_GetUsageValue")
	procHidPGetUsages     = hidDLL.NewProc("HidP_GetUsages")

	procGetModuleHandleW = kernel32DLL.NewProc("GetModuleHandleW")
)

// Win32 & HID structures with exact ABI layout for Windows amd64/arm64/386.

type winPoint struct {
	x int32
	y int32
}

type winMsg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      winPoint
}

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type rawInputDevice struct {
	usagePage  uint16
	usage      uint16
	flags      uint32
	hwndTarget uintptr
}

type rawInputDeviceList struct {
	hDevice uintptr
	dwType  uint32
}

type ridDeviceInfoHID struct {
	cbSize          uint32
	dwType          uint32
	dwVendorID      uint32
	dwProductID     uint32
	dwVersionNumber uint32
	usUsagePage     uint16
	usUsage         uint16
	_pad            [8]byte // pad union to sizeof(RID_DEVICE_INFO_KEYBOARD) = 24 -> total 32 bytes
}

type rawInputHeader struct {
	dwType  uint32
	dwSize  uint32
	hDevice uintptr
	wParam  uintptr
}

type rawHIDHeader struct {
	dwSizeHid uint32
	dwCount   uint32
}

// hidpCaps matches HIDP_CAPS (64 bytes).
type hidpCaps struct {
	usage                     uint16
	usagePage                 uint16
	inputReportByteLength     uint16
	outputReportByteLength    uint16
	featureReportByteLength   uint16
	reserved                  [17]uint16
	numberLinkCollectionNodes uint16
	numberInputButtonCaps     uint16
	numberInputValueCaps      uint16
	numberInputDataIndices    uint16
	numberOutputButtonCaps    uint16
	numberOutputValueCaps     uint16
	numberOutputDataIndices   uint16
	numberFeatureButtonCaps   uint16
	numberFeatureValueCaps    uint16
	numberFeatureDataIndices  uint16
}

// hidpValueCaps matches HIDP_VALUE_CAPS (72 bytes).
type hidpValueCaps struct {
	usagePage         uint16
	reportID          uint8
	isAlias           uint8
	bitField          uint16
	linkCollection    uint16
	linkUsage         uint16
	linkUsagePage     uint16
	isRange           uint8
	isStringRange     uint8
	isDesignatorRange uint8
	isAbsolute        uint8
	hasNull           uint8
	reserved          uint8
	bitSize           uint16
	reportCount       uint16
	reserved2         [5]uint16
	unitsExp          uint32
	units             uint32
	logicalMin        int32
	logicalMax        int32
	physicalMin       int32
	physicalMax       int32
	// Range / NotRange union (16 bytes): when isRange == 0, usage is stored at usageMin.
	usageMin      uint16
	usageMax      uint16
	stringMin     uint16
	stringMax     uint16
	designatorMin uint16
	designatorMax uint16
	dataIndexMin  uint16
	dataIndexMax  uint16
}

// hidpButtonCaps matches HIDP_BUTTON_CAPS (72 bytes).
type hidpButtonCaps struct {
	usagePage         uint16
	reportID          uint8
	isAlias           uint8
	bitField          uint16
	linkCollection    uint16
	linkUsage         uint16
	linkUsagePage     uint16
	isRange           uint8
	isStringRange     uint8
	isDesignatorRange uint8
	isAbsolute        uint8
	reserved          [10]uint32
	// Range / NotRange union (16 bytes): when isRange == 0, usage is stored at usageMin.
	usageMin      uint16
	usageMax      uint16
	stringMin     uint16
	stringMax     uint16
	designatorMin uint16
	designatorMax uint16
	dataIndexMin  uint16
	dataIndexMax  uint16
}

// Process-wide singletons so syscall.NewCallback is only ever allocated twice.
var (
	monoBase = time.Now()

	classRegOnce      sync.Once
	classRegErr       error
	messageClassName  *uint16
	wndProcCallback   uintptr
	mouseHookCallback uintptr

	windowReaders    sync.Map // map[uintptr]*Reader (hwnd -> *Reader)
	activeHookReader atomic.Pointer[Reader]
)

func monotonicNowNano() int64 {
	// Adding +1 ensures a valid timestamp is always strictly > 0.
	return int64(time.Since(monoBase)) + 1
}

func ensureWindowClass() error {
	classRegOnce.Do(func() {
		name, err := syscall.UTF16PtrFromString("DeziroCanvasPrecisionTouchpadMsgWnd")
		if err != nil {
			classRegErr = err
			return
		}
		messageClassName = name
		wndProcCallback = syscall.NewCallback(touchpadWndProc)
		mouseHookCallback = syscall.NewCallback(lowLevelMouseHookProc)

		hInstance, _, _ := procGetModuleHandleW.Call(0)
		wc := wndClassExW{
			cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
			lpfnWndProc:   wndProcCallback,
			hInstance:     hInstance,
			lpszClassName: messageClassName,
		}
		atom, _, regErr := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
		if atom == 0 {
			// ERROR_CLASS_ALREADY_EXISTS (1410) is safe to treat as success.
			if errno, ok := regErr.(syscall.Errno); !ok || errno != 1410 {
				classRegErr = fmt.Errorf("touchpad: RegisterClassExW failed: %w", regErr)
			}
		}
	})
	return classRegErr
}

// hidFingerSlot describes one HID link collection representing a single finger contact.
type hidFingerSlot struct {
	linkCollection uint16
	hasX           bool
	hasY           bool
	minX           int32
	maxX           int32
	minY           int32
	maxY           int32
	physWidthMM    float64
	physHeightMM   float64
	hasContactID   bool
	hasTipSwitch   bool
	hasConfidence  bool
}

// hidTouchpadDevice caches parsed HID descriptor capabilities for one touchpad handle.
type hidTouchpadDevice struct {
	hDevice             uintptr
	preparsed           []byte
	info                DeviceInfo
	reportID            uint8
	hasContactCount     bool
	contactCountLinkCol uint16
	slots               []hidFingerSlot

	// Hybrid/sequential continuation packet state (only accessed on message-loop thread).
	expectedContacts  int
	remainingContacts int
	frameDownIDs      map[uint32]struct{}
}

// Reader captures Windows Precision Touchpad HID Raw Input packets on a dedicated
// message-only window thread and optionally suppresses OS mouse-move emulation while
// a finger is actively touching the pad.
type Reader struct {
	lifecycleMu sync.Mutex
	running     bool
	hwnd        uintptr
	done        chan struct{}

	cfgMu          sync.RWMutex
	target         MappingTarget
	onSample       func(Sample)
	deviceInfo     DeviceInfo

	enabled        atomic.Bool
	suppressMouse  atomic.Bool
	preserveAspect atomic.Bool
	available      atomic.Bool
	contactDown    atomic.Bool
	lastHIDMono    atomic.Int64
	lastHIDWall    atomic.Int64

	// Message-loop thread-only fields (never accessed concurrently from other goroutines).
	hHook    uintptr
	rawBuf   []byte
	usageBuf []uint16
	devices  map[uintptr]*hidTouchpadDevice
}

// NewReader creates a Windows Precision Touchpad Raw Input reader and probes
// currently attached HID devices so Available() and DeviceInfo() are populated immediately.
func NewReader(cfg Config) *Reader {
	r := &Reader{
		target:   cfg.Target,
		onSample: cfg.OnSample,
	}
	r.enabled.Store(cfg.Enabled)
	r.suppressMouse.Store(cfg.SuppressMouseWhileContact)
	r.preserveAspect.Store(cfg.PreserveAspect)

	if info, ok := probePrecisionTouchpad(); ok {
		r.deviceInfo = info
		r.available.Store(true)
	}
	return r
}

// Start launches the dedicated OS-locked Raw Input message-loop goroutine.
// Calling Start on an already-running Reader is a safe no-op returning nil.
// On machines without a Precision Touchpad, Start still succeeds cleanly and
// waits passively (supporting hot-plug) while reporting Available() == false.
func (r *Reader) Start() error {
	r.lifecycleMu.Lock()
	defer r.lifecycleMu.Unlock()

	if r.running {
		return nil
	}

	if err := ensureWindowClass(); err != nil {
		return err
	}

	// Re-probe if a touchpad was plugged in after NewReader.
	if !r.available.Load() {
		if info, ok := probePrecisionTouchpad(); ok {
			r.setDeviceInfo(info)
		}
	}

	startCh := make(chan error, 1)
	doneCh := make(chan struct{})
	r.done = doneCh

	go r.runMessageLoop(startCh, doneCh)

	if err := <-startCh; err != nil {
		<-doneCh
		r.done = nil
		return err
	}

	r.running = true
	return nil
}

// Stop immediately disengages mouse suppression, unhooks WH_MOUSE_LL, unregisters
// Raw Input, destroys the hidden message-only window, and waits for the dedicated
// thread to exit cleanly. Calling Stop multiple times or before Start is safe.
func (r *Reader) Stop() {
	// Immediately disable & clear contact state so WH_MOUSE_LL fails open instantly.
	r.enabled.Store(false)
	r.contactDown.Store(false)

	r.lifecycleMu.Lock()
	defer r.lifecycleMu.Unlock()

	if !r.running {
		return
	}

	hwnd := r.hwnd
	done := r.done
	if hwnd != 0 {
		procPostMessageW.Call(hwnd, wmClose, 0, 0)
	}
	if done != nil {
		<-done
	}

	r.running = false
	r.hwnd = 0
	r.done = nil
}

// Close stops the reader and releases all Win32 resources (implements io.Closer).
func (r *Reader) Close() error {
	r.Stop()
	return nil
}

// SetEnabled enables or disables touchpad tablet mode.
// Disabling immediately clears contact suppression and uninstalls WH_MOUSE_LL.
func (r *Reader) SetEnabled(enabled bool) {
	r.enabled.Store(enabled)
	if !enabled {
		r.contactDown.Store(false)
	}
	r.notifySyncHook()
}

// IsEnabled reports whether touchpad tablet mode is currently enabled.
func (r *Reader) IsEnabled() bool {
	return r.enabled.Load()
}

// SetSuppressMouseWhileContact toggles safe WH_MOUSE_LL cursor suppression during touch contact.
func (r *Reader) SetSuppressMouseWhileContact(suppress bool) {
	r.suppressMouse.Store(suppress)
	r.notifySyncHook()
}

// SuppressMouseWhileContact reports whether mouse suppression during contact is enabled.
func (r *Reader) SuppressMouseWhileContact() bool {
	return r.suppressMouse.Load()
}

// SetTarget sets the active MappingTarget.
func (r *Reader) SetTarget(target MappingTarget) {
	r.cfgMu.Lock()
	r.target = target
	r.cfgMu.Unlock()
}

// Target returns the active MappingTarget.
func (r *Reader) Target() MappingTarget {
	r.cfgMu.RLock()
	defer r.cfgMu.RUnlock()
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

// SetOnSample updates the sample callback invoked when touchpad samples arrive while enabled.
func (r *Reader) SetOnSample(fn func(Sample)) {
	r.cfgMu.Lock()
	r.onSample = fn
	r.cfgMu.Unlock()
}

// Available reports whether a Windows Precision Touchpad HID device was detected.
func (r *Reader) Available() bool {
	return r.available.Load()
}

// DeviceInfo returns the detected Precision Touchpad hardware info.
func (r *Reader) DeviceInfo() DeviceInfo {
	r.cfgMu.RLock()
	defer r.cfgMu.RUnlock()
	return r.deviceInfo
}

// IsContactDown reports whether a finger is currently touching the Precision Touchpad
// (also automatically returns false if the last HID packet is stale beyond DefaultSuppressTimeout).
func (r *Reader) IsContactDown() bool {
	if !r.contactDown.Load() {
		return false
	}
	last := r.lastHIDMono.Load()
	if last <= 0 {
		return false
	}
	elapsed := monotonicNowNano() - last
	return elapsed >= 0 && elapsed < DefaultSuppressTimeout.Nanoseconds()
}

// LastHIDTime returns the timestamp of the most recent Precision Touchpad HID packet,
// or the zero time if no HID packet has been received yet.
func (r *Reader) LastHIDTime() time.Time {
	ns := r.lastHIDWall.Load()
	if ns <= 0 {
		return time.Time{}
	}
	return time.Unix(0, ns)
}

// Mapper returns a Mapper configured from the reader's current settings and DeviceInfo.
func (r *Reader) Mapper() Mapper {
	return NewMapper(r.Target(), r.PreserveAspect(), r.DeviceInfo())
}

func (r *Reader) setDeviceInfo(info DeviceInfo) {
	r.cfgMu.Lock()
	r.deviceInfo = info
	r.cfgMu.Unlock()
	r.available.Store(info.Available)
}

func (r *Reader) getOnSample() func(Sample) {
	r.cfgMu.RLock()
	fn := r.onSample
	r.cfgMu.RUnlock()
	return fn
}

func (r *Reader) shouldSuppressMouseNow() bool {
	return ShouldSuppressMouse(
		r.enabled.Load(),
		r.suppressMouse.Load(),
		r.contactDown.Load(),
		r.lastHIDMono.Load(),
		monotonicNowNano(),
		DefaultSuppressTimeout,
	)
}

func (r *Reader) notifySyncHook() {
	r.lifecycleMu.Lock()
	hwnd := r.hwnd
	running := r.running
	r.lifecycleMu.Unlock()
	if running && hwnd != 0 {
		procPostMessageW.Call(hwnd, wmSyncHook, 0, 0)
	}
}

func (r *Reader) runMessageLoop(startCh chan<- error, doneCh chan<- struct{}) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(doneCh)

	r.devices = make(map[uintptr]*hidTouchpadDevice, 4)
	r.usageBuf = make([]uint16, 16)

	hInstance, _, _ := procGetModuleHandleW.Call(0)
	hwnd, _, createErr := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(messageClassName)),
		0,
		0,
		0, 0, 0, 0,
		hwndMessage,
		0,
		hInstance,
		0,
	)
	if hwnd == 0 {
		startCh <- fmt.Errorf("touchpad: CreateWindowExW(HWND_MESSAGE) failed: %w", createErr)
		return
	}

	windowReaders.Store(hwnd, r)
	r.hwnd = hwnd

	defer func() {
		r.uninstallMouseHookOnThread()
		r.unregisterRawInput()
		windowReaders.Delete(hwnd)
		r.contactDown.Store(false)
		r.devices = nil
	}()

	rid := rawInputDevice{
		usagePage:  hidUsagePageDigitizer,
		usage:      hidUsageDigitizerTouchPad,
		flags:      ridevInputSink,
		hwndTarget: hwnd,
	}
	ok, _, regErr := procRegisterRawInputDevices.Call(
		uintptr(unsafe.Pointer(&rid)),
		1,
		unsafe.Sizeof(rid),
	)
	if ok == 0 {
		procDestroyWindow.Call(hwnd)
		startCh <- fmt.Errorf("touchpad: RegisterRawInputDevices failed: %w", regErr)
		return
	}

	r.syncMouseHookOnThread()
	startCh <- nil

	var m winMsg
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func (r *Reader) unregisterRawInput() {
	rid := rawInputDevice{
		usagePage:  hidUsagePageDigitizer,
		usage:      hidUsageDigitizerTouchPad,
		flags:      ridevRemove,
		hwndTarget: 0,
	}
	procRegisterRawInputDevices.Call(
		uintptr(unsafe.Pointer(&rid)),
		1,
		unsafe.Sizeof(rid),
	)
}

func (r *Reader) syncMouseHookOnThread() {
	wantHook := r.enabled.Load() && r.suppressMouse.Load()
	if wantHook {
		r.installMouseHookOnThread()
	} else {
		r.uninstallMouseHookOnThread()
	}
}

func (r *Reader) installMouseHookOnThread() {
	if r.hHook != 0 {
		activeHookReader.Store(r)
		return
	}
	hInstance, _, _ := procGetModuleHandleW.Call(0)
	hHook, _, _ := procSetWindowsHookExW.Call(
		whMouseLL,
		mouseHookCallback,
		hInstance,
		0,
	)
	if hHook != 0 {
		r.hHook = hHook
		activeHookReader.Store(r)
	}
}

func (r *Reader) uninstallMouseHookOnThread() {
	activeHookReader.CompareAndSwap(r, nil)
	if r.hHook != 0 {
		procUnhookWindowsHookEx.Call(r.hHook)
		r.hHook = 0
	}
}

func touchpadWndProc(hwnd uintptr, message uint32, wParam uintptr, lParam uintptr) uintptr {
	if v, ok := windowReaders.Load(hwnd); ok {
		r := v.(*Reader)
		switch message {
		case wmInput:
			r.handleWMInput(lParam)
			return 0
		case wmSyncHook:
			r.syncMouseHookOnThread()
			return 0
		case wmClose:
			r.uninstallMouseHookOnThread()
			procDestroyWindow.Call(hwnd)
			return 0
		case wmDestroy:
			r.uninstallMouseHookOnThread()
			procPostQuitMessage.Call(0)
			return 0
		}
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(message), wParam, lParam)
	return ret
}

func lowLevelMouseHookProc(nCode int32, wParam uintptr, lParam uintptr) uintptr {
	if nCode >= 0 && wParam == wmMouseMove {
		if r := activeHookReader.Load(); r != nil && r.shouldSuppressMouseNow() {
			return 1
		}
	}
	ret, _, _ := procCallNextHookEx.Call(0, uintptr(nCode), wParam, lParam)
	return ret
}

func (r *Reader) handleWMInput(hRawInput uintptr) {
	var size uint32
	hdrSize := uint32(unsafe.Sizeof(rawInputHeader{}))
	ret, _, _ := procGetRawInputData.Call(
		hRawInput,
		ridInput,
		0,
		uintptr(unsafe.Pointer(&size)),
		uintptr(hdrSize),
	)
	if int32(ret) < 0 || size < hdrSize+uint32(unsafe.Sizeof(rawHIDHeader{})) {
		return
	}

	if uint32(cap(r.rawBuf)) < size {
		r.rawBuf = make([]byte, size)
	} else {
		r.rawBuf = r.rawBuf[:size]
	}

	written, _, _ := procGetRawInputData.Call(
		hRawInput,
		ridInput,
		uintptr(unsafe.Pointer(&r.rawBuf[0])),
		uintptr(unsafe.Pointer(&size)),
		uintptr(hdrSize),
	)
	if int32(written) < 0 || uint32(written) < hdrSize+uint32(unsafe.Sizeof(rawHIDHeader{})) {
		return
	}

	hdr := (*rawInputHeader)(unsafe.Pointer(&r.rawBuf[0]))
	if hdr.dwType != rimTypeHID {
		return
	}

	hidOffset := int(hdrSize)
	hidHdr := (*rawHIDHeader)(unsafe.Pointer(&r.rawBuf[hidOffset]))
	if hidHdr.dwSizeHid == 0 || hidHdr.dwCount == 0 {
		return
	}

	dataStart := hidOffset + int(unsafe.Sizeof(rawHIDHeader{}))
	totalDataBytes := uint64(hidHdr.dwSizeHid) * uint64(hidHdr.dwCount)
	if uint64(dataStart)+totalDataBytes > uint64(written) {
		return
	}

	dev := r.getOrLoadDevice(hdr.hDevice)
	if dev == nil {
		return
	}

	now := time.Now()
	r.lastHIDMono.Store(monotonicNowNano())
	r.lastHIDWall.Store(now.UnixNano())

	for i := uint32(0); i < hidHdr.dwCount; i++ {
		off := dataStart + int(i*hidHdr.dwSizeHid)
		report := r.rawBuf[off : off+int(hidHdr.dwSizeHid)]
		r.parseHIDReport(dev, report, now)
	}
}

func (r *Reader) getOrLoadDevice(hDevice uintptr) *hidTouchpadDevice {
	if dev, ok := r.devices[hDevice]; ok {
		return dev
	}
	dev, err := loadHIDTouchpadDevice(hDevice)
	if err != nil || dev == nil {
		// Cache nil so we don't repeatedly query non-touchpad HID devices.
		r.devices[hDevice] = nil
		return nil
	}
	r.devices[hDevice] = dev
	r.setDeviceInfo(dev.info)
	return dev
}

func (r *Reader) parseHIDReport(dev *hidTouchpadDevice, report []byte, now time.Time) {
	if len(report) == 0 || len(dev.preparsed) == 0 || len(dev.slots) == 0 {
		return
	}
	if report[0] != dev.reportID {
		return
	}

	preparsedPtr := uintptr(unsafe.Pointer(&dev.preparsed[0]))
	reportPtr := uintptr(unsafe.Pointer(&report[0]))
	reportLen := uintptr(len(report))

	// Determine contact count, supporting both parallel multi-contact reports and
	// hybrid/sequential continuation reports (where continuation packets carry ContactCount == 0).
	if dev.hasContactCount {
		var cc uint32
		st, _, _ := procHidPGetUsageValue.Call(
			hidpInput,
			hidUsagePageDigitizer,
			uintptr(dev.contactCountLinkCol),
			hidUsageContactCount,
			uintptr(unsafe.Pointer(&cc)),
			preparsedPtr,
			reportPtr,
			reportLen,
		)
		if uint32(st) == hidpStatusSuccess {
			if cc > 0 {
				dev.expectedContacts = int(cc)
				dev.remainingContacts = int(cc)
				clear(dev.frameDownIDs)
			} else if dev.remainingContacts <= 0 {
				// Explicit 0-contact report with no continuation pending.
				dev.expectedContacts = 0
				dev.remainingContacts = 0
				clear(dev.frameDownIDs)
				r.contactDown.Store(false)
				return
			}
		}
	} else {
		dev.expectedContacts = len(dev.slots)
		dev.remainingContacts = len(dev.slots)
		clear(dev.frameDownIDs)
	}

	slotsToRead := dev.remainingContacts
	if slotsToRead > len(dev.slots) {
		slotsToRead = len(dev.slots)
	}
	if slotsToRead <= 0 {
		return
	}

	reportedCount := dev.expectedContacts
	if reportedCount <= 0 {
		reportedCount = slotsToRead
	}

	enabled := r.enabled.Load()
	onSample := r.getOnSample()

	for i := 0; i < slotsToRead; i++ {
		slot := &dev.slots[i]

		var rawX, rawY uint32
		stX, _, _ := procHidPGetUsageValue.Call(
			hidpInput,
			hidUsagePageGenericDesktop,
			uintptr(slot.linkCollection),
			hidUsageGenericX,
			uintptr(unsafe.Pointer(&rawX)),
			preparsedPtr,
			reportPtr,
			reportLen,
		)
		stY, _, _ := procHidPGetUsageValue.Call(
			hidpInput,
			hidUsagePageGenericDesktop,
			uintptr(slot.linkCollection),
			hidUsageGenericY,
			uintptr(unsafe.Pointer(&rawY)),
			preparsedPtr,
			reportPtr,
			reportLen,
		)
		if uint32(stX) != hidpStatusSuccess || uint32(stY) != hidpStatusSuccess {
			continue
		}

		contactID := uint32(i)
		if slot.hasContactID {
			var cid uint32
			stID, _, _ := procHidPGetUsageValue.Call(
				hidpInput,
				hidUsagePageDigitizer,
				uintptr(slot.linkCollection),
				hidUsageContactID,
				uintptr(unsafe.Pointer(&cid)),
				preparsedPtr,
				reportPtr,
				reportLen,
			)
			if uint32(stID) == hidpStatusSuccess {
				contactID = cid
			}
		}

		tipDown := true
		confidence := true
		if slot.hasTipSwitch || slot.hasConfidence {
			tipDown, confidence = r.querySlotButtons(preparsedPtr, reportPtr, reportLen, slot.linkCollection, slot.hasTipSwitch, slot.hasConfidence)
		}

		// Hardware palm rejection: if Confidence is present and 0 while TipSwitch is 1,
		// report as non-writing multi-contact so FilterSingleFinger rejects/cancels cleanly.
		sampleContact := tipDown
		sampleCount := reportedCount
		if slot.hasConfidence && tipDown && !confidence {
			sampleContact = false
			if sampleCount < 2 {
				sampleCount = 2
			}
		}

		if tipDown {
			dev.frameDownIDs[contactID] = struct{}{}
		}

		if enabled && onSample != nil {
			sample := Sample{
				NormX:        NormalizeCoord(int32(rawX), slot.minX, slot.maxX),
				NormY:        NormalizeCoord(int32(rawY), slot.minY, slot.maxY),
				Contact:      sampleContact,
				ContactID:    contactID,
				ContactCount: sampleCount,
				Timestamp:    now,
			}
			onSample(sample)
		}
	}

	dev.remainingContacts -= slotsToRead
	if dev.remainingContacts < 0 {
		dev.remainingContacts = 0
	}

	if len(dev.frameDownIDs) > 0 {
		r.contactDown.Store(true)
	} else if dev.remainingContacts == 0 {
		r.contactDown.Store(false)
	}
}

func (r *Reader) querySlotButtons(
	preparsedPtr, reportPtr, reportLen uintptr,
	linkCollection uint16,
	hasTipSwitch, hasConfidence bool,
) (tipDown bool, confidence bool) {
	usageLen := uint32(len(r.usageBuf))
	if usageLen == 0 {
		r.usageBuf = make([]uint16, 16)
		usageLen = 16
	}

	st, _, _ := procHidPGetUsages.Call(
		hidpInput,
		hidUsagePageDigitizer,
		uintptr(linkCollection),
		uintptr(unsafe.Pointer(&r.usageBuf[0])),
		uintptr(unsafe.Pointer(&usageLen)),
		preparsedPtr,
		reportPtr,
		reportLen,
	)
	if uint32(st) == hidpStatusBufferTooSmall && usageLen > 0 {
		r.usageBuf = make([]uint16, usageLen)
		st, _, _ = procHidPGetUsages.Call(
			hidpInput,
			hidUsagePageDigitizer,
			uintptr(linkCollection),
			uintptr(unsafe.Pointer(&r.usageBuf[0])),
			uintptr(unsafe.Pointer(&usageLen)),
			preparsedPtr,
			reportPtr,
			reportLen,
		)
	}
	if uint32(st) != hidpStatusSuccess {
		return !hasTipSwitch, !hasConfidence
	}

	for _, u := range r.usageBuf[:usageLen] {
		switch u {
		case hidUsageTipSwitch:
			tipDown = true
		case hidUsageConfidence:
			confidence = true
		}
	}
	if !hasTipSwitch {
		tipDown = true
	}
	if !hasConfidence {
		confidence = true
	}
	return tipDown, confidence
}

// probePrecisionTouchpad enumerates currently attached Raw Input HID devices to detect
// whether a Windows Precision Touchpad (UsagePage 0x0D, Usage 0x05) is present.
func probePrecisionTouchpad() (DeviceInfo, bool) {
	if err := procGetRawInputDeviceList.Find(); err != nil {
		return DeviceInfo{}, false
	}

	var count uint32
	elemSize := uint32(unsafe.Sizeof(rawInputDeviceList{}))
	ret, _, _ := procGetRawInputDeviceList.Call(
		0,
		uintptr(unsafe.Pointer(&count)),
		uintptr(elemSize),
	)
	if int32(ret) < 0 || count == 0 {
		return DeviceInfo{}, false
	}

	list := make([]rawInputDeviceList, count)
	ret, _, _ = procGetRawInputDeviceList.Call(
		uintptr(unsafe.Pointer(&list[0])),
		uintptr(unsafe.Pointer(&count)),
		uintptr(elemSize),
	)
	if int32(ret) < 0 {
		return DeviceInfo{}, false
	}

	for i := uint32(0); i < uint32(ret) && int(i) < len(list); i++ {
		if list[i].dwType != rimTypeHID {
			continue
		}
		var devInfo ridDeviceInfoHID
		devInfo.cbSize = uint32(unsafe.Sizeof(devInfo))
		infoSize := devInfo.cbSize
		r, _, _ := procGetRawInputDeviceInfoW.Call(
			list[i].hDevice,
			ridiDeviceInfo,
			uintptr(unsafe.Pointer(&devInfo)),
			uintptr(unsafe.Pointer(&infoSize)),
		)
		if int32(r) < 0 {
			continue
		}
		if devInfo.usUsagePage != hidUsagePageDigitizer || devInfo.usUsage != hidUsageDigitizerTouchPad {
			continue
		}
		if parsed, err := loadHIDTouchpadDevice(list[i].hDevice); err == nil && parsed != nil {
			return parsed.info, true
		}
		// Even if preparsed caps couldn't be read, a Precision Touchpad HID device exists.
		return DeviceInfo{
			Name:      readRawInputDeviceName(list[i].hDevice),
			Available: true,
		}, true
	}

	return DeviceInfo{}, false
}

func readRawInputDeviceName(hDevice uintptr) string {
	var charCount uint32
	ret, _, _ := procGetRawInputDeviceInfoW.Call(
		hDevice,
		ridiDeviceName,
		0,
		uintptr(unsafe.Pointer(&charCount)),
	)
	if int32(ret) < 0 || charCount == 0 {
		return ""
	}
	buf := make([]uint16, charCount)
	ret, _, _ = procGetRawInputDeviceInfoW.Call(
		hDevice,
		ridiDeviceName,
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&charCount)),
	)
	if int32(ret) <= 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

func loadHIDTouchpadDevice(hDevice uintptr) (*hidTouchpadDevice, error) {
	if err := procHidPGetCaps.Find(); err != nil {
		return nil, err
	}

	var preparsedSize uint32
	ret, _, _ := procGetRawInputDeviceInfoW.Call(
		hDevice,
		ridiPreparsedData,
		0,
		uintptr(unsafe.Pointer(&preparsedSize)),
	)
	if int32(ret) < 0 || preparsedSize == 0 {
		return nil, errors.New("touchpad: no preparsed HID data")
	}

	preparsed := make([]byte, preparsedSize)
	ret, _, _ = procGetRawInputDeviceInfoW.Call(
		hDevice,
		ridiPreparsedData,
		uintptr(unsafe.Pointer(&preparsed[0])),
		uintptr(unsafe.Pointer(&preparsedSize)),
	)
	if int32(ret) < 0 {
		return nil, errors.New("touchpad: GetRawInputDeviceInfoW(RIDI_PREPARSEDDATA) failed")
	}

	preparsedPtr := uintptr(unsafe.Pointer(&preparsed[0]))
	var caps hidpCaps
	st, _, _ := procHidPGetCaps.Call(preparsedPtr, uintptr(unsafe.Pointer(&caps)))
	if uint32(st) != hidpStatusSuccess {
		return nil, fmt.Errorf("touchpad: HidP_GetCaps failed: 0x%08x", uint32(st))
	}
	if caps.usagePage != hidUsagePageDigitizer || caps.usage != hidUsageDigitizerTouchPad {
		return nil, errors.New("touchpad: HID device is not a precision touchpad")
	}

	var valCaps []hidpValueCaps
	if caps.numberInputValueCaps > 0 {
		valCaps = make([]hidpValueCaps, caps.numberInputValueCaps)
		n := caps.numberInputValueCaps
		st, _, _ = procHidPGetValueCaps.Call(
			hidpInput,
			uintptr(unsafe.Pointer(&valCaps[0])),
			uintptr(unsafe.Pointer(&n)),
			preparsedPtr,
		)
		if uint32(st) == hidpStatusSuccess {
			valCaps = valCaps[:n]
		} else {
			valCaps = nil
		}
	}

	var btnCaps []hidpButtonCaps
	if caps.numberInputButtonCaps > 0 {
		btnCaps = make([]hidpButtonCaps, caps.numberInputButtonCaps)
		n := caps.numberInputButtonCaps
		st, _, _ = procHidPGetButtonCaps.Call(
			hidpInput,
			uintptr(unsafe.Pointer(&btnCaps[0])),
			uintptr(unsafe.Pointer(&n)),
			preparsedPtr,
		)
		if uint32(st) == hidpStatusSuccess {
			btnCaps = btnCaps[:n]
		} else {
			btnCaps = nil
		}
	}

	type reportParse struct {
		hasContactCount     bool
		contactCountLinkCol uint16
		slotsByLink         map[uint16]*hidFingerSlot
	}
	byReport := make(map[uint8]*reportParse)
	getReport := func(rid uint8) *reportParse {
		rp, ok := byReport[rid]
		if !ok {
			rp = &reportParse{slotsByLink: make(map[uint16]*hidFingerSlot)}
			byReport[rid] = rp
		}
		return rp
	}
	getSlot := func(rp *reportParse, lc uint16) *hidFingerSlot {
		s, ok := rp.slotsByLink[lc]
		if !ok {
			s = &hidFingerSlot{linkCollection: lc}
			rp.slotsByLink[lc] = s
		}
		return s
	}

	for i := range valCaps {
		vc := &valCaps[i]
		uMin := vc.usageMin
		uMax := vc.usageMin
		if vc.isRange != 0 && vc.usageMax >= vc.usageMin {
			uMax = vc.usageMax
		}
		rp := getReport(vc.reportID)
		for u := uMin; u <= uMax; u++ {
			switch {
			case vc.usagePage == hidUsagePageGenericDesktop && u == hidUsageGenericX:
				slot := getSlot(rp, vc.linkCollection)
				slot.hasX = true
				slot.minX = vc.logicalMin
				slot.maxX = vc.logicalMax
				if span := decodeHIDPhysicalSpanMM(vc.physicalMin, vc.physicalMax, vc.units, vc.unitsExp); span > 5 {
					slot.physWidthMM = span
				}
			case vc.usagePage == hidUsagePageGenericDesktop && u == hidUsageGenericY:
				slot := getSlot(rp, vc.linkCollection)
				slot.hasY = true
				slot.minY = vc.logicalMin
				slot.maxY = vc.logicalMax
				if span := decodeHIDPhysicalSpanMM(vc.physicalMin, vc.physicalMax, vc.units, vc.unitsExp); span > 5 {
					slot.physHeightMM = span
				}
			case vc.usagePage == hidUsagePageDigitizer && u == hidUsageContactID:
				slot := getSlot(rp, vc.linkCollection)
				slot.hasContactID = true
			case vc.usagePage == hidUsagePageDigitizer && u == hidUsageContactCount:
				rp.hasContactCount = true
				rp.contactCountLinkCol = vc.linkCollection
			}
			if u == 0xFFFF {
				break
			}
		}
	}

	for i := range btnCaps {
		bc := &btnCaps[i]
		if bc.usagePage != hidUsagePageDigitizer {
			continue
		}
		uMin := bc.usageMin
		uMax := bc.usageMin
		if bc.isRange != 0 && bc.usageMax >= bc.usageMin {
			uMax = bc.usageMax
		}
		rp := getReport(bc.reportID)
		slot := getSlot(rp, bc.linkCollection)
		if uMin <= hidUsageTipSwitch && hidUsageTipSwitch <= uMax {
			slot.hasTipSwitch = true
		}
		if uMin <= hidUsageConfidence && hidUsageConfidence <= uMax {
			slot.hasConfidence = true
		}
	}

	// Select the report ID that carries the richest set of finger X/Y link collections.
	var bestReportID uint8
	var bestReport *reportParse
	var bestSlots []hidFingerSlot
	for rid, rp := range byReport {
		var valid []hidFingerSlot
		for _, s := range rp.slotsByLink {
			if s.hasX && s.hasY && s.maxX > s.minX && s.maxY > s.minY {
				valid = append(valid, *s)
			}
		}
		if len(valid) == 0 {
			continue
		}
		sort.Slice(valid, func(i, j int) bool {
			return valid[i].linkCollection < valid[j].linkCollection
		})
		if bestReport == nil || len(valid) > len(bestSlots) ||
			(len(valid) == len(bestSlots) && rp.hasContactCount && !bestReport.hasContactCount) {
			bestReportID = rid
			bestReport = rp
			bestSlots = valid
		}
	}

	if bestReport == nil || len(bestSlots) == 0 {
		return nil, errors.New("touchpad: no valid X/Y finger link collections found")
	}

	primary := bestSlots[0]
	info := DeviceInfo{
		Name:           readRawInputDeviceName(hDevice),
		LogicalMinX:    primary.minX,
		LogicalMaxX:    primary.maxX,
		LogicalMinY:    primary.minY,
		LogicalMaxY:    primary.maxY,
		PhysicalWidth:  primary.physWidthMM,
		PhysicalHeight: primary.physHeightMM,
		Available:      true,
	}

	return &hidTouchpadDevice{
		hDevice:             hDevice,
		preparsed:           preparsed,
		info:                info,
		reportID:            bestReportID,
		hasContactCount:     bestReport.hasContactCount,
		contactCountLinkCol: bestReport.contactCountLinkCol,
		slots:               bestSlots,
		frameDownIDs:        make(map[uint32]struct{}, 8),
	}, nil
}
