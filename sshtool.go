package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
)

// sshTool is the whole tool: its store, the connections and what the panels
// show.
type sshTool struct {
	mu           sync.Mutex
	notify       func()
	refreshHosts func()

	store *appStore
	tree  groupTree

	conn *sshConn

	// the editor of a connection, and the dialog of a group
	editing   bool
	saving    bool
	saveError string
	editHost  sshHost
	groupOpen bool
	groupName string
	renameID  int64

	// what the panels show
	sel     int64 // the connection chosen
	menuFor int64 // the connection whose menu is open
	query   string
	status  string
	err     bool

	// the terminal
	input     string
	cancel    context.CancelFunc
	prompt    *hostPrompt
	listID    uint64
	lastDir   string
	follow    bool
	wantFocus bool

	// what the page shows over the panes
	connecting bool
	fileMenu   string // the file whose menu is open
	menuDir    bool
	renaming   bool
	renameName string
	renameFrom string
	deleting   bool
	delFile    string

	// a transfer in flight
	xfer       bool
	xferCancel bool
	xferDone   int
	xferTotal  int
	xferName   string
	xferKind   int // 0 upload, 1 download, 2 delete

	// the file browser
	home    string
	cwd     string
	hist    []string
	histAt  int
	files   []sshFile
	fileErr string
}

type sshFile struct {
	Name  string
	Size  int64
	Dir   bool
	Mode  string
	Mtime time.Time
}

// newSSHTool makes the tool, its database opened by openStore.
func newSSHTool() *sshTool {
	return &sshTool{status: T("SSH Not Connected"), histAt: -1, follow: true}
}

func (t *sshTool) reload() {
	if t.store == nil {
		return
	}
	t.tree = t.store.tree()
}

// ---- Files

// goDir moves the file browser to dir, as a cd does, keeping where it was
// for the arrows that go back and forth.
func (t *sshTool) goDir(dir string) {
	if dir == "" {
		dir = "/"
	}
	if t.histAt >= 0 && t.histAt < len(t.hist) && t.hist[t.histAt] == dir {
		t.refreshFiles(dir)
		return
	}
	if t.histAt+1 < len(t.hist) {
		t.hist = t.hist[:t.histAt+1]
	}
	t.hist = append(t.hist, dir)
	t.histAt = len(t.hist) - 1
	t.refreshFiles(dir)
}

// goBack and goForward walk the directories visited.
func (t *sshTool) goBack() {
	if t.histAt > 0 {
		t.histAt--
		t.refreshFiles(t.hist[t.histAt])
	}
}

func (t *sshTool) goForward() {
	if t.histAt >= 0 && t.histAt < len(t.hist)-1 {
		t.histAt++
		t.refreshFiles(t.hist[t.histAt])
	}
}

func (t *sshTool) canBack() bool    { return t.histAt > 0 }
func (t *sshTool) canForward() bool { return t.histAt >= 0 && t.histAt < len(t.hist)-1 }

// refreshFiles lists a directory of the server.
func (t *sshTool) refreshFiles(dir string) {
	c := t.connection()
	if c == nil {
		return
	}
	if c.sftp == nil {
		t.setFileErr(T("SSH No SFTP"))
		return
	}
	if dir == "" {
		dir = "/"
	}
	t.mu.Lock()
	t.listID++
	id := t.listID
	t.mu.Unlock()
	go func() {
		entries, err := c.sftp.ReadDir(dir)
		if err != nil {
			t.mu.Lock()
			if t.conn == c && t.listID == id {
				t.fileErr = T("SSH Read Failed") + err.Error()
			}
			t.mu.Unlock()
			t.wake()
			return
		}
		files := make([]sshFile, 0, len(entries))
		for _, e := range entries {
			if !validRemoteName(e.Name()) {
				continue
			}
			files = append(files, sshFile{
				Name:  e.Name(),
				Size:  e.Size(),
				Dir:   e.IsDir(),
				Mode:  e.Mode().String(),
				Mtime: e.ModTime(),
			})
		}
		sort.SliceStable(files, func(i, j int) bool {
			if files[i].Dir != files[j].Dir {
				return files[i].Dir
			}
			return strings.ToLower(files[i].Name) < strings.ToLower(files[j].Name)
		})
		t.mu.Lock()
		if t.conn != c || t.listID != id {
			t.mu.Unlock()
			return
		}
		t.cwd, t.files, t.fileErr = dir, files, ""
		t.mu.Unlock()
		if t.notify != nil {
			t.notify()
		}
	}()
}

