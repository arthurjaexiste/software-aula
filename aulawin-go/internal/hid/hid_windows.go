//go:build windows

package hid

import (
	"errors"
	"fmt"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	ErrTimeout = errors.New("hid: read/write timeout")
	ErrClosed  = errors.New("hid: device closed")
)

const (
	digcfPresent         = 0x00000002
	digcfDeviceInterface = 0x00000010

	fileFlagOverlapped = 0x40000000
	fileShareRead      = 0x00000001
	fileShareWrite     = 0x00000002
	openExisting       = 3
	genericRead        = 0x80000000
	genericWrite       = 0x40000000

	waitObject0  = 0x00000000
	waitTimeout  = 0x00000102
	errIOPending = syscall.Errno(997)
	errNoMore    = syscall.Errno(259)
)

var (
	modSetupAPI = syscall.NewLazyDLL("setupapi.dll")
	modHID      = syscall.NewLazyDLL("hid.dll")
	modKernel32 = syscall.NewLazyDLL("kernel32.dll")

	procSetupDiGetClassDevsW             = modSetupAPI.NewProc("SetupDiGetClassDevsW")
	procSetupDiEnumDeviceInterfaces      = modSetupAPI.NewProc("SetupDiEnumDeviceInterfaces")
	procSetupDiGetDeviceInterfaceDetailW = modSetupAPI.NewProc("SetupDiGetDeviceInterfaceDetailW")
	procSetupDiDestroyDeviceInfoList     = modSetupAPI.NewProc("SetupDiDestroyDeviceInfoList")

	procHidDGetHidGuid            = modHID.NewProc("HidD_GetHidGuid")
	procHidDGetAttributes         = modHID.NewProc("HidD_GetAttributes")
	procHidDGetPreparsedData      = modHID.NewProc("HidD_GetPreparsedData")
	procHidDFreePreparsedData     = modHID.NewProc("HidD_FreePreparsedData")
	procHidPGetCaps               = modHID.NewProc("HidP_GetCaps")
	procHidDGetProductString      = modHID.NewProc("HidD_GetProductString")
	procHidDGetManufacturerString = modHID.NewProc("HidD_GetManufacturerString")
	procHidDSetNumInputBuffers    = modHID.NewProc("HidD_SetNumInputBuffers")

	procCreateFileW         = modKernel32.NewProc("CreateFileW")
	procCreateEventW        = modKernel32.NewProc("CreateEventW")
	procResetEvent          = modKernel32.NewProc("ResetEvent")
	procReadFile            = modKernel32.NewProc("ReadFile")
	procWriteFile           = modKernel32.NewProc("WriteFile")
	procGetOverlappedResult = modKernel32.NewProc("GetOverlappedResult")
	procCancelIoEx          = modKernel32.NewProc("CancelIoEx")
	procWaitForSingleObject = modKernel32.NewProc("WaitForSingleObject")
)

type guid struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

type spDeviceInterfaceData struct {
	cbSize             uint32
	interfaceClassGuid guid
	flags              uint32
	reserved           uintptr
}

type hiddAttributes struct {
	Size          uint32
	VendorID      uint16
	ProductID     uint16
	VersionNumber uint16
	_             uint16
}

type hidpCaps struct {
	Usage                     uint16
	UsagePage                 uint16
	InputReportByteLength     uint16
	OutputReportByteLength    uint16
	FeatureReportByteLength   uint16
	Reserved                  [17]uint16
	NumberLinkCollectionNodes uint16
	NumberInputButtonCaps     uint16
	NumberInputValueCaps      uint16
	NumberInputDataIndices    uint16
	NumberOutputButtonCaps    uint16
	NumberOutputValueCaps     uint16
	NumberOutputDataIndices   uint16
	NumberFeatureButtonCaps   uint16
	NumberFeatureValueCaps    uint16
	NumberFeatureDataIndices  uint16
}

