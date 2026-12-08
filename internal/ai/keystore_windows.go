//go:build windows

package ai

import (
	"fmt"
	"os"
	"path/filepath"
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
	errNoSuchLogonSession   = windows.Errno(1312)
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

type windowsCredentialStore struct {
	configDir       string
	usedFileFallback bool
}

// NewCredentialStore returns the Windows Credential Manager-backed store, with a
// per-user config-file fallback for non-interactive S4U/SSH sessions where Windows
// returns ERROR_NO_SUCH_LOGON_SESSION (1312).
func NewCredentialStore(configDir string) CredentialStore {
	return &windowsCredentialStore{configDir: configDir}
}

func (s *windowsCredentialStore) BackendName() string {
	if s.usedFileFallback {
		return "windows_user_config_file_fallback"
	}
	return "windows_credential_manager"
}

func (s *windowsCredentialStore) fallbackPath() string {
	if strings.TrimSpace(s.configDir) == "" {
		return ""
	}
	return filepath.Join(s.configDir, "ai_credentials.key")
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
	if r != 0 {
		defer procCredFree.Call(uintptr(unsafe.Pointer(credPtr)))
		if credPtr != nil && credPtr.CredentialBlob != nil && credPtr.CredentialBlobSize > 0 {
			blob := unsafe.Slice(credPtr.CredentialBlob, credPtr.CredentialBlobSize)
			return strings.TrimSpace(string(blob)), nil
		}
		return "", nil
	}
	if callErr != windows.ERROR_NOT_FOUND && callErr != errNoSuchLogonSession {
		return "", fmt.Errorf("CredReadW: %w", callErr)
	}
	// Check fallback file (used in non-interactive SSH/S4U sessions)
	if fp := s.fallbackPath(); fp != "" {
		if raw, readErr := os.ReadFile(fp); readErr == nil {
			s.usedFileFallback = true
			return strings.TrimSpace(string(raw)), nil
		}
	}
	return "", nil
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
	if r != 0 {
		s.usedFileFallback = false
		if fp := s.fallbackPath(); fp != "" {
			_ = os.Remove(fp)
		}
		return nil
	}
	if callErr == errNoSuchLogonSession {
		if fp := s.fallbackPath(); fp != "" {
			if mkErr := os.MkdirAll(s.configDir, 0700); mkErr != nil {
				return mkErr
			}
			s.usedFileFallback = true
			return os.WriteFile(fp, raw, 0600)
		}
	}
	return fmt.Errorf("CredWriteW: %w", callErr)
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
	if r == 0 && callErr != windows.ERROR_NOT_FOUND && callErr != errNoSuchLogonSession {
		return fmt.Errorf("CredDeleteW: %w", callErr)
	}
	if fp := s.fallbackPath(); fp != "" {
		if rmErr := os.Remove(fp); rmErr != nil && !os.IsNotExist(rmErr) {
			return rmErr
		}
	}
	return nil
}
