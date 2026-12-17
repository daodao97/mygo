//go:build darwin && !ios

package darwin

import (
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/egoist/mygo/internal/platform"
)

// keychainTest is held by a test using the login Keychain while it runs:
// whether the Keychain may ask the user is the process's.
var keychainTest sync.Mutex

// testSecretService returns a service of the login Keychain for t alone,
// and deletes the items of its accounts when t ends. The Keychain may not
// ask the user anything meanwhile: t is skipped where it would have to,
// with the keychain locked, or without one, as in some headless sessions.
func testSecretService(t *testing.T, accounts ...string) string {
	t.Helper()
	load()
	k := keychain()
	if k.err != nil {
		t.Fatal(k.err)
	}
	keychainTest.Lock()
	t.Cleanup(keychainTest.Unlock)
	lib, err := purego.Dlopen("/System/Library/Frameworks/Security.framework/Security", purego.RTLD_GLOBAL|purego.RTLD_NOW)
	if err != nil {
		t.Fatal(err)
	}
	allow := mustDlsym(lib, "SecKeychainSetUserInteractionAllowed")
	var allowed uint8
	if r, _, _ := purego.SyscallN(mustDlsym(lib, "SecKeychainGetUserInteractionAllowed"), uintptr(unsafe.Pointer(&allowed))); osStatus(r) != 0 {
		t.Fatal(k.status("get user interaction allowed", osStatus(r)))
	}
	if r, _, _ := purego.SyscallN(allow, 0); osStatus(r) != 0 {
		t.Fatal(k.status("set user interaction allowed", osStatus(r)))
	}
	t.Cleanup(func() { purego.SyscallN(allow, uintptr(allowed)) })

	service := fmt.Sprintf("dev.mygo.test.%s.%d.%d", t.Name(), os.Getpid(), time.Now().UnixNano())
	var s int32
	withPool(func() { s = k.adder(service, "probe", nsData([]byte("x")))() })
	switch s {
	case 0:
	case -25308, -25307: // errSecInteractionNotAllowed, errSecNoDefaultKeychain
		t.Skipf("no login Keychain to use without asking: %v", k.status("add", s))
	default:
		t.Fatal(k.status("add", s))
	}
	accounts = append(accounts, "probe")
	t.Cleanup(func() {
		for _, a := range accounts {
			if err := (secrets{}).DeleteSecret(service, a); err != nil {
				t.Errorf("DeleteSecret(%q): %v", a, err)
			}
		}
	})
	return service
}

// TestSecretSetEmpty stores an empty secret over a stored one, and as a new
// one, in the login Keychain: Secret returns it empty, as on Linux and
// Windows, not the value it replaced.
func TestSecretSetEmpty(t *testing.T) {
	s := secrets{}
	service := testSecretService(t, "replaced", "new")

	for _, empty := range [][]byte{nil, {}} {
		if err := s.SetSecret(service, "replaced", []byte("old")); err != nil {
			t.Fatal(err)
		}
		if err := s.SetSecret(service, "replaced", empty); err != nil {
			t.Fatal(err)
		}
		if got, err := s.Secret(service, "replaced"); err != nil || len(got) != 0 {
			t.Fatalf("Secret after storing %#v over \"old\" = %q, %v; want empty", empty, got, err)
		}
	}

	if err := s.SetSecret(service, "new", nil); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Secret(service, "new"); err != nil || len(got) != 0 {
		t.Fatalf("Secret of a new empty secret = %q, %v; want empty", got, err)
	}
	if err := s.SetSecret(service, "new", []byte("again")); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Secret(service, "new"); err != nil || string(got) != "again" {
		t.Fatalf("Secret after replacing an empty secret = %q, %v; want \"again\"", got, err)
	}

	if err := s.DeleteSecret(service, "new"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Secret(service, "new"); !errors.Is(err, platform.ErrSecretNotFound) {
		t.Fatalf("Secret after DeleteSecret: %v, want ErrSecretNotFound", err)
	}
}

// TestSecretSetEmptyDuplicate stores an empty secret while the item is
// added again between the delete and the add, as by another thread or
// process: the empty secret replaces it, as another value would, and an
// item the delete never finds is an error, not a success that leaves it.
func TestSecretSetEmptyDuplicate(t *testing.T) {
	s := secrets{}
	service := testSecretService(t, "raced")
	k := keychain()

	var err error
	withPool(func() {
		add, raced := k.adder(service, "raced", nsData(nil)), false
		err = k.setEmpty(service, "raced", func() int32 {
			if !raced {
				raced = true
				if err := s.SetSecret(service, "raced", []byte("other")); err != nil {
					t.Error(err)
				}
			}
			return add()
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := s.Secret(service, "raced"); err != nil || len(got) != 0 {
		t.Fatalf("Secret after a Set raced the empty one = %q, %v; want empty", got, err)
	}

	withPool(func() {
		err = k.setEmpty(service, "hidden", func() int32 { return errSecDuplicateItem })
	})
	if err == nil {
		t.Fatal("setEmpty of an item the delete never finds succeeded")
	}
}