type DeviceInfo struct {
	Path            string `json:"path"`
	VendorID        uint16 `json:"vendorId"`
	ProductID       uint16 `json:"productId"`
	VersionNumber   uint16 `json:"versionNumber"`
	UsagePage       uint16 `json:"usagePage"`
	Usage           uint16 `json:"usage"`
	InputReportLen  uint16 `json:"inputReportLen"`
	OutputReportLen uint16 `json:"outputReportLen"`
	Manufacturer    string `json:"manufacturer"`
	ProductString   string `json:"productString"`
}

type Device struct {
	Info   DeviceInfo
	handle syscall.Handle

	mu      sync.Mutex
	closed  bool
	readMu  sync.Mutex
	writeMu sync.Mutex
	readEv  syscall.Handle
	writeEv syscall.Handle
}

func Enumerate(vendorID, productID, usagePage, usage uint16) ([]DeviceInfo, error) {
	var hidGUID guid
	procHidDGetHidGuid.Call(uintptr(unsafe.Pointer(&hidGUID)))

	devInfoSet, _, err := procSetupDiGetClassDevsW.Call(
		uintptr(unsafe.Pointer(&hidGUID)),
		0,
		0,
		digcfPresent|digcfDeviceInterface,
	)
	if devInfoSet == 0 || devInfoSet == uintptr(syscall.InvalidHandle) {
		return nil, fmt.Errorf("SetupDiGetClassDevsW failed: %w", err)
	}
	defer procSetupDiDestroyDeviceInfoList.Call(devInfoSet)

	var results []DeviceInfo
	for idx := uint32(0); ; idx++ {
		var ifaceData spDeviceInterfaceData
		ifaceData.cbSize = uint32(unsafe.Sizeof(ifaceData))

		r1, _, callErr := procSetupDiEnumDeviceInterfaces.Call(
			devInfoSet,
			0,
			uintptr(unsafe.Pointer(&hidGUID)),
			uintptr(idx),
			uintptr(unsafe.Pointer(&ifaceData)),
		)
		if r1 == 0 {
			if callErr == errNoMore {
				break
			}
			break
		}

		var reqSize uint32
		procSetupDiGetDeviceInterfaceDetailW.Call(
			devInfoSet,
			uintptr(unsafe.Pointer(&ifaceData)),
			0,
			0,
			uintptr(unsafe.Pointer(&reqSize)),
			0,
		)
		if reqSize < 8 {
			continue
		}

		buf := make([]byte, reqSize)
		// On 64-bit Windows, sizeof(SP_DEVICE_INTERFACE_DETAIL_DATA_W) is 8.
		// On 32-bit Windows it is 6.
		detailHeaderSize := uint32(8)
		if unsafe.Sizeof(uintptr(0)) == 4 {
			detailHeaderSize = 6
		}
		*(*uint32)(unsafe.Pointer(&buf[0])) = detailHeaderSize

		r1, _, _ = procSetupDiGetDeviceInterfaceDetailW.Call(
			devInfoSet,
			uintptr(unsafe.Pointer(&ifaceData)),
			uintptr(unsafe.Pointer(&buf[0])),
			uintptr(reqSize),
			uintptr(unsafe.Pointer(&reqSize)),
			0,
		)
		if r1 == 0 {
			continue
		}

		// DevicePath starts at offset 4 as UTF-16LE null-terminated string.
		u16Slice := unsafe.Slice((*uint16)(unsafe.Pointer(&buf[4])), (len(buf)-4)/2)
		devPath := syscall.UTF16ToString(u16Slice)

		info, ok := queryDeviceInfo(devPath)
		if !ok {
			continue
		}
		if vendorID != 0 && info.VendorID != vendorID {
			continue
		}
		if productID != 0 && info.ProductID != productID {
			continue
		}
		if usagePage != 0 && info.UsagePage != usagePage {
			continue
		}
		if usage != 0 && info.Usage != usage {
			continue
		}
		results = append(results, info)
	}
	return results, nil
}

