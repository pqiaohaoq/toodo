// Package cli is the command line of td: it reads the arguments, talks to
// the user and prints. The work itself is done by the td and view packages.
package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/spf13/pflag"
	"golang.org/x/term"

	"github.com/qiaohao/td/internal/td"
	"github.com/qiaohao/td/internal/view"
)

// Version is printed by `td version`.
const Version = "0.1.0"

type app struct {
	in       *bufio.Reader
	out, err io.Writer
	now      time.Time
	th       view.Theme
	width    int // terminal width, 0 when the output is not a terminal
	inTTY    bool
	outTTY   bool
	file     string // from -f
	color    string // auto, always, never
	yes      bool

	// fixedNow is set when TD_NOW pins the clock.
	fixedNow bool

	// UI starts the full-screen interface; set by main so that the ordinary
	// commands do not depend on it.
	ui UI
}

// UI starts the full-screen interface on a file. clock tells the time: the
// interface stays open for long, so it has to ask again.
type UI func(path string, clock func() time.Time, th view.Theme, order td.Order) error

// errQuiet ends a command with a failure exit code without printing more.
var errQuiet = errors.New("")

// errCancelled means the user backed out.
var errCancelled = errors.New("已取消")

// Run executes one td command and returns the exit code.
func Run(args []string, stdin io.Reader, stdout, stderr io.Writer, ui UI) int {
	a := &app{in: bufio.NewReader(stdin), out: stdout, err: stderr, now: time.Now(), ui: ui}
	if f, ok := stdin.(*os.File); ok {
		a.inTTY = term.IsTerminal(int(f.Fd()))
	}
	if f, ok := stdout.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		a.outTTY = true
		if w, _, err := term.GetSize(int(f.Fd())); err == nil {
			a.width = w
		}
	}
	err := a.run(args)
	switch {
	case err == nil:
		return 0
	case errors.Is(err, errQuiet):
		return 1
	case errors.Is(err, errCancelled):
		fmt.Fprintln(a.err, "已取消")
		return 1
	}
	fmt.Fprintln(a.err, a.paint(view.T("错误: ", view.Red))+err.Error())
	return 1
}

func (a *app) run(args []string) error {
	// Test hook and escape hatch: pretend it is another day.
	if s := os.Getenv("TD_NOW"); s != "" {
		m, err := td.ParseInput(s, time.Now())
		if err != nil {
			return fmt.Errorf("环境变量 TD_NOW 写法不对: %s", s)
		}
		a.now = m.T
		if !m.HasTime {
			a.now = m.T.Add(12 * time.Hour)
		}
		a.fixedNow = true
	}

	// Options in front of the command.
	global := pflag.NewFlagSet("td", pflag.ContinueOnError)
	global.SetInterspersed(false)
	global.SetOutput(io.Discard)
	global.StringVarP(&a.file, "file", "f", "", "")
	global.StringVar(&a.color, "color", "auto", "")
	help := global.BoolP("help", "h", false, "")
	version := global.BoolP("version", "V", false, "")
	rest, cmd := args, "ls"
	// An option the global set does not know belongs to ls: `td -t 工作`.
	if err := global.Parse(args); err == nil {
		rest = global.Args()
		if len(rest) > 0 {
			cmd, rest = rest[0], rest[1:]
		}
	}
	switch {
	case *help:
		cmd, rest = "help", nil
	case *version:
		cmd, rest = "version", nil
	}

	if err := a.dispatch(cmd, rest); !errors.Is(err, errHelp) {
		return err
	}
	return nil
}

