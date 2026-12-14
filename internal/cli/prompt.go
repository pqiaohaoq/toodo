package cli

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/qiaohao/td/internal/editor"
	"github.com/qiaohao/td/internal/td"
	"github.com/qiaohao/td/internal/view"
)

// ask prints a question and reads one line. Questions go to the error
// stream so that they never end up in a pipe. End of input means the user
// gave up.
func (a *app) ask(q string) (string, error) {
	fmt.Fprint(a.err, q)
	line, err := a.in.ReadString('\n')
	if err != nil && line == "" {
		fmt.Fprintln(a.err)
		return "", errCancelled
	}
	line = strings.TrimSpace(strings.TrimRight(line, "\r\n"))
	if !a.inTTY {
		// The answer came from a pipe: show it, so the dialogue reads the
		// same as when it is typed.
		fmt.Fprintln(a.err, line)
	}
	return line, nil
}

// askUntil repeats a question until the answer is accepted. When nobody is
// sitting at the keyboard a wrong answer ends the command instead.
func (a *app) askUntil(q string, accept func(answer string) error) error {
	for {
		ans, err := a.ask(q)
		if err != nil {
			return err
		}
		err = accept(ans)
		if err == nil {
			return nil
		}
		if !a.inTTY {
			return err
		}
		fmt.Fprintln(a.err, a.paintErr(view.T("  "+err.Error(), view.Red)))
	}
}

// confirm asks a yes/no question; anything but yes is no.
func (a *app) confirm(q string) (bool, error) {
	if a.yes {
		return true, nil
	}
	ans, err := a.ask(q + " [y/N] ")
	if errors.Is(err, errCancelled) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	switch strings.ToLower(ans) {
	case "y", "yes", "是", "好", "对":
		return true, nil
	}
	return false, nil
}

// paintErr colours text for the error stream, which is coloured only when
// the normal output is.
func (a *app) paintErr(l view.Line) string { return a.th.Render(l, "") }

// editDesc lets the user write a description in their editor and returns
// the cleaned lines.
func (a *app) editDesc(old []string) ([]string, error) {
	s, err := editor.Start(old)
	if err != nil {
		return nil, err
	}
	s.Cmd.Stdin, s.Cmd.Stdout, s.Cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return s.Finish(s.Cmd.Run())
}

// needIDs returns the todo numbers given on the command line, or asks for
// one when there are none.
func (a *app) needIDs(args []string, usage string) ([]string, error) {
	if len(args) > 0 {
		return args, nil
	}
	if !a.inTTY {
		return nil, errors.New("少了编号。用法: " + usage)
	}
	ans, err := a.ask("编号: ")
	if err != nil {
		return nil, err
	}
	ids := strings.Fields(ans)
	if len(ids) == 0 {
		return nil, errCancelled
	}
	return ids, nil
}

// short is a date for messages, "无" when there is none.
func (a *app) short(m *td.Moment) string {
	if m == nil {
		return "无"
	}
	return m.Short(a.now)
}