func queryDeviceInfo(path string) (DeviceInfo, bool) {
	pathPtr, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return DeviceInfo{}, false
	}
	// Access=0 allows querying attributes/caps even on exclusive HID devices.
	h, _, _ := procCreateFileW.Call(
		uintptr(unsafe.Pointer(pathPtr)),
		0,
		fileShareRead|fileShareWrite,
		0,
		openExisting,
		0,
		0,
	)
	if h == 0 || syscall.Handle(h) == syscall.InvalidHandle {
		return DeviceInfo{}, false
	}
	defer syscall.CloseHandle(syscall.Handle(h))

	var attrs hiddAttributes
	attrs.Size = uint32(unsafe.Sizeof(attrs))
	r1, _, _ := procHidDGetAttributes.Call(h, uintptr(unsafe.Pointer(&attrs)))
	if r1 == 0 {
		return DeviceInfo{}, false
	}

	var ppd uintptr
	r1, _, _ = procHidDGetPreparsedData.Call(h, uintptr(unsafe.Pointer(&ppd)))
	if r1 == 0 || ppd == 0 {
		return DeviceInfo{}, false
	}
	defer procHidDFreePreparsedData.Call(ppd)

	var caps hidpCaps
	status, _, _ := procHidPGetCaps.Call(ppd, uintptr(unsafe.Pointer(&caps)))
	// HIDP_STATUS_SUCCESS == 0x00110000
	if uint32(status) != 0x00110000 {
		return DeviceInfo{}, false
	}

	return DeviceInfo{
		Path:            path,
		VendorID:        attrs.VendorID,
		ProductID:       attrs.ProductID,
		VersionNumber:   attrs.VersionNumber,
		UsagePage:       caps.UsagePage,
		Usage:           caps.Usage,
		InputReportLen:  caps.InputReportByteLength,
		OutputReportLen: caps.OutputReportByteLength,
		Manufacturer:    getHIDString(procHidDGetManufacturerString, h),
		ProductString:   getHIDString(procHidDGetProductString, h),
	}, true
}

func getHIDString(proc *syscall.LazyProc, h uintptr) string {
	buf := make([]uint16, 128)
	r1, _, _ := proc.Call(h, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)*2))
	if r1 == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

func OpenPath(path string) (*Device, error) {
	info, ok := queryDeviceInfo(path)
	if !ok {
		return nil, fmt.Errorf("hid: failed to query device info for %s", path)
	}
	pathPtr, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, _, callErr := procCreateFileW.Call(
		uintptr(unsafe.Pointer(pathPtr)),
		genericRead|genericWrite,
		fileShareRead|fileShareWrite,
		0,
		openExisting,
		fileFlagOverlapped,
		0,
	)
	if h == 0 || syscall.Handle(h) == syscall.InvalidHandle {
		return nil, fmt.Errorf("hid: CreateFileW failed for %s: %w", path, callErr)
	}

	// Increase Windows HID ring buffer size so rapid multi-packet responses don't drop.
	procHidDSetNumInputBuffers.Call(h, 128)

	readEv, _, err1 := procCreateEventW.Call(0, 1, 0, 0)
	if readEv == 0 {
		syscall.CloseHandle(syscall.Handle(h))
		return nil, fmt.Errorf("hid: CreateEventW (read) failed: %w", err1)
	}
	writeEv, _, err2 := procCreateEventW.Call(0, 1, 0, 0)
	if writeEv == 0 {
		syscall.CloseHandle(syscall.Handle(readEv))
		syscall.CloseHandle(syscall.Handle(h))
		return nil, fmt.Errorf("hid: CreateEventW (write) failed: %w", err2)
	}

	return &Device{
		Info:    info,
		handle:  syscall.Handle(h),
		readEv:  syscall.Handle(readEv),
		writeEv: syscall.Handle(writeEv),
	}, nil
}

func (d *Device) Close() error {
	d.mu.Lock()
	if d.closed {
		d.mu.Unlock()
		return nil
	}
	d.closed = true
	h := d.handle
	re := d.readEv
	we := d.writeEv
	d.mu.Unlock()

	procCancelIoEx.Call(uintptr(h), 0)
	_ = syscall.CloseHandle(h)
	_ = syscall.CloseHandle(re)
	_ = syscall.CloseHandle(we)
	return nil
}

