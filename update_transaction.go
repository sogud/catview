package main

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Each transaction owns a private sibling directory. Neither failure nor
// successful launch deletes the old bundle: it remains available for recovery.
type catViewUpdateTransaction struct {
	Work       string `json:"work"`
	Target     string `json:"target"`
	Version    string `json:"version"`
	Token      string `json:"token"`
	ParentPID  int    `json:"parent_pid"`
	Background bool   `json:"background,omitempty"`
	Phase      string `json:"phase"`
	Detail     string `json:"detail,omitempty"`
	started    bool
}

type updateHealth struct {
	Token   string `json:"token"`
	Version string `json:"version"`
	PID     int    `json:"pid"`
}

var catViewHealth *catViewUpdateTransaction

func stageCatViewUpdate(ctx context.Context, source *preparedUpdate) (*catViewUpdateTransaction, error) {
	if source == nil {
		return nil, errors.New("No verified update is available")
	}
	if !newerVersion(source.manifest.Version, releaseVersion) {
		return nil, errors.New("Update is not newer than this app")
	}
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return nil, err
	}
	target := filepath.Dir(filepath.Dir(filepath.Dir(exe)))
	if filepath.Base(filepath.Dir(exe)) != "MacOS" || filepath.Base(filepath.Dir(filepath.Dir(exe))) != "Contents" || !strings.HasSuffix(target, ".app") {
		return nil, errors.New("Updates require an installed app bundle")
	}
	work, err := os.MkdirTemp(filepath.Dir(target), ".CatView.update-")
	if err != nil {
		return nil, err
	}
	tx := &catViewUpdateTransaction{Work: work, Target: target, Version: source.manifest.Version, ParentPID: os.Getpid(), Phase: "staged"}
	ok := false
	defer func() {
		if !ok {
			_ = os.RemoveAll(work)
		}
	}()
	token := make([]byte, 32)
	if _, err = rand.Read(token); err != nil {
		return nil, err
	}
	tx.Token = hex.EncodeToString(token)
	// Verify a private snapshot, not a cache path that another process could change.
	archive := filepath.Join(work, "update.tar.gz")
	if err = copyUpdateFile(source.path, archive, 0600); err != nil {
		return nil, err
	}
	snapshot := *source
	snapshot.path = archive
	if err = snapshot.cached(); err != nil {
		return nil, err
	}
	if err = extractCatViewUpdate(ctx, archive, work); err != nil {
		return nil, err
	}
	protocol, protocolErr := exec.CommandContext(ctx, "/usr/libexec/PlistBuddy", "-c", "Print :CatViewUpdateProtocol", filepath.Join(work, "CatView.app", "Contents", "Info.plist")).Output()
	if protocolErr != nil || strings.TrimSpace(string(protocol)) != "1" {
		return nil, errors.New("This release does not support safe update recovery; use a manual download")
	}
	if err = checkCatViewSignature(ctx, filepath.Join(work, "CatView.app")); err != nil {
		return nil, err
	}
	if _, err = catViewBundleExecutable(ctx, filepath.Join(work, "CatView.app")); err != nil {
		return nil, err
	}
	if err = copyUpdateFile(exe, filepath.Join(work, "helper"), 0700); err != nil {
		return nil, err
	}
	if err = tx.save(); err != nil {
		return nil, err
	}
	ok = true
	return tx, nil
}

func copyUpdateFile(from, to string, mode os.FileMode) error {
	src, err := os.Open(from)
	if err != nil {
		return err
	}
	defer src.Close()
	info, err := src.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() < 0 || info.Size() > maxUpdateSize {
		return errors.New("Update input exceeds limits")
	}
	dst, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	_, err = io.CopyN(dst, src, info.Size())
	if err == nil {
		err = dst.Sync()
	}
	closeErr := dst.Close()
	if err == nil {
		err = closeErr
	}
	return err
}

