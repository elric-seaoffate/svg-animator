//go:build windows

package ai

import (
	"fmt"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modAdvapi32    = windows.NewLazySystemDLL("advapi32.dll")
	procCredReadW  = modAdvapi32.NewProc("CredReadW")
	procCredWriteW = modAdvapi32.NewProc("CredWriteW")
	procCredDelete = modAdvapi32.NewProc("CredDeleteW")
	procCredFree   = modAdvapi32.NewProc("CredFree")
)

const (
	credTypeGeneric         = 1
	credPersistLocalMachine = 2
)

type winCredential struct {
	Flags              uint32
	Type               uint32
	TargetName         *uint16
	Comment            *uint16
	LastWritten        windows.Filetime
	CredentialBlobSize uint32
	CredentialBlob     *byte
	Persist            uint32
	AttributeCount     uint32
	Attributes         uintptr
	TargetAlias        *uint16
	UserName           *uint16
}

type windowsCredentialStore struct{}

// NewCredentialStore returns the Windows Credential Manager-backed store.
func NewCredentialStore(_ string) CredentialStore {
	return &windowsCredentialStore{}
}

func (s *windowsCredentialStore) BackendName() string {
	return "windows_credential_manager"
}

func (s *windowsCredentialStore) GetAPIKey() (string, error) {
	target, err := windows.UTF16PtrFromString(credentialTargetName)
	if err != nil {
		return "", err
	}
	var credPtr *winCredential
	r, _, callErr := procCredReadW.Call(
		uintptr(unsafe.Pointer(target)),
		uintptr(credTypeGeneric),
		0,
		uintptr(unsafe.Pointer(&credPtr)),
	)
	if r == 0 {
		// ERROR_NOT_FOUND (1168) simply means no key is stored yet
		if callErr == windows.ERROR_NOT_FOUND {
			return "", nil
		}
		return "", fmt.Errorf("CredReadW: %w", callErr)
	}
	defer procCredFree.Call(uintptr(unsafe.Pointer(credPtr)))
	if credPtr == nil || credPtr.CredentialBlob == nil || credPtr.CredentialBlobSize == 0 {
		return "", nil
	}
	blob := unsafe.Slice(credPtr.CredentialBlob, credPtr.CredentialBlobSize)
	return strings.TrimSpace(string(blob)), nil
}

func (s *windowsCredentialStore) SetAPIKey(key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return s.DeleteAPIKey()
	}
	target, err := windows.UTF16PtrFromString(credentialTargetName)
	if err != nil {
		return err
	}
	user, err := windows.UTF16PtrFromString("SVGAnimatorStudio")
	if err != nil {
		return err
	}
	raw := []byte(key)
	cred := winCredential{
		Type:               credTypeGeneric,
		TargetName:         target,
		CredentialBlobSize: uint32(len(raw)),
		CredentialBlob:     &raw[0],
		Persist:            credPersistLocalMachine,
		UserName:           user,
	}
	r, _, callErr := procCredWriteW.Call(uintptr(unsafe.Pointer(&cred)), 0)
	if r == 0 {
		return fmt.Errorf("CredWriteW: %w", callErr)
	}
	return nil
}

func (s *windowsCredentialStore) DeleteAPIKey() error {
	target, err := windows.UTF16PtrFromString(credentialTargetName)
	if err != nil {
		return err
	}
	r, _, callErr := procCredDelete.Call(
		uintptr(unsafe.Pointer(target)),
		uintptr(credTypeGeneric),
		0,
	)
	if r == 0 && callErr != windows.ERROR_NOT_FOUND {
		return fmt.Errorf("CredDeleteW: %w", callErr)
	}
	return nil
}
