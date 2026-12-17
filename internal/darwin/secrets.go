//go:build darwin && !ios

package darwin

import (
	"errors"
	"fmt"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/egoist/mygo/internal/platform"
)

// secrets keeps secrets as generic passwords of the login Keychain, the
// service and account as keytar does. It uses the file-based keychain:
// the data protection one needs a signed app with a keychain-access-groups
// entitlement (unsigned builds get errSecMissingEntitlement).
type secrets struct{}

const (
	errSecItemNotFound  = -25300
	errSecDuplicateItem = -25299
)

// The Security framework, loaded with the first secret.
var keychain = sync.OnceValue(func() *keychainAPI {
	lib, err := purego.Dlopen("/System/Library/Frameworks/Security.framework/Security", purego.RTLD_GLOBAL|purego.RTLD_NOW)
	if err != nil {
		return &keychainAPI{err: fmt.Errorf("cannot load the Security framework: %w", err)}
	}
	k := &keychainAPI{
		add:     mustDlsym(lib, "SecItemAdd"),
		copy:    mustDlsym(lib, "SecItemCopyMatching"),
		update:  mustDlsym(lib, "SecItemUpdate"),
		delete:  mustDlsym(lib, "SecItemDelete"),
		message: mustDlsym(lib, "SecCopyErrorMessageString"),
	}
	k.class = constString(lib, "kSecClass")
	k.genericPassword = constString(lib, "kSecClassGenericPassword")
	k.service = constString(lib, "kSecAttrService")
	k.account = constString(lib, "kSecAttrAccount")
	k.label = constString(lib, "kSecAttrLabel")
	k.valueData = constString(lib, "kSecValueData")
	k.returnData = constString(lib, "kSecReturnData")
	k.matchLimit = constString(lib, "kSecMatchLimit")
	k.matchLimitOne = constString(lib, "kSecMatchLimitOne")
	k.cfTrue = constString(libCF, "kCFBooleanTrue")
	return k
})

type keychainAPI struct {
	err                                error
	add, copy, update, delete, message uintptr
	class, genericPassword             id
	service, account, label            id
	valueData, returnData              id
	matchLimit, matchLimitOne, cfTrue  id
}

// query returns an autoreleased dictionary that finds the item of service
// and account.
func (k *keychainAPI) query(service, account string) id {
	q := send(class("NSMutableDictionary"), "dictionary")
	set := func(key, v id) { send(q, "setObject:forKey:", uintptr(v), uintptr(key)) }
	set(k.class, k.genericPassword)
	set(k.service, nsString(service))
	set(k.account, nsString(account))
	return q
}

// status converts an OSStatus into an error with the system's message.
func (k *keychainAPI) status(op string, s int32) error {
	switch s {
	case 0:
		return nil
	case errSecItemNotFound:
		return platform.ErrSecretNotFound
	}
	msg := ""
	if str, _, _ := purego.SyscallN(k.message, uintptr(s), 0); str != 0 {
		msg = goString(id(str))
		cfRelease(str)
	}
	if msg == "" {
		msg = "unknown error"
	}
	return fmt.Errorf("keychain: %s: %s (OSStatus %d)", op, msg, s)
}

func osStatus(r uintptr) int32 { return int32(uint32(r)) }

func (secrets) SetSecret(service, account string, secret []byte) (err error) {
	k := keychain()
	if k.err != nil {
		return k.err
	}
	withPool(func() {
		data := nsData(secret)
		add := k.adder(service, account, data)
		if len(secret) == 0 {
			err = k.setEmpty(service, account, add)
			return
		}
		update := send(class("NSMutableDictionary"), "dictionary")
		send(update, "setObject:forKey:", uintptr(data), uintptr(k.valueData))
		r, _, _ := purego.SyscallN(k.update, uintptr(k.query(service, account)), uintptr(update))
		if s := osStatus(r); s != errSecItemNotFound {
			err = k.status("update", s)
			return
		}
		if s := add(); s == errSecDuplicateItem {
			// Added by another thread or process since the update.
			r, _, _ = purego.SyscallN(k.update, uintptr(k.query(service, account)), uintptr(update))
			err = k.status("update", osStatus(r))
		} else {
			err = k.status("add", s)
		}
	})
	return err
}

// adder returns a function that adds the item of service and account with
// data, labeled with the service as keytar does, and returns the status.
func (k *keychainAPI) adder(service, account string, data id) func() int32 {
	return func() int32 {
		q := k.query(service, account)
		send(q, "setObject:forKey:", uintptr(data), uintptr(k.valueData))
		send(q, "setObject:forKey:", uintptr(nsString(service)), uintptr(k.label))
		r, _, _ := purego.SyscallN(k.add, uintptr(q), 0)
		return osStatus(r)
	}
}

// setEmpty stores an empty secret with add. The file-based keychain keeps
// an item's data when an update gives it none, and says it succeeded, so
// it replaces the item: deleted, from every keychain of the search list,
// then added again, to the default one. The new item is the app's alone,
// as one Set adds, with no attributes but its service, account and
// label: an app the old one let read it is asked again. A read between
// the delete and the add finds none, and if the add fails, the key is
// left without a secret.
func (k *keychainAPI) setEmpty(service, account string, add func() int32) error {
	for range 2 {
		r, _, _ := purego.SyscallN(k.delete, uintptr(k.query(service, account)))
		if s := osStatus(r); s != 0 && s != errSecItemNotFound {
			return k.status("delete", s)
		}
		if s := add(); s != errSecDuplicateItem {
			return k.status("add", s)
		}
		// Added by another thread or process since the delete, or kept
		// where the delete doesn't look: delete it again once, as the
		// update after a duplicate does for other values.
	}
	return k.status("add", errSecDuplicateItem)
}

func (secrets) Secret(service, account string) (secret []byte, err error) {
	k := keychain()
	if k.err != nil {
		return nil, k.err
	}
	withPool(func() {
		q := k.query(service, account)
		send(q, "setObject:forKey:", uintptr(k.cfTrue), uintptr(k.returnData))
		send(q, "setObject:forKey:", uintptr(k.matchLimitOne), uintptr(k.matchLimit))
		var data uintptr
		r, _, _ := purego.SyscallN(k.copy, uintptr(q), uintptr(unsafe.Pointer(&data)))
		if err = k.status("read", osStatus(r)); err != nil {
			return
		}
		if data == 0 {
			err = errors.New("keychain: read: no data")
			return
		}
		secret = goBytes(id(data))
		if secret == nil {
			secret = []byte{}
		}
		cfRelease(data)
	})
	return secret, err
}

func (secrets) DeleteSecret(service, account string) (err error) {
	k := keychain()
	if k.err != nil {
		return k.err
	}
	withPool(func() {
		r, _, _ := purego.SyscallN(k.delete, uintptr(k.query(service, account)))
		if err = k.status("delete", osStatus(r)); errors.Is(err, platform.ErrSecretNotFound) {
			err = nil
		}
	})
	return err
}
