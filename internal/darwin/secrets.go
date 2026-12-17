//go:build darwin && !ios

package darwin

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/egoist/mygo/internal/platform"
)

// secrets keeps secrets as generic passwords of the login Keychain, the
// service and account as keytar does. It uses the file-based keychain:
// the data protection one needs a signed app with a keychain-access-groups
// entitlement, which only a provisioning profile grants (unsigned and ad
// hoc signed builds get errSecMissingEntitlement, and macOS kills one
// signed ad hoc with the entitlement). Secrets of this device only, and
// those read with the user's presence, which the file-based keychain
// can't keep, go to the data protection keychain, and Set and Delete
// remove the key's item from the other keychain. Secret looks in the data
// protection keychain first, where the app can have one: any process of
// the user may add an item of the same service and account to the login
// keychain, which would otherwise be read in place of a secret of the
// user's presence, without asking them. Only apps of the keychain access
// group reach the data protection keychain's.
type secrets struct{}

const (
	errSecItemNotFound          = -25300
	errSecDuplicateItem         = -25299
	errSecUserCanceled          = -128
	errSecInteractionNotAllowed = -25308
	errSecMissingEntitlement    = -34018

	secAccessControlUserPresence       = 1 << 0
	secAccessControlBiometryCurrentSet = 1 << 3

	laPolicyBiometrics                = 1 // LAPolicyDeviceOwnerAuthenticationWithBiometrics
	laPolicyDeviceOwnerAuthentication = 2
)

// errNoDataProtection is what storing a secret the data protection
// keychain keeps fails with in an app without its entitlement.
var errNoDataProtection = platform.Unsupported("keychain: secrets of this device only and of the user's presence take the data protection keychain, " +
	"which needs the app signed with a keychain access group of its provisioning profile (macos.entitlements, macos.provisioningProfile); " +
	"unsigned and ad hoc signed builds, as with go run, can't use it (OSStatus -34018)")

// errUserCanceled is what read fails with as the user dismissed the
// system's prompt.
var errUserCanceled = errors.New("keychain: the user canceled")

// noDataProtection is set once the data protection keychain answered
// errSecMissingEntitlement: the process's entitlements don't change, so
// plain secrets stop asking it.
var noDataProtection atomic.Bool

// secretLocks are the locks of the keys calls are using: the calls of a
// key take turns, as a Set of a secret with options, or of an empty one,
// deletes its item before it adds the new one, and Get must not find the
// key between them.
var secretLocks struct {
	sync.Mutex
	m map[[2]string]*secretLock
}

type secretLock struct {
	sync.Mutex
	users int
}

// lockSecret waits for the calls of service and account before it, and
// returns what lets the next one go.
func lockSecret(service, account string) (unlock func()) {
	key := [2]string{service, account}
	secretLocks.Lock()
	l := secretLocks.m[key]
	if l == nil {
		if secretLocks.m == nil {
			secretLocks.m = map[[2]string]*secretLock{}
		}
		l = &secretLock{}
		secretLocks.m[key] = l
	}
	l.users++
	secretLocks.Unlock()
	l.Lock()
	return func() {
		l.Unlock()
		secretLocks.Lock()
		if l.users--; l.users == 0 {
			delete(secretLocks.m, key)
		}
		secretLocks.Unlock()
	}
}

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
	k.returnAttributes = constString(lib, "kSecReturnAttributes")
	k.matchLimit = constString(lib, "kSecMatchLimit")
	k.matchLimitOne = constString(lib, "kSecMatchLimitOne")
	k.cfTrue = constString(libCF, "kCFBooleanTrue")
	k.cfFalse = constString(libCF, "kCFBooleanFalse")
	k.dataProtection = constString(lib, "kSecUseDataProtectionKeychain")
	k.accessible = constString(lib, "kSecAttrAccessible")
	k.afterFirstUnlockThisDevice = constString(lib, "kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly")
	k.whenUnlockedThisDevice = constString(lib, "kSecAttrAccessibleWhenUnlockedThisDeviceOnly")
	k.accessControl = constString(lib, "kSecAttrAccessControl")
	k.authContext = constString(lib, "kSecUseAuthenticationContext")
	k.authUI = constString(lib, "kSecUseAuthenticationUI")
	k.authUIFail = constString(lib, "kSecUseAuthenticationUIFail")
	k.createAccessControl = mustDlsym(lib, "SecAccessControlCreateWithFlags")
	return k
})