func extractCatViewUpdate(ctx context.Context, archive, work string) error {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	var total int64
	count := 0
	for {
		if err = ctx.Err(); err != nil {
			return err
		}
		h, e := tr.Next()
		if e == io.EOF {
			return nil
		}
		if e != nil {
			return e
		}
		name := strings.TrimSuffix(h.Name, "/")
		if filepath.IsAbs(name) || filepath.Clean(name) != name || (name != "CatView.app" && !strings.HasPrefix(name, "CatView.app/")) {
			return errors.New("Unsafe update archive path")
		}
		count++
		if count > 50000 || h.Size < 0 || h.Size > (1<<30)-total {
			return errors.New("Update archive exceeds limits")
		}
		total += h.Size
		path := filepath.Join(work, name)
		switch h.Typeflag {
		case tar.TypeDir:
			if err = os.MkdirAll(path, 0755); err != nil {
				return err
			}
		case tar.TypeReg, tar.TypeRegA:
			if err = os.MkdirAll(filepath.Dir(path), 0755); err != nil {
				return err
			}
			mode := os.FileMode(0644)
			if h.Mode&0111 != 0 {
				mode = 0755
			}
			out, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
			if e != nil {
				return e
			}
			_, e = io.CopyN(out, tr, h.Size)
			ce := out.Close()
			if e != nil {
				return e
			}
			if ce != nil {
				return ce
			}
		default:
			return errors.New("Update archive links and special files are not allowed")
		}
	}
}