func (t *sshTool) setFileErr(s string) {
	t.mu.Lock()
	t.fileErr = s
	t.mu.Unlock()
	if t.notify != nil {
		t.notify()
	}
}

// enterFile opens a directory, or a file's directory.
func (t *sshTool) enterFile(f sshFile) {
	if f.Dir {
		t.goDir(path.Join(t.directory(), f.Name))
	}
}

func (t *sshTool) upDir() {
	if t.directory() == "" || t.directory() == "/" {
		return
	}
	t.goDir(path.Dir(t.directory()))
}

// renameFile renames a file of the server.
func (t *sshTool) renameFile(from, to string) {
	c := t.connection()
	if c == nil || c.sftp == nil || to == "" || to == "." || to == ".." || to != path.Base(to) || to == path.Base(from) {
		return
	}
	if err := c.sftp.Rename(from, path.Join(path.Dir(from), to)); err != nil {
		t.setStatus(T("SSH Rename Failed")+err.Error(), true)
		return
	}
	t.setStatus(T("SSH Renamed")+to, false)
	t.refreshFiles(t.directory())
}

// removeFile deletes a file or a whole directory of the server, showing
// how far it is.
func (t *sshTool) removeFile(remote string, isDir bool) {
	c := t.connection()
	if c == nil || c.sftp == nil {
		return
	}
	go func() {
		var paths []string
		var dirs []string
		if isDir {
			walkErr := walkRemote(c, remote, func(p string, fi os.FileInfo) error {
				if fi.IsDir() {
					dirs = append(dirs, p)
				} else {
					paths = append(paths, p)
				}
				return nil
			})
			if walkErr != nil {
				t.setStatus(walkErr.Error(), true)
				return
			}
		} else {
			paths = []string{remote}
		}
		t.startXfer(len(paths)+len(dirs), 2)
		fail := 0
		for _, p := range paths {
			if t.xferCancelled() {
				break
			}
			if err := c.sftp.Remove(p); err != nil {
				fail++
			}
			t.stepXfer(path.Base(p))
		}
		// the directories go after what they hold
		for i := len(dirs) - 1; i >= 0; i-- {
			if t.xferCancelled() {
				break
			}
			if err := c.sftp.RemoveDirectory(dirs[i]); err != nil {
				fail++
			}
			t.stepXfer(path.Base(dirs[i]))
		}
		cancelled := t.xferCancelled()
		t.endXfer()
		switch {
		case cancelled:
			t.setStatus(T("SSH Delete Canceled"), false)
		case fail > 0:
			t.setStatus(Tf("SSH Delete Partial", fail), true)
		default:
			t.setStatus(T("SSH Deleted")+path.Base(remote), false)
		}
		t.refreshFiles(t.directory())
	}()
}

// pickDownload asks where to save a file or directory of the server.
func (t *sshTool) pickDownload(f sshFile) {
	if c := t.connection(); c == nil || c.sftp == nil {
		return
	}
	dirs, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Title:     "Download to",
		Directory: true,
	})
	if err != nil || len(dirs) == 0 {
		return
	}
	go t.download(path.Join(t.directory(), f.Name), dirs[0], f.Dir)
}

// pickUpload asks for local files or a directory and sends them to the
// directory the browser shows.
func (t *sshTool) pickUpload(dir bool) {
	if c := t.connection(); c == nil || c.sftp == nil {
		return
	}
	title := "Upload files"
	if dir {
		title = "Upload a folder"
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Title:     title,
		Directory: dir,
		Multiple:  !dir,
	})
	if err != nil || len(paths) == 0 {
		return
	}
	dest := t.directory()
	if dest == "" {
		dest = "/"
	}
	go t.upload(paths, dest)
}