// openLocalAuthentication loads LocalAuthentication, for LAContext, with
// the first prompt.
var openLocalAuthentication = sync.OnceValue(func() error {
	_, err := purego.Dlopen("/System/Library/Frameworks/LocalAuthentication.framework/LocalAuthentication", purego.RTLD_GLOBAL|purego.RTLD_NOW)
	return err
})

type keychainAPI struct {
	err                                                error
	add, copy, update, delete, message                 uintptr
	createAccessControl                                uintptr
	class, genericPassword                             id
	service, account, label                            id
	valueData, returnData, returnAttributes            id
	matchLimit, matchLimitOne, cfTrue, cfFalse         id
	dataProtection, accessible, accessControl          id
	afterFirstUnlockThisDevice, whenUnlockedThisDevice id
	authContext, authUI, authUIFail                    id
}

// query returns an autoreleased dictionary that finds the item of service
// and account in the login keychain alone. kSecUseDataProtectionKeychain
// is false, not left out: in an app with a keychain access group, a search,
// update or delete without it reaches the data protection keychain's item
// too, so a Set would delete the item it had just added there.
func (k *keychainAPI) query(service, account string) id {
	q := send(class("NSMutableDictionary"), "dictionary")
	set := func(key, v id) { send(q, "setObject:forKey:", uintptr(v), uintptr(key)) }
	set(k.class, k.genericPassword)
	set(k.service, nsString(service))
	set(k.account, nsString(account))
	set(k.dataProtection, k.cfFalse)
	return q
}

// protectedQuery returns an autoreleased dictionary that finds the item
// of service and account in the data protection keychain.
func (k *keychainAPI) protectedQuery(service, account string) id {
	q := k.query(service, account)
	send(q, "setObject:forKey:", uintptr(k.cfTrue), uintptr(k.dataProtection))
	return q
}