// Use the signed bundle's executable name, not a pre-1.0 packaging
// convention. Match a real file inside Contents/MacOS and reject links.
func catViewBundleExecutable(ctx context.Context, bundle string) (string, error) {
	out, err := exec.CommandContext(ctx, "/usr/libexec/PlistBuddy", "-c", "Print :CFBundleExecutable", filepath.Join(bundle, "Contents", "Info.plist")).Output()
	name := strings.TrimSpace(string(out))
	if err != nil || name == "" || name == "." || name == ".." || filepath.Base(name) != name {
		return "", errors.New("Invalid update bundle executable")
	}
	path := filepath.Join(bundle, "Contents", "MacOS", name)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&0111 == 0 {
		return "", errors.New("Update bundle executable is not a regular executable file")
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	bundleResolved, err := filepath.EvalSymlinks(bundle)
	if err != nil || resolved != filepath.Join(bundleResolved, "Contents", "MacOS", name) {
		return "", errors.New("Update bundle executable is outside its app")
	}
	return resolved, nil
}

func checkCatViewSignature(ctx context.Context, bundle string) error {
	out, err := exec.CommandContext(ctx, "/usr/bin/codesign", "--verify", "--deep", "--strict", bundle).CombinedOutput()
	if err != nil {
		return fmt.Errorf("Update bundle signature is invalid: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}
func (t *catViewUpdateTransaction) save() error {
	data, err := json.Marshal(t)
	if err != nil {
		return err
	}
	return writePreferences(filepath.Join(t.Work, "transaction.json"), data)
}
func (t *catViewUpdateTransaction) Discard() {
	if t != nil && !t.started {
		_ = os.RemoveAll(t.Work)
	}
}
func (t *catViewUpdateTransaction) Start() error {
	if t == nil || t.started {
		return errors.New("Update transaction already started")
	}
	if err := t.save(); err != nil {
		return err
	}
	cmd := exec.Command(filepath.Join(t.Work, "helper"), "--catview-update-helper", t.Work)
	if err := cmd.Start(); err != nil {
		return err
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		data, err := os.ReadFile(filepath.Join(t.Work, "helper-ready"))
		if err == nil && string(data) == t.Token {
			t.started = true
			_ = cmd.Process.Release()
			return nil
		}
		time.Sleep(20 * time.Millisecond)
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	return errors.New("Update helper did not become ready; the app was not changed")
}

func readCatViewTransaction(work string) (*catViewUpdateTransaction, error) {
	if !filepath.IsAbs(work) || filepath.Clean(work) != work || !strings.HasPrefix(filepath.Base(work), ".CatView.update-") {
		return nil, errors.New("Invalid update transaction")
	}
	info, err := os.Lstat(work)
	if err != nil || !info.IsDir() || info.Mode()&0077 != 0 {
		return nil, errors.New("Unsafe update transaction directory")
	}
	data, err := os.ReadFile(filepath.Join(work, "transaction.json"))
	if err != nil {
		return nil, err
	}
	var t catViewUpdateTransaction
	if err = json.Unmarshal(data, &t); err != nil {
		return nil, err
	}
	if t.Work != work || filepath.Dir(t.Target) != filepath.Dir(work) || filepath.Clean(t.Target) != t.Target || !strings.HasSuffix(t.Target, ".app") || len(t.Token) != 64 || t.ParentPID <= 1 {
		return nil, errors.New("Invalid update transaction metadata")
	}
	return &t, nil
}
func (t *catViewUpdateTransaction) record(phase string, err error) {
	t.Phase = phase
	t.Detail = ""
	if err != nil {
		t.Detail = err.Error()
	}
	_ = t.save()
}
func processAlive(pid int) bool { return syscall.Kill(pid, 0) == nil }
func (t *catViewUpdateTransaction) rollback(cause error) {
	// A failed replacement is retained, never deleted. A failed restore leaves
	// old.app intact; this path must never RemoveAll the transaction directory.
	old := filepath.Join(t.Work, "old.app")
	if _, err := os.Stat(t.Target); err == nil {
		if err = os.Rename(t.Target, filepath.Join(t.Work, "failed.app")); err != nil {
			t.record("recovery-required", err)
			return
		}
	}
	if err := os.Rename(old, t.Target); err != nil {
		t.record("recovery-required", err)
		return
	}
	t.record("rolled-back", cause)
	args := []string{"--env", "HOME=" + os.Getenv("HOME")}
	if t.Background {
		args = append(args, "-g")
	}
	args = append(args, t.Target)
	_ = exec.Command("/usr/bin/open", args...).Run()
}
func (t *catViewUpdateTransaction) run() error {
	// Multiple app instances must not replace the same bundle concurrently.
	fd, err := syscall.Open(t.Target+".update.lock", syscall.O_CREAT|syscall.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return err
	}
	defer syscall.Close(fd)
	if err = syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return errors.New("Another update transaction is running")
	}
	defer syscall.Flock(fd, syscall.LOCK_UN)
	if err = writePreferences(filepath.Join(t.Work, "helper-ready"), []byte(t.Token)); err != nil {
		return err
	}
	deadline := time.Now().Add(2 * time.Minute)
	for processAlive(t.ParentPID) {
		if time.Now().After(deadline) {
			return errors.New("App did not quit; update was not installed")
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.record("replacing", nil)
	if err := os.Rename(t.Target, filepath.Join(t.Work, "old.app")); err != nil {
		return err
	}
	if err := os.Rename(filepath.Join(t.Work, "CatView.app"), t.Target); err != nil {
		t.rollback(err)
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	err = checkCatViewSignature(ctx, t.Target)
	var expected string
	if err == nil {
		expected, err = catViewBundleExecutable(ctx, t.Target)
	}
	cancel()
	if err != nil {
		t.rollback(err)
		return nil
	}
	t.record("awaiting-health", nil)
	args := []string{"-n", "-W", "--env", "HOME=" + os.Getenv("HOME")}
	if t.Background {
		args = append(args, "-g")
	}
	args = append(args, t.Target, "--args", "--catview-update-health", t.Work, t.Token)
	launch := exec.Command("/usr/bin/open", args...)
	if err = launch.Start(); err != nil {
		t.rollback(err)
		return nil
	}
	exited := make(chan error, 1)
	go func() { exited <- launch.Wait() }()
	deadline = time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case err := <-exited:
			t.rollback(fmt.Errorf("Updated app exited before health confirmation: %v", err))
			return nil
		default:
		}
		if h, ok := t.health("healthy.json"); ok && processAlive(h.PID) {
			t.record("healthy-backup-retained", nil)
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	// Stop only the exact update process identified during its own startup.
	if h, ok := t.health("started.json"); ok {
		comm, e := exec.Command("/bin/ps", "-p", strconv.Itoa(h.PID), "-o", "comm=").Output()
		path, pathErr := filepath.EvalSymlinks(strings.TrimSpace(string(comm)))
		if e == nil && pathErr == nil && path == expected {
			_ = syscall.Kill(h.PID, syscall.SIGTERM)
			until := time.Now().Add(5 * time.Second)
			for processAlive(h.PID) && time.Now().Before(until) {
				time.Sleep(100 * time.Millisecond)
			}
			if processAlive(h.PID) {
				_ = syscall.Kill(h.PID, syscall.SIGKILL)
				time.Sleep(time.Second)
			}
		}
		if !processAlive(h.PID) {
			t.rollback(errors.New("Updated app did not confirm healthy startup"))
			return nil
		}
	}
	return errors.New("Health timeout; app state is uncertain, previous bundle retained for recovery")
}
func (t *catViewUpdateTransaction) health(name string) (updateHealth, bool) {
	var h updateHealth
	data, err := os.ReadFile(filepath.Join(t.Work, name))
	if err != nil {
		return h, false
	}
	err = json.Unmarshal(data, &h)
	return h, err == nil && h.Token == t.Token && h.Version == t.Version && h.PID > 1
}

func isCatViewUpdateExecutable(target string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	expected, err := catViewBundleExecutable(ctx, target)
	if err != nil {
		return false
	}
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	exe, err = filepath.EvalSymlinks(exe)
	return err == nil && exe == expected
}

// Called before initializing UI. Only the copied helper takes the helper path.
func runCatViewUpdateHelper() bool {
	if len(os.Args) == 3 && os.Args[1] == "--catview-update-helper" {
		t, err := readCatViewTransaction(os.Args[2])
		if err != nil {
			return true
		}
		exe, _ := os.Executable()
		if exe != filepath.Join(t.Work, "helper") {
			return true
		}
		if err = t.run(); err != nil {
			t.record("recovery-required", err)
		}
		return true
	}
	if len(os.Args) == 4 && os.Args[1] == "--catview-update-health" {
		t, err := readCatViewTransaction(os.Args[2])
		if err == nil && t.Token == os.Args[3] && t.Version == releaseVersion && isCatViewUpdateExecutable(t.Target) {
			catViewHealth = t
			h := updateHealth{Token: t.Token, Version: releaseVersion, PID: os.Getpid()}
			data, _ := json.Marshal(h)
			_ = writePreferences(filepath.Join(t.Work, "started.json"), data)
		}
		os.Args = os.Args[:1]
	}
	return false
}

// A healthy start means the reader UI still answers after ten seconds, not
// merely that Launch Services accepted an open request.
func acknowledgeCatViewUpdateHealth() {
	t := catViewHealth
	if t == nil || activeReader == nil {
		return
	}
	win := activeReader.win
	go func() {
		time.Sleep(10 * time.Second)
		win.Update(func() {
			if win.IsDestroyed() {
				return
			}
			h := updateHealth{Token: t.Token, Version: releaseVersion, PID: os.Getpid()}
			data, _ := json.Marshal(h)
			_ = writePreferences(filepath.Join(t.Work, "healthy.json"), data)
		})
	}()
}

// Report retained recovery records rather than silently hiding helper failures.
func catViewUpdateRecoveryNotice() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	target := filepath.Dir(filepath.Dir(filepath.Dir(exe)))
	matches, _ := filepath.Glob(filepath.Join(filepath.Dir(target), ".CatView.update-*"))
	var latest time.Time
	notice := ""
	for _, work := range matches {
		t, err := readCatViewTransaction(work)
		if err != nil || t.Target != target {
			continue
		}
		if t.Phase != "rolled-back" && t.Phase != "recovery-required" {
			continue
		}
		info, err := os.Stat(filepath.Join(work, "transaction.json"))
		if err != nil || !info.ModTime().After(latest) {
			continue
		}
		latest = info.ModTime()
		notice = "Update recovery: " + t.Detail + ". Recovery files: " + work
	}
	return notice
}