// upload copies local paths to dest on the server, with progress.
func (t *sshTool) upload(paths []string, dest string) {
	c := t.connection()
	if c == nil || c.sftp == nil {
		return
	}
	type job struct{ local, remote string }
	var jobs []job
	for _, local := range paths {
		st, err := os.Lstat(local)
		if err != nil {
			t.setStatus(err.Error(), true)
			return
		}
		if !st.IsDir() && !st.Mode().IsRegular() {
			t.setStatus(T("SSH Not Regular")+local, true)
			return
		}
		if !st.IsDir() {
			jobs = append(jobs, job{local, path.Join(dest, filepath.Base(local))})
			continue
		}
		base := filepath.Dir(local)
		err = filepath.Walk(local, func(p string, fi os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if !fi.IsDir() && !fi.Mode().IsRegular() {
				return fmt.Errorf("%s: %s", T("SSH Not Regular"), p)
			}
			rel, err := filepath.Rel(base, p)
			if err != nil {
				return err
			}
			remote := path.Join(dest, filepath.ToSlash(rel))
			if fi.IsDir() {
				return c.sftp.MkdirAll(remote)
			}
			jobs = append(jobs, job{p, remote})
			return nil
		})
		if err != nil {
			t.setStatus(err.Error(), true)
			return
		}
	}
	t.startXfer(len(jobs), 0)
	fail := 0
	for _, j := range jobs {
		if t.xferCancelled() {
			break
		}
		if err := uploadFile(c, j.local, j.remote, t); err != nil && !errors.Is(err, errXferCancelled) {
			fail++
		}
		t.stepXfer(filepath.Base(j.local))
	}
	cancelled := t.xferCancelled()
	t.endXfer()
	if cancelled {
		t.setStatus(Tf("SSH Upload Canceled", t.xferDoneNow()), false)
		t.refreshFiles(dest)
		return
	}
	if fail > 0 {
		t.setStatus(Tf("SSH Upload Partial", len(jobs)-fail, fail), true)
	} else {
		t.setStatus(Tf("SSH Uploaded", len(jobs)), false)
	}
	t.refreshFiles(dest)
}

// download copies a remote path into a local directory.
func (t *sshTool) download(remote, dir string, isDir bool) {
	c := t.connection()
	if c == nil || c.sftp == nil {
		return
	}
	if !isDir {
		t.startXfer(1, 1)
		err := downloadFile(c, remote, filepath.Join(dir, path.Base(remote)), t)
		t.stepXfer(path.Base(remote))
		cancelled := t.xferCancelled()
		t.endXfer()
		if cancelled {
			t.setStatus(T("SSH Download Canceled"), false)
			return
		}
		if err != nil {
			t.setStatus(T("SSH Download Failed")+err.Error(), true)
		} else {
			t.setStatus(T("SSH Downloaded")+path.Base(remote), false)
		}
		return
	}
	// A directory goes whole, keeping its tree.
	var jobs [][2]string
	walkErr := walkRemote(c, remote, func(p string, fi os.FileInfo) error {
		rel, err := filepath.Rel(filepath.FromSlash(remote), filepath.FromSlash(p))
		if err != nil {
			return err
		}
		target := filepath.Join(dir, filepath.FromSlash(path.Base(remote)), rel)
		if fi.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if !fi.Mode().IsRegular() {
			return fmt.Errorf("%s: %s", T("SSH Not Regular"), p)
		}
		jobs = append(jobs, [2]string{p, target})
		return nil
	})
	if walkErr != nil {
		t.setStatus(T("SSH Download Failed")+walkErr.Error(), true)
		return
	}
	t.startXfer(len(jobs), 1)
	fail := 0
	for _, j := range jobs {
		if t.xferCancelled() {
			break
		}
		if err := downloadFile(c, j[0], j[1], t); err != nil && !errors.Is(err, errXferCancelled) {
			fail++
		}
		t.stepXfer(path.Base(j[0]))
	}
	cancelled := t.xferCancelled()
	t.endXfer()
	if cancelled {
		t.setStatus(T("SSH Download Canceled"), false)
		return
	}
	if fail > 0 {
		t.setStatus(Tf("SSH Download Partial", len(jobs)-fail, fail), true)
	} else {
		t.setStatus(Tf("SSH Download Count", len(jobs)), false)
	}
}

func validRemoteName(name string) bool {
	return name != "." && filepath.IsLocal(name) && filepath.Base(name) == name
}

// walkRemote visits a remote tree.
func walkRemote(c *sshConn, root string, fn func(string, os.FileInfo) error) error {
	info, err := c.sftp.Lstat(root)
	if err != nil {
		return err
	}
	if err := fn(root, info); err != nil {
		return err
	}
	if !info.IsDir() {
		return nil
	}
	entries, err := c.sftp.ReadDir(root)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !validRemoteName(e.Name()) {
			return fmt.Errorf("invalid file name %q", e.Name())
		}
		if err := walkRemote(c, path.Join(root, e.Name()), fn); err != nil {
			return err
		}
	}
	return nil
}

