// Package editor lets the user write the description of a todo in their own
// editor. The command line and the full-screen UI both use it.
package editor

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/qiaohao/td/internal/td"
)

// Session is one description being edited.
type Session struct {
	// Cmd runs the editor. The caller connects it to the terminal and runs
	// it, then hands the outcome to Finish.
	Cmd  *exec.Cmd
	name string // the editor, for messages
	file string
}

// Pick chooses the editor: $VISUAL, then $EDITOR, then the first of the usual
// ones that is installed.
func Pick() (string, error) {
	if e := strings.TrimSpace(os.Getenv("VISUAL")); e != "" {
		return e, nil
	}
	if e := strings.TrimSpace(os.Getenv("EDITOR")); e != "" {
		return e, nil
	}
	for _, name := range []string{"vi", "vim", "nvim", "nano"} {
		if _, err := exec.LookPath(name); err == nil {
			return name, nil
		}
	}
	return "", errors.New("不知道用哪个编辑器：请设置环境变量 EDITOR，例如 export EDITOR=vim")
}

// Start writes the current description to a temporary file and prepares the
// editor on it.
func Start(old []string) (*Session, error) {
	name, err := Pick()
	if err != nil {
		return nil, err
	}
	f, err := os.CreateTemp("", "td-*.md")
	if err != nil {
		return nil, err
	}
	text := ""
	if len(old) > 0 {
		text = strings.Join(old, "\n") + "\n"
	}
	_, err = f.WriteString(text)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(f.Name())
		return nil, err
	}
	// Through the shell, so that EDITOR="code -w" works.
	cmd := exec.Command("sh", "-c", name+` "$1"`, "sh", f.Name())
	return &Session{Cmd: cmd, name: name, file: f.Name()}, nil
}

// Finish reads what the user wrote, given how the editor ended, and removes
// the temporary file.
func (s *Session) Finish(runErr error) ([]string, error) {
	defer os.Remove(s.file)
	if runErr != nil {
		return nil, fmt.Errorf("编辑器 %s 没有正常结束（%v），描述没有改动。可以用环境变量 EDITOR 换一个编辑器", s.name, runErr)
	}
	data, err := os.ReadFile(s.file)
	if err != nil {
		return nil, err
	}
	return td.CleanDesc(string(data)), nil
}