// status converts an OSStatus into an error with the system's message.
func (k *keychainAPI) status(op string, s int32) error {
	switch s {
	case 0:
		return nil
	case errSecItemNotFound:
		return platform.ErrSecretNotFound
	case errSecMissingEntitlement:
		noDataProtection.Store(true)
		return errNoDataProtection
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

func (secrets) SetSecret(service, account string, secret []byte, options platform.SecretOptions) (err error) {
	k := keychain()
	if k.err != nil {
		return k.err
	}
	defer lockSecret(service, account)()
	if options.ThisDeviceOnly || options.Presence != platform.SecretPresenceNone {
		return k.setProtected(service, account, secret, options)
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
	if err == nil {
		// The data protection keychain's item is read first: one left
		// there would be read in place of this one.
		err = k.deleteProtected(service, account)
	}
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
// it replaces the item: deleted, from every file-based keychain of the
// search list (the data protection keychain's item SetSecret deletes
// after), then added again, to the default one. The new item is the app's
// alone, as one Set adds, with no attributes but its service, account and
// label: an app the old one let read it is asked again. The key's lock,
// which the caller holds, keeps this process's calls of the key out
// between the delete and the add; another process's read finds none
// there, and if the add fails, the key is left without a secret.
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

// setProtected stores a secret in the data protection keychain, as a new
// item with its own accessibility or access control, and removes the
// login keychain's. What can fail before the add, the access control and
// whether the Mac can confirm the user, is checked before anything is
// deleted; once the new item is there, the Set stands, the login
// keychain's item removed if it can be, and hidden from Secret if not.
func (k *keychainAPI) setProtected(service, account string, secret []byte, options platform.SecretOptions) (err error) {
	if noDataProtection.Load() {
		return errNoDataProtection
	}
	if options.Presence != platform.SecretPresenceNone {
		if err := openLocalAuthentication(); err != nil {
			return fmt.Errorf("keychain: cannot load LocalAuthentication: %w", err)
		}
	}
	withPool(func() {
		add := k.protectedQuery(service, account)
		send(add, "setObject:forKey:", uintptr(nsData(secret)), uintptr(k.valueData))
		send(add, "setObject:forKey:", uintptr(nsString(service)), uintptr(k.label))
		if options.Presence == platform.SecretPresenceNone {
			send(add, "setObject:forKey:", uintptr(k.afterFirstUnlockThisDevice), uintptr(k.accessible))
		} else {
			flags, policy := uintptr(secAccessControlUserPresence), uintptr(laPolicyDeviceOwnerAuthentication)
			if options.Presence == platform.SecretPresenceBiometry {
				flags, policy = secAccessControlBiometryCurrentSet, laPolicyBiometrics
			}
			ctx := send(send(class("LAContext"), "alloc"), "init")
			var nsErr id
			can := sendBool(ctx, "canEvaluatePolicy:error:", policy, uintptr(unsafe.Pointer(&nsErr)))
			if !can {
				err = errors.New("keychain: this Mac can't confirm the user")
				if nsErr != 0 {
					err = fmt.Errorf("keychain: this Mac can't confirm the user: %s", goString(send(nsErr, "localizedDescription")))
				}
			}
			release(ctx)
			if err != nil {
				return
			}
			var cfErr uintptr
			ac, _, _ := purego.SyscallN(k.createAccessControl, 0, uintptr(k.whenUnlockedThisDevice), flags, uintptr(unsafe.Pointer(&cfErr)))
			if ac == 0 {
				err = errors.New("keychain: cannot create the access control")
				if cfErr != 0 {
					err = fmt.Errorf("keychain: cannot create the access control: %s", goString(send(id(cfErr), "localizedDescription")))
					cfRelease(cfErr)
				}
				return
			}
			send(add, "setObject:forKey:", ac, uintptr(k.accessControl))
			cfRelease(ac)
		}
		// A new item: an update would keep the item's access control, and
		// ask the user to change it. The keychain has one item of service
		// and account, so the one before goes first; what can make the add
		// fail was checked above.
		r, _, _ := purego.SyscallN(k.delete, uintptr(k.protectedQuery(service, account)))
		if s := osStatus(r); s != errSecItemNotFound {
			if err = k.status("delete", s); err != nil {
				return
			}
		}
		r, _, _ = purego.SyscallN(k.add, uintptr(add), 0)
		err = k.status("add", osStatus(r))
	})
	if err != nil {
		return err
	}
	// The login keychain's item, which the new one hides from Secret:
	// one that can't be deleted, as the user refused to let the app change
	// what another app stored, stays hidden. Taking the new item away
	// again would leave only that one, read without asking the user.
	withPool(func() {
		purego.SyscallN(k.delete, uintptr(k.query(service, account)))
	})
	return nil
}

// deleteProtected removes the item of the data protection keychain, if
// the app can have one.
func (k *keychainAPI) deleteProtected(service, account string) (err error) {
	if noDataProtection.Load() {
		return nil
	}
	withPool(func() {
		r, _, _ := purego.SyscallN(k.delete, uintptr(k.protectedQuery(service, account)))
		err = k.status("delete", osStatus(r))
		if errors.Is(err, platform.ErrSecretNotFound) || errors.Is(err, errNoDataProtection) {
			err = nil
		}
	})
	return err
}

// Secret holds the key's lock while the system asks the user: a Set of
// the key waits for their answer.
func (secrets) Secret(service, account, prompt string) (secret []byte, err error) {
	k := keychain()
	if k.err != nil {
		return nil, k.err
	}
	defer lockSecret(service, account)()
	// The data protection keychain's item, if any, before the login
	// keychain's, which any process of the user can add.
	protected, err := k.exists(service, account)
	if err != nil {
		return nil, err
	}
	if !protected {
		return k.read(k.query, service, account, "")
	}
	secret, err = k.read(k.protectedQuery, service, account, prompt)
	switch {
	case errors.Is(err, errUserCanceled):
		// The prompt of the item's presence, not the login keychain's.
		err = platform.ErrSecretCanceled
	case errors.Is(err, platform.ErrSecretNotFound):
		// There, but its data can't be had: its biometry changed.
		err = platform.ErrSecretInvalidated
	}
	return secret, err
}

// exists reports whether the data protection keychain has an item for
// service and account, reading its attributes, which may not ask the
// user: false where the app can't have one. Every plain read asks it
// first: kSecUseAuthenticationUIFail says what an LAContext that may not
// ask does, without one, which takes most of a millisecond to make.
func (k *keychainAPI) exists(service, account string) (ok bool, err error) {
	if noDataProtection.Load() {
		return false, nil
	}
	if k.authUIFail == 0 {
		if err := openLocalAuthentication(); err != nil {
			return false, fmt.Errorf("keychain: cannot load LocalAuthentication: %w", err)
		}
	}
	withPool(func() {
		q := k.protectedQuery(service, account)
		if k.authUIFail != 0 {
			send(q, "setObject:forKey:", uintptr(k.authUIFail), uintptr(k.authUI))
		} else {
			ctx := send(send(class("LAContext"), "alloc"), "init")
			send(ctx, "setInteractionNotAllowed:", 1)
			send(q, "setObject:forKey:", uintptr(ctx), uintptr(k.authContext))
			release(ctx)
		}
		send(q, "setObject:forKey:", uintptr(k.cfTrue), uintptr(k.returnAttributes))
		var out uintptr
		r, _, _ := purego.SyscallN(k.copy, uintptr(q), uintptr(unsafe.Pointer(&out)))
		if out != 0 {
			cfRelease(out)
		}
		s := osStatus(r)
		if s == errSecInteractionNotAllowed {
			// There, though it takes the user (or an unlocked Mac) to read:
			// read says what.
			ok = true
			return
		}
		err = k.status("look up", s)
		ok = err == nil
		if errors.Is(err, platform.ErrSecretNotFound) || errors.Is(err, errNoDataProtection) {
			err = nil
		}
	})
	return ok, err
}

// read reads the item query finds, showing prompt in the system's prompt
// when the item asks for the user's presence.
func (k *keychainAPI) read(query func(service, account string) id, service, account, prompt string) (secret []byte, err error) {
	if prompt != "" {
		if err := openLocalAuthentication(); err != nil {
			return nil, fmt.Errorf("keychain: cannot load LocalAuthentication: %w", err)
		}
	}
	withPool(func() {
		q := query(service, account)
		if prompt != "" {
			ctx := send(send(class("LAContext"), "alloc"), "init")
			send(ctx, "setLocalizedReason:", uintptr(nsString(prompt)))
			send(q, "setObject:forKey:", uintptr(ctx), uintptr(k.authContext))
			release(ctx)
		}
		send(q, "setObject:forKey:", uintptr(k.cfTrue), uintptr(k.returnData))
		send(q, "setObject:forKey:", uintptr(k.matchLimitOne), uintptr(k.matchLimit))
		var data uintptr
		r, _, _ := purego.SyscallN(k.copy, uintptr(q), uintptr(unsafe.Pointer(&data)))
		if osStatus(r) == errSecUserCanceled {
			err = errUserCanceled
			return
		}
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
	defer lockSecret(service, account)()
	withPool(func() {
		r, _, _ := purego.SyscallN(k.delete, uintptr(k.query(service, account)))
		if err = k.status("delete", osStatus(r)); errors.Is(err, platform.ErrSecretNotFound) {
			err = nil
		}
	})
	if err != nil {
		return err
	}
	return k.deleteProtected(service, account)
}