func (a *app) dispatch(cmd string, rest []string) error {
	switch cmd {
	case "help":
		fmt.Fprint(a.out, helpText)
		return nil
	case "version":
		fmt.Fprintln(a.out, "td "+Version)
		return nil
	case "ls", "list":
		return a.cmdView(false, rest)
	case "gantt":
		return a.cmdView(true, rest)
	case "show":
		return a.cmdShow(rest)
	case "tags":
		return a.cmdTags(rest)
	case "check":
		return a.cmdCheck(rest)
	case "add":
		return a.cmdAdd(rest)
	case "edit":
		return a.cmdEdit(rest)
	case "done":
		return a.cmdStatus(td.Done, rest)
	case "doing":
		return a.cmdStatus(td.Doing, rest)
	case "todo":
		return a.cmdStatus(td.Todo, rest)
	case "rm", "del", "delete":
		return a.cmdRemove(rest)
	case "ui":
		return a.cmdUI(rest)
	}
	return fmt.Errorf("没有 %q 这个命令。可用的有: ls gantt show tags check add edit done doing todo rm ui（td help 看用法）", cmd)
}

func usageError(err error) error {
	msg := err.Error()
	switch {
	case strings.HasPrefix(msg, "unknown shorthand flag"), strings.HasPrefix(msg, "unknown flag"):
		msg = "不认识这个选项: " + msg[strings.LastIndex(msg, " ")+1:]
	case strings.HasPrefix(msg, "flag needs an argument"):
		msg = "这个选项后面要跟一个值: " + msg[strings.LastIndex(msg, " ")+1:]
	}
	return errors.New(msg + "（td help 看用法）")
}

