//go:build windows

package clipboard

import (
	"fmt"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

const cfUnicodeText = 13
const gmEMoveable = 0x0002

var (
	user32             = syscall.NewLazyDLL("user32.dll")
	kernel32           = syscall.NewLazyDLL("kernel32.dll")
	procOpenClipboard  = user32.NewProc("OpenClipboard")
	procCloseClipboard = user32.NewProc("CloseClipboard")
	procGetClipboard   = user32.NewProc("GetClipboardData")
	procSetClipboard   = user32.NewProc("SetClipboardData")
	procEmptyClipboard = user32.NewProc("EmptyClipboard")
	procIsFormatAvail  = user32.NewProc("IsClipboardFormatAvailable")
	procGlobalAlloc    = kernel32.NewProc("GlobalAlloc")
	procGlobalLock     = kernel32.NewProc("GlobalLock")
	procGlobalUnlock   = kernel32.NewProc("GlobalUnlock")
)

func ReadText() (string, error) {
	var result string
	if err := withClipboard(func() error {
		if available, _, _ := procIsFormatAvail.Call(uintptr(cfUnicodeText)); available == 0 {
			return nil
		}

		handle, _, err := procGetClipboard.Call(uintptr(cfUnicodeText))
		if handle == 0 {
			if err == syscall.Errno(0) {
				return nil
			}
			return fmt.Errorf("get clipboard data: %w", err)
		}

		ptr, _, err := procGlobalLock.Call(handle)
		if ptr == 0 {
			return fmt.Errorf("lock clipboard data: %w", err)
		}
		defer procGlobalUnlock.Call(handle)

		result = utf16PtrToString((*uint16)(unsafe.Pointer(ptr)))
		return nil
	}); err != nil {
		return "", err
	}
	return result, nil
}

func WriteText(text string) error {
	return withClipboard(func() error {
		if _, _, err := procEmptyClipboard.Call(); err != nil && err != syscall.Errno(0) {
			return fmt.Errorf("empty clipboard: %w", err)
		}

		utf16Text, err := syscall.UTF16FromString(text)
		if err != nil {
			return fmt.Errorf("encode clipboard text: %w", err)
		}

		sizeBytes := uintptr(len(utf16Text) * 2)
		handle, _, err := procGlobalAlloc.Call(uintptr(gmEMoveable), sizeBytes)
		if handle == 0 {
			return fmt.Errorf("allocate global memory: %w", err)
		}

		ptr, _, err := procGlobalLock.Call(handle)
		if ptr == 0 {
			return fmt.Errorf("lock global memory: %w", err)
		}

		target := unsafe.Slice((*uint16)(unsafe.Pointer(ptr)), len(utf16Text))
		copy(target, utf16Text)
		procGlobalUnlock.Call(handle)

		if result, _, err := procSetClipboard.Call(uintptr(cfUnicodeText), handle); result == 0 {
			return fmt.Errorf("set clipboard data: %w", err)
		}
		return nil
	})
}

func withClipboard(fn func() error) error {
	var lastErr error
	for range 10 {
		if opened, _, err := procOpenClipboard.Call(0); opened != 0 {
			defer procCloseClipboard.Call()
			return fn()
		} else if err != syscall.Errno(0) {
			lastErr = err
		}
		time.Sleep(20 * time.Millisecond)
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("clipboard is busy")
	}
	return lastErr
}

func utf16PtrToString(ptr *uint16) string {
	if ptr == nil {
		return ""
	}
	data := make([]uint16, 0, 256)
	for i := 0; ; i++ {
		r := *(*uint16)(unsafe.Pointer(uintptr(unsafe.Pointer(ptr)) + uintptr(i)*unsafe.Sizeof(*ptr)))
		if r == 0 {
			break
		}
		data = append(data, r)
	}
	return string(utf16.Decode(data))
}
