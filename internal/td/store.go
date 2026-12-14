package td

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type fileStamp struct {
	mod  time.Time
	size int64
}

// Load reads a .td file. A file that does not exist yet gives an empty
// document that will be created on the first save.
func Load(path string) (*Doc, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		d := NewDoc()
		d.Path = path
		return d, nil
	}
	if err != nil {
		return nil, fmt.Errorf("读不了文件 %s: %w", path, err)
	}
	d := Parse(data)
	d.Path = path
	d.Exists = true
	if st, err := os.Stat(path); err == nil {
		d.stamp = fileStamp{st.ModTime(), st.Size()}
	}
	return d, nil
}

// Bytes is the document as file content: 4 spaces per level, full dates,
// hand-written blank lines kept where they were.
func (d *Doc) Bytes() []byte {
	nl := "\n"
	if d.CRLF {
		nl = "\r\n"
	}
	var b strings.Builder
	var walk func(it *Item, depth int)
	walk = func(it *Item, depth int) {
		for i := 0; i < it.BlankBefore; i++ {
			b.WriteString(nl)
		}
		ind := strings.Repeat("    ", depth)
		b.WriteString(ind + it.Status.Box() + " " + it.HeadText() + nl)
		for _, l := range it.Desc {
			if strings.TrimSpace(l) == "" {
				b.WriteString(nl)
			} else {
				b.WriteString(ind + "    " + l + nl)
			}
		}
		for _, c := range it.Children {
			walk(c, depth+1)
		}
	}
	for _, c := range d.Root.Children {
		walk(c, 0)
	}
	for i := 0; i < d.TrailingBlank; i++ {
		b.WriteString(nl)
	}
	return []byte(b.String())
}

// dump is a canonical picture of the content, used to compare two documents.
func (d *Doc) dump() string {
	var b strings.Builder
	var walk func(it *Item, depth int)
	walk = func(it *Item, depth int) {
		fmt.Fprintf(&b, "%d|%d|%d|%q|", depth, it.BlankBefore, it.Status, it.Title)
		if it.Start != nil {
			b.WriteString(it.Start.String())
		}
		b.WriteString("|")
		if it.Due != nil {
			b.WriteString(it.Due.String())
		}
		fmt.Fprintf(&b, "|%q|%q\n", it.Tags, it.Desc)
		for _, c := range it.Children {
			walk(c, depth+1)
		}
	}
	for _, c := range d.Root.Children {
		walk(c, 0)
	}
	fmt.Fprintf(&b, "trailing %d\n", d.TrailingBlank)
	return b.String()
}

// ErrChanged is returned by Save when the file was modified by someone else
// after it was loaded.
var ErrChanged = errors.New("文件在这期间被别的程序改过，为了不覆盖那些改动，这次没有保存")

// Save writes the document back. Before touching the file it makes sure that
// what it is about to write reads back as exactly the same todos; the write
// itself goes through a temporary file so a crash cannot leave half a file.
func (d *Doc) Save() error {
	if d.Path == "" {
		return errors.New("没有指定文件")
	}
	d.Normalize()
	data := d.Bytes()

	back := Parse(data)
	if len(back.SyntaxErrors()) > 0 || back.dump() != d.dump() {
		return fmt.Errorf("内部检查没通过：要写入的内容读回来和原样不一致。为了不弄坏文件，这次没有保存。\n" +
			"常见原因：标题的结尾像标签（#xx）或时间段，或者描述里有一行以 [ ] 开头")
	}

	path := d.Path
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	mode := fs.FileMode(0o644)
	st, err := os.Stat(path)
	switch {
	case err == nil:
		mode = st.Mode().Perm()
		if d.Exists && (!st.ModTime().Equal(d.stamp.mod) || st.Size() != d.stamp.size) {
			return ErrChanged
		}
		if !d.Exists {
			return fmt.Errorf("%s 刚刚被别的程序创建了，为了不覆盖它，这次没有保存", d.Path)
		}
	case errors.Is(err, fs.ErrNotExist):
		if d.Exists {
			return fmt.Errorf("%s 不见了（被删除或改名），这次没有保存", d.Path)
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
	default:
		return err
	}

	tmp, err := os.CreateTemp(filepath.Dir(path), ".td-*.tmp")
	if err != nil {
		return fmt.Errorf("写不了文件 %s: %w", d.Path, err)
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(data); err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(tmp.Name(), mode)
	}
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		return fmt.Errorf("写不了文件 %s: %w", d.Path, err)
	}
	d.Exists = true
	if st, err := os.Stat(path); err == nil {
		d.stamp = fileStamp{st.ModTime(), st.Size()}
	}
	return nil
}

// ChangedOnDisk reports whether the file differs from what was loaded.
func (d *Doc) ChangedOnDisk() bool {
	st, err := os.Stat(d.Path)
	if err != nil {
		return d.Exists
	}
	return !d.Exists || !st.ModTime().Equal(d.stamp.mod) || st.Size() != d.stamp.size
}
