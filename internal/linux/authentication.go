//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import "github.com/egoist/mygo/internal/platform"

func (*Backend) Authenticator() platform.Authenticator { return platform.UnsupportedAuthenticator{} }
