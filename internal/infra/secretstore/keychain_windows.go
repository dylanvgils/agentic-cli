package secretstore

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	// credTypeGeneric is CRED_TYPE_GENERIC.
	credTypeGeneric = 1
	// credPersistLocalMachine is CRED_PERSIST_LOCAL_MACHINE: kept across logons, not roamed.
	credPersistLocalMachine = 2
)

var (
	advapi32   = windows.NewLazySystemDLL("advapi32.dll")
	credWrite  = advapi32.NewProc("CredWriteW")
	credRead   = advapi32.NewProc("CredReadW")
	credDelete = advapi32.NewProc("CredDeleteW")
	credFree   = advapi32.NewProc("CredFree")
)

// credential is the Win32 CREDENTIALW struct.
type credential struct {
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

// systemKeychain stores secrets in the Windows Credential Manager.
type systemKeychain struct{}

// SystemKeychain returns the OS keychain.
func SystemKeychain() Keychain {
	return systemKeychain{}
}

// Available reports true: Credential Manager ships with Windows.
func (systemKeychain) Available() bool {
	return true
}

// Set stores value under name.
func (systemKeychain) Set(name string, value []byte) error {
	target, err := windows.UTF16PtrFromString(targetName(name))
	if err != nil {
		return err
	}
	user, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return err
	}

	cred := credential{
		Type:               credTypeGeneric,
		TargetName:         target,
		CredentialBlobSize: uint32(len(value)),
		CredentialBlob:     &value[0],
		Persist:            credPersistLocalMachine,
		UserName:           user,
	}
	if ret, _, err := credWrite.Call(uintptr(unsafe.Pointer(&cred)), 0); ret == 0 {
		return fmt.Errorf("credential manager: %w", err)
	}
	return nil
}

// Get returns name's value.
func (systemKeychain) Get(name string) ([]byte, error) {
	target, err := windows.UTF16PtrFromString(targetName(name))
	if err != nil {
		return nil, err
	}

	var cred *credential
	if ret, _, err := credRead.Call(uintptr(unsafe.Pointer(target)), credTypeGeneric, 0, uintptr(unsafe.Pointer(&cred))); ret == 0 {
		return nil, fmt.Errorf("credential manager: %w", err)
	}
	defer func() { _, _, _ = credFree.Call(uintptr(unsafe.Pointer(cred))) }()

	blob := unsafe.Slice(cred.CredentialBlob, cred.CredentialBlobSize)
	return append([]byte(nil), blob...), nil
}

// Delete removes name's value.
func (systemKeychain) Delete(name string) error {
	target, err := windows.UTF16PtrFromString(targetName(name))
	if err != nil {
		return err
	}
	if ret, _, err := credDelete.Call(uintptr(unsafe.Pointer(target)), credTypeGeneric, 0); ret == 0 {
		return fmt.Errorf("credential manager: %w", err)
	}
	return nil
}

// targetName returns name's Credential Manager target.
func targetName(name string) string {
	return service + ":" + name
}
