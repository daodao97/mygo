package terminal

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// ShellPhase is the shell activity reported by OSC 133 markers.
type ShellPhase uint8

const (
	ShellUnknown ShellPhase = iota // no marker has reported activity yet
	ShellIdle                      // at a prompt or a command has finished
	ShellRunning                   // a command started and has not finished
)

// ShellStatus is the last reported shell activity and result. A running
// command leaves the previous result available. HasExitCode is false
// until the shell reports a result, and when a command ends without a
// valid code or the terminal resets.
type ShellStatus struct {
	Phase       ShellPhase
	ExitCode    int
	HasExitCode bool
}

// Ghostty's C API preserves prompts by default. zsh instead redraws the
// whole prompt on SIGWINCH; the final C leaves the initial screen unmarked.
const promptRedraw = "\x1b]133;A;redraw=1\a\x1b]133;C\a"

func zshEnvironment(env []string) ([]string, string, error) {
	dir, err := os.MkdirTemp("", "mygo-zsh-")
	if err != nil {
		return nil, "", err
	}
	if err := os.WriteFile(filepath.Join(dir, ".zshenv"), []byte(zshIntegration), 0o600); err != nil {
		os.RemoveAll(dir)
		return nil, "", err
	}
	clean := make([]string, 0, len(env)+1)
	var original string
	var hadOriginal bool
	for _, entry := range env {
		if value, ok := strings.CutPrefix(entry, "ZDOTDIR="); ok {
			original, hadOriginal = value, true
		} else if !strings.HasPrefix(entry, "MYGO_TERMINAL_ZDOTDIR=") {
			clean = append(clean, entry)
		}
	}
	if hadOriginal {
		clean = append(clean, "MYGO_TERMINAL_ZDOTDIR="+original)
	}
	return append(clean, "ZDOTDIR="+dir), dir, nil
}

// Restore ZDOTDIR before sourcing any user configuration. Install hooks at
// the first precmd, after startup files and prompt themes have loaded. P10k
// emits its own markers when asked, including asynchronous prompt updates.
//
// The working directory is reported as a percent-encoded file URL (OSC 7),
// as macOS's zsh does for Terminal: at each prompt, since a program can
// change it, and on chpwd, for "cd dir && command". A change in a subshell,
// a command substitution or redirected output reports nothing.
const zshIntegration = `if (( ${+MYGO_TERMINAL_ZDOTDIR} )); then
  export ZDOTDIR=$MYGO_TERMINAL_ZDOTDIR
  unset MYGO_TERMINAL_ZDOTDIR
else
  unset ZDOTDIR
fi
[[ ! -r ${ZDOTDIR-$HOME}/.zshenv ]] || source -- "${ZDOTDIR-$HOME}/.zshenv"
[[ -o interactive ]] || return

typeset -gi __p9k_force_term_shell_integration=1

_mygo_report_dir() {
  emulate -L zsh
  (( ZSH_SUBSHELL == 0 )) && [[ -t 1 ]] || return 0
  local url= ch hex LC_ALL= LC_CTYPE=C
  local -i i
  for (( i = 1; i <= ${#PWD}; i++ )); do
    ch=$PWD[i]
    if [[ $ch == [-/._~A-Za-z0-9] ]]; then
      url+=$ch
    else
      printf -v hex '%%%02X' "'$ch"
      url+=$hex
    fi
  done
  printf '\e]7;file://%s%s\a' "$HOST" "$url"
}
_mygo_mark_prompt() {
  local code=$?
  emulate -L zsh
  if ! zle; then
    # Without a code when no command ran: at the first prompt, and after
    # an empty or interrupted line.
    if (( _mygo_command_ran )); then
      printf '\e]133;D;%d\a' $code
    else
      printf '\e]133;D\a'
    fi
    _mygo_command_ran=0
  fi
  _mygo_report_dir
  [[ -o promptpercent ]] || return
  local start=$'%{\e]133;A;cl=line;redraw=1\a%}' input=$'%{\e]133;B\a%}'
  local continuation=$'%{\e]133;P;k=s\a%}'
  if [[ $PS1 != *$'\e]133;'* ]]; then
    PS1=$start${PS1//$'\n'/$'\n'$continuation}$input
  fi
  [[ $PS2 == *$'\e]133;'* ]] || PS2=$continuation$PS2$input
}
typeset -gi _mygo_command_ran=0
_mygo_command_start() {
  _mygo_command_ran=1
  printf '\e]133;C\a'
}
_mygo_install_marks() {
  emulate -L zsh
  autoload -Uz add-zsh-hook
  add-zsh-hook -d precmd _mygo_install_marks
  add-zsh-hook precmd _mygo_mark_prompt
  add-zsh-hook preexec _mygo_command_start
  add-zsh-hook chpwd _mygo_report_dir
  _mygo_mark_prompt
}
typeset -ga precmd_functions
precmd_functions+=(_mygo_install_marks)
`