func downloadFile(c *sshConn, remote, local string, t *sshTool) error {
	info, err := c.sftp.Lstat(remote)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s: %s", T("SSH Not Regular"), remote)
	}
	in, err := c.sftp.Open(remote)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(local), 0o755); err != nil {
		return err
	}
	out, err := os.CreateTemp(filepath.Dir(local), ".clm-download-*")
	if err != nil {
		return err
	}
	defer os.Remove(out.Name())
	if _, err := io.Copy(out, cancelReader{r: in, t: t}); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	if t.xferCancelled() {
		return errXferCancelled
	}
	return os.Rename(out.Name(), local)
}

// startXfer, stepXfer and endXfer keep the progress the page shows.
func (t *sshTool) startXfer(total, kind int) {
	t.mu.Lock()
	t.xfer, t.xferTotal, t.xferDone, t.xferKind, t.xferCancel = true, total, 0, kind, false
	t.mu.Unlock()
	if t.notify != nil {
		t.notify()
	}
}

func (t *sshTool) stepXfer(name string) {
	t.mu.Lock()
	t.xferDone++
	t.xferName = name
	t.mu.Unlock()
	if t.notify != nil {
		t.notify()
	}
}

// xferDoneNow is how many files the transfer has done.
func (t *sshTool) xferDoneNow() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.xferDone
}

func (t *sshTool) endXfer() {
	t.mu.Lock()
	t.xfer = false
	t.mu.Unlock()
	if t.notify != nil {
		t.notify()
	}
}

// cancelXfer stops the transfer in flight, between its files and inside
// the one going.
func (t *sshTool) cancelXfer() {
	t.mu.Lock()
	t.xferCancel = true
	t.mu.Unlock()
}

func (t *sshTool) xferCancelled() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.xferCancel
}

// xferView copies the transfer's progress for the page.
func (t *sshTool) xferView() (on bool, done, total int, name string, kind int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.xfer, t.xferDone, t.xferTotal, t.xferName, t.xferKind
}

// uploadFile copies one file through SFTP.
func uploadFile(c *sshConn, local, remote string, t *sshTool) error {
	in, err := os.Open(local)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := c.sftp.Create(remote)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, cancelReader{r: in, t: t})
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	return err
}

// errXferCancelled is the transfer stopping at the user's word.
var errXferCancelled = errors.New("transfer cancelled")

// cancelReader stops a copy between its chunks.
type cancelReader struct {
	r io.Reader
	t *sshTool
}

func (c cancelReader) Read(p []byte) (int, error) {
	if c.t != nil && c.t.xferCancelled() {
		return 0, errXferCancelled
	}
	return c.r.Read(p)
}

// filesView copies what the file browser shows, for the main thread.
func (t *sshTool) filesView() (string, []sshFile, string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.cwd, append([]sshFile(nil), t.files...), t.fileErr
}

// cdTarget reads a cd command: where it goes, and whether the command is
// one. The shell does not tell where it is, so the file browser follows the
// cd commands the user types.
func cdTarget(cmd, cwd, home string) (string, bool) {
	line := strings.TrimSpace(cmd)
	if line != "cd" && !strings.HasPrefix(line, "cd ") && !strings.HasPrefix(line, "cd\t") {
		return "", false
	}
	rest := strings.TrimSpace(line[2:])
	if i := strings.IndexAny(rest, ";&|"); i >= 0 {
		rest = strings.TrimSpace(rest[:i])
	}
	rest = strings.Trim(rest, `"'`)
	switch {
	case rest == "" || rest == "~" || rest == "-":
		if rest == "-" {
			return "", false
		}
		if home == "" {
			home = "/"
		}
		return home, true
	case strings.HasPrefix(rest, "~/"):
		if home == "" {
			home = "/"
		}
		return path.Join(home, rest[2:]), true
	case strings.HasPrefix(rest, "/"):
		return path.Clean(rest), true
	}
	if cwd == "" {
		cwd = "/"
	}
	return path.Join(cwd, rest), true
}

// statusNow and errNow copy the last message, for the line under the panes.
func (t *sshTool) statusNow() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.status
}

func (t *sshTool) errNow() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.err
}

// menuForOpen tells whether a connection's menu covers the panes.
func (t *sshTool) menuForOpen() bool { return t.menuFor != 0 }

// fileLabel is a size and a date, as the file list shows them.
func fileLabel(f sshFile) string {
	if f.Dir {
		return f.Mtime.Format("2006-01-02 15:04")
	}
	return bytesText(uint64(f.Size))
}

var _ = fmt.Sprintf
