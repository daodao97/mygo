//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import "github.com/egoist/mygo/internal/platform"

func (*Backend) Speech() platform.SpeechRecognizer { return platform.UnsupportedSpeech{} }