// Track only OSC 133, across read boundaries. Other control strings are
// opaque and OSC payloads are bounded; a TUI's text must not mark a prompt.
type promptTracker struct {
	state     byte
	body      []byte
	length    int
	atPrompt  bool
	inCommand bool
	status    ShellStatus
}

// feed calls resume at the byte after a new prompt following a command.
// A resume that returns false leaves the command pending.
func (p *promptTracker) feed(data []byte, resume func(int) bool) {
	for i, b := range data {
		if b == 0x18 || b == 0x1a { // CAN / SUB
			p.state, p.length = 0, 0
			p.body = p.body[:0]
			continue
		}
		switch p.state {
		case 0:
			if b == 0x1b {
				p.state = 1
			}
		case 1:
			p.escape(b)
		case 2:
			p.length++
			switch b {
			case 7:
				p.finish(i+1, resume)
				p.state = 0
			case 0x1b:
				p.state = 3
			default:
				if p.length <= 64 {
					p.body = append(p.body, b)
				}
			}
		case 3:
			if b == '\\' {
				p.finish(i+1, resume)
				p.state = 0
			} else {
				p.escape(b) // ESC aborted the previous OSC.
			}
		case 4:
			if b == 0x1b {
				p.state = 5
			}
		case 5:
			if b == '\\' {
				p.state = 0
			} else if b != 0x1b {
				p.state = 4
			}
		}
	}
}

func (p *promptTracker) escape(b byte) {
	p.state = 0
	switch b {
	case ']':
		p.state, p.length, p.body = 2, 0, p.body[:0]
	case 'P', '_', '^', 'X': // DCS, APC, PM, SOS
		p.state = 4
	case 'c': // RIS
		p.atPrompt = false
		p.inCommand = false
		p.status = ShellStatus{}
	case 0x1b:
		p.state = 1
	}
}

func (p *promptTracker) finish(end int, resume func(int) bool) {
	mark, ok := strings.CutPrefix(string(p.body), "133;")
	if !ok || mark == "" || len(mark) > 1 && mark[1] != ';' {
		return
	}
	if p.length > 64 && mark[0] != 'C' && mark[0] != 'D' {
		return // fish's C holds the whole command line after the mark
	}
	switch mark[0] {
	case 'A', 'N':
		p.atPrompt = true
		if p.inCommand && (resume == nil || resume(end)) {
			p.inCommand = false
		}
		p.setPromptStatus()
	case 'B', 'I', 'P':
		p.atPrompt = true
		p.setPromptStatus()
	case 'C':
		p.atPrompt = false
		p.inCommand = true
		p.status.Phase = ShellRunning
	case 'D':
		p.atPrompt = false
		code, hasCode := strings.CutPrefix(mark, "D;")
		if !hasCode && p.status.Phase != ShellRunning {
			// An empty or interrupted line: the last command's result stays.
			p.status.Phase = ShellIdle
			return
		}
		p.status = ShellStatus{Phase: ShellIdle}
		code, _, _ = strings.Cut(code, ";") // options may follow
		if n, err := strconv.Atoi(code); err == nil {
			p.status.ExitCode, p.status.HasExitCode = n, true
		}
	}
}

func (p *promptTracker) setPromptStatus() {
	if p.status.Phase == ShellRunning {
		// This prompt ended a command whose result never arrived.
		p.status = ShellStatus{}
	}
	p.status.Phase = ShellIdle
}