// flags makes the option set of one command. The options that work
// everywhere are accepted after the command name too.
func (a *app) flags() *pflag.FlagSet {
	fs := pflag.NewFlagSet("td", pflag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVarP(&a.file, "file", "f", a.file, "")
	fs.StringVar(&a.color, "color", a.color, "")
	return fs
}

// parse reads the options of a command and then settles colour and theme.
func (a *app) parse(fs *pflag.FlagSet, args []string) ([]string, error) {
	help := fs.BoolP("help", "h", false, "")
	if err := fs.Parse(args); err != nil {
		return nil, usageError(err)
	}
	if *help {
		fmt.Fprint(a.out, helpText)
		return nil, errHelp
	}
	switch a.color {
	case "always":
		a.th.Color = true
	case "never":
		a.th.Color = false
	case "auto", "":
		a.th.Color = a.outTTY && os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb"
	default:
		return nil, fmt.Errorf("--color 只能是 auto、always 或 never，不是 %q", a.color)
	}
	a.th.Dark = true
	switch strings.ToLower(os.Getenv("TD_THEME")) {
	case "light":
		a.th.Dark = false
	case "dark":
	default:
		if a.th.Color && a.outTTY {
			a.th.Dark = lipgloss.HasDarkBackground()
		}
	}
	return fs.Args(), nil
}

// sortFlag adds --sort to a command that shows todos.
func sortFlag(fs *pflag.FlagSet) *string {
	return fs.StringP("sort", "S", "", "")
}

// order is how to sort: what --sort says, else what $TD_SORT says.
func order(fs *pflag.FlagSet, flag string) (td.Order, error) {
	if fs.Changed("sort") {
		return td.ParseOrder(flag)
	}
	env := os.Getenv("TD_SORT")
	o, err := td.ParseOrder(env)
	if err != nil {
		return nil, fmt.Errorf("环境变量 TD_SORT 写法不对: %w", err)
	}
	return o, nil
}

// errHelp is returned by parse after printing the help; the command stops
// without an error.
var errHelp = errors.New("help")

func (a *app) paint(l view.Line) string { return a.th.Render(l, "") }

func (a *app) println(lines ...string) {
	for _, l := range lines {
		fmt.Fprintln(a.out, l)
	}
}

func home() string {
	if h, err := os.UserHomeDir(); err == nil {
		return h
	}
	return "."
}

func tilde(path string) string {
	h := home()
	if h != "." && (path == h || strings.HasPrefix(path, h+string(filepath.Separator))) {
		return "~" + path[len(h):]
	}
	return path
}

// path finds the file to work on: -f, then $TD_FILE, then todo.td here, then
// todo.td at home. explicit says the user named it; found says it exists.
func (a *app) path() (path string, explicit bool) {
	if a.file != "" {
		return a.file, true
	}
	if f := os.Getenv("TD_FILE"); f != "" {
		return f, true
	}
	if _, err := os.Stat("todo.td"); err == nil {
		return "todo.td", false
	}
	return filepath.Join(home(), "todo.td"), false
}

// load reads the file. For commands that change it, a file with lines the
// parser cannot place is refused: rewriting it could lose them.
func (a *app) load(write bool) (*td.Doc, error) {
	path, explicit := a.path()
	doc, err := td.Load(path)
	if err != nil {
		return nil, err
	}
	if !doc.Exists && !write {
		if explicit {
			return nil, fmt.Errorf("文件不存在: %s（用 td add 添加第一条待办时会自动新建）", path)
		}
		return doc, nil
	}
	if bad := doc.SyntaxErrors(); len(bad) > 0 {
		if write {
			fmt.Fprintf(a.err, "%s%s 里有 %d 处看不懂的地方，为了不弄坏文件，现在不能修改：\n",
				a.paint(view.T("错误: ", view.Red)), tilde(path), len(bad))
			for _, is := range bad {
				fmt.Fprintf(a.err, "  第 %d 行  %s\n", is.Line, is.Msg)
			}
			fmt.Fprintln(a.err, "请先用编辑器改好这几行（td check 可以再检查一遍）。")
			return nil, errQuiet
		}
		fmt.Fprintf(a.err, "%s%s 里有 %d 处看不懂的地方，运行 td check 查看\n",
			a.paint(view.T("提醒: ", view.Yellow)), tilde(path), len(bad))
	}
	return doc, nil
}

// save writes the file and mentions it when the file is new.
func (a *app) save(doc *td.Doc) error {
	fresh := !doc.Exists
	if err := doc.Save(); err != nil {
		return err
	}
	if fresh {
		abs := doc.Path
		if p, err := filepath.Abs(abs); err == nil {
			abs = p
		}
		fmt.Fprintln(a.out, a.paint(view.T("新建了文件 "+tilde(abs), view.Dim)))
	}
	return nil
}

// find looks a todo up by number, with the error the user should read.
func find(doc *td.Doc, id string) (*td.Item, error) {
	if doc.Len() == 0 {
		return nil, errors.New("清单还是空的，先用 td add 添加待办")
	}
	return doc.Find(id)
}

const helpText = `td - 纯文本待办清单

用法: td [命令] [参数]        只敲 td 等于 td ls

看
  td ls [窗口] [-t 标签] [--sort 条件]     列表
  td gantt [窗口] [-t 标签] [--sort 条件]  甘特图
  td show <编号>                           一条待办的详情和描述
  td tags                                  标签索引
  td check                                 检查文件有没有违反规矩
  td ui [--sort 条件]                      全屏界面

改
  td add <标题> [-p 父编号] [-s 开始] [-d 截止] [-t 标签] [-e]
  td edit <编号> [-m 新标题] [-s 开始] [-d 截止] [-t 加标签] [-T 去标签] [-p 换父亲] [-e]
  td done|doing|todo <编号>... 改状态：完成 / 进行中 / 未开始
  td rm <编号>...              删除，连同子待办，先确认

窗口  today 今日 | week 本周 | month 本月 | 12-01..12-20 | 12-14.. | ..12-31
日期  2026-12-25 | 12-25 | today | tomorrow | +3d | +2w | 12-25T18:00
      -s - 或 -d - 表示清空；-p 0 表示挪到顶层
排序  --sort status,-due   先按状态，一样的再按截止；- 表示倒过来
      条件: status 状态 | start 开始 | due 截止 | progress 进度
      只在同一层里排，不改文件和编号；环境变量 TD_SORT 是默认值，--sort none 不排
文件  -f 文件 > 环境变量 TD_FILE > 当前目录 todo.td > ~/todo.td
其它  只敲 td add，或 td edit <编号> 不带选项，会一问一答
      -e 用 $EDITOR 写描述（Markdown）；-y 跳过确认
      --color auto|always|never
`