func (d *Device) WriteReport(reportID byte, payload []byte, timeout time.Duration) error {
	d.mu.Lock()
	if d.closed {
		d.mu.Unlock()
		return ErrClosed
	}
	h := d.handle
	ev := d.writeEv
	d.mu.Unlock()

	outLen := int(d.Info.OutputReportLen)
	if outLen <= 0 {
		outLen = 64
	}
	buf := make([]byte, outLen)
	buf[0] = reportID
	copy(buf[1:], payload)

	d.writeMu.Lock()
	defer d.writeMu.Unlock()

	procResetEvent.Call(uintptr(ev))
	var ov syscall.Overlapped
	ov.HEvent = ev

	var written uint32
	r1, _, callErr := procWriteFile.Call(
		uintptr(h),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(len(buf)),
		uintptr(unsafe.Pointer(&written)),
		uintptr(unsafe.Pointer(&ov)),
	)
	if r1 == 0 {
		if callErr != errIOPending {
			return fmt.Errorf("hid: WriteFile failed: %w", callErr)
		}
		ms := uint32(timeout / time.Millisecond)
		if ms == 0 {
			ms = 1000
		}
		wr, _, _ := procWaitForSingleObject.Call(uintptr(ev), uintptr(ms))
		if wr == waitTimeout {
			procCancelIoEx.Call(uintptr(h), uintptr(unsafe.Pointer(&ov)))
			var dummy uint32
			procGetOverlappedResult.Call(uintptr(h), uintptr(unsafe.Pointer(&ov)), uintptr(unsafe.Pointer(&dummy)), 1)
			return ErrTimeout
		}
		if wr != waitObject0 {
			return fmt.Errorf("hid: WaitForSingleObject write error: 0x%x", wr)
		}
		ok, _, ovErr := procGetOverlappedResult.Call(
			uintptr(h),
			uintptr(unsafe.Pointer(&ov)),
			uintptr(unsafe.Pointer(&written)),
			0,
		)
		if ok == 0 {
			return fmt.Errorf("hid: GetOverlappedResult write failed: %w", ovErr)
		}
	}
	return nil
}

func (d *Device) ReadReport(timeout time.Duration) (byte, []byte, error) {
	d.mu.Lock()
	if d.closed {
		d.mu.Unlock()
		return 0, nil, ErrClosed
	}
	h := d.handle
	ev := d.readEv
	d.mu.Unlock()

	inLen := int(d.Info.InputReportLen)
	if inLen <= 0 {
		inLen = 64
	}
	buf := make([]byte, inLen)

	d.readMu.Lock()
	defer d.readMu.Unlock()

	procResetEvent.Call(uintptr(ev))
	var ov syscall.Overlapped
	ov.HEvent = ev

	var nRead uint32
	r1, _, callErr := procReadFile.Call(
		uintptr(h),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(len(buf)),
		uintptr(unsafe.Pointer(&nRead)),
		uintptr(unsafe.Pointer(&ov)),
	)
	if r1 == 0 {
		if callErr != errIOPending {
			return 0, nil, fmt.Errorf("hid: ReadFile failed: %w", callErr)
		}
		ms := uint32(timeout / time.Millisecond)
		if ms == 0 {
			ms = 100
		}
		wr, _, _ := procWaitForSingleObject.Call(uintptr(ev), uintptr(ms))
		if wr == waitTimeout {
			procCancelIoEx.Call(uintptr(h), uintptr(unsafe.Pointer(&ov)))
			var dummy uint32
			procGetOverlappedResult.Call(uintptr(h), uintptr(unsafe.Pointer(&ov)), uintptr(unsafe.Pointer(&dummy)), 1)
			return 0, nil, ErrTimeout
		}
		if wr != waitObject0 {
			return 0, nil, fmt.Errorf("hid: WaitForSingleObject read error: 0x%x", wr)
		}
		ok, _, ovErr := procGetOverlappedResult.Call(
			uintptr(h),
			uintptr(unsafe.Pointer(&ov)),
			uintptr(unsafe.Pointer(&nRead)),
			0,
		)
		if ok == 0 {
			return 0, nil, fmt.Errorf("hid: GetOverlappedResult read failed: %w", ovErr)
		}
	}
	if nRead < 2 {
		return 0, nil, fmt.Errorf("hid: short read (%d bytes)", nRead)
	}
	return buf[0], buf[1:nRead], nil
}
