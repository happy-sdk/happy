// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2022 The Happy Authors

package instance

import (
	"bytes"
	"crypto/rand"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/happy-sdk/happy/pkg/logging"
	"github.com/happy-sdk/happy/sdk/session"
)

type Instance struct {
	id      ID
	sess    *session.Context
	pidfile string
}

var Error = errors.New("instance error")

type ID string

var (
	issuedMu  sync.Mutex
	issuedIDs = make(map[ID]struct{})

	// newMu serializes counting and creating pid files so concurrent New
	// calls in one process can not all pass the app.instance.max check.
	newMu sync.Mutex
)

// NewID returns a random 8 character hex ID. IDs are unique within the
// process; across processes uniqueness is probabilistic.
func NewID() ID {
	issuedMu.Lock()
	defer issuedMu.Unlock()
	for {
		var b [4]byte
		if _, err := rand.Read(b[:]); err != nil {
			// crypto/rand failing is practically impossible; fall back to time.
			hashSum := sha1.Sum([]byte(strconv.FormatInt(time.Now().UnixNano(), 10)))
			copy(b[:], hashSum[:4])
		}
		id := ID(hex.EncodeToString(b[:]))
		if _, dup := issuedIDs[id]; dup {
			continue
		}
		issuedIDs[id] = struct{}{}
		return id
	}
}

func (id ID) String() string {
	return string(id)
}

// New creates a new instance for the application.
func New(sess *session.Context) (*Instance, error) {
	if sess == nil {
		return nil, fmt.Errorf("%w: session is nil", Error)
	}

	newMu.Lock()
	defer newMu.Unlock()

	pidsdir := sess.Opts().Get("app.fs.path.pids").String()
	appInstanceMax := sess.Settings().Get("app.instance.max").Value().Int()
	inst := &Instance{
		id:   ID(sess.Opts().Get("app.instance.id").Value().String()),
		sess: sess,
	}

	if _, err := os.Stat(pidsdir); err != nil {
		if appInstanceMax > 0 {
			return nil, fmt.Errorf("%w: pids directory not found: %s", Error, pidsdir)
		}
		// Nothing to enforce: run untracked, e.g. in a sandbox without a
		// writable state directory.
		sess.Log().Log(sess.Context(), logging.LevelNotice.Level(),
			"pids directory not available, instance is not tracked", slog.String("dir", pidsdir))
		return inst, nil
	}

	pidfiles, err := verifyPidFiles(sess, pidsdir)
	if err != nil {
		return nil, fmt.Errorf("%w: failed to read pids directory: %s", Error, err.Error())
	}

	if appInstanceMax > 0 && len(pidfiles) >= appInstanceMax {
		sess.Log().Error("existing pid files")
		for _, pidfile := range pidfiles {
			sess.Log().Log(sess.Context(), logging.LevelOut.Level(), filepath.Join(pidsdir, pidfile.Name()))
		}
		return nil, fmt.Errorf("%w: max instances reached (%s)", Error, sess.Settings().Get("app.instance.max").String())
	}

	inst.pidfile = filepath.Join(
		pidsdir,
		fmt.Sprintf("instance-%s.pid", inst.id.String()),
	)

	sess.Log().Log(sess.Context(), logging.LevelHappy.Level(), "create pid lock file", slog.String("file", inst.pidfile))

	if err := os.WriteFile(inst.pidfile, []byte(inst.sess.Opts().Get("app.pid").Value().String()), 0644); err != nil {
		if appInstanceMax == 0 && (errors.Is(err, os.ErrPermission) || errors.Is(err, syscall.EROFS)) {
			sess.Log().Log(sess.Context(), logging.LevelNotice.Level(),
				"pids directory not writable, instance is not tracked", slog.String("dir", pidsdir))
			inst.pidfile = ""
			return inst, nil
		}
		return nil, fmt.Errorf("%w: failed to write intance PID file: %s", Error, err.Error())
	}

	return inst, nil
}

func (inst *Instance) Dispose() error {
	inst.sess.Log().Log(inst.sess.Context(), logging.LevelHappy.Level(), "disposing instance", slog.String("id", inst.id.String()))
	// delete the pidfile
	if _, err := os.Stat(inst.pidfile); err == nil {
		if err := os.Remove(inst.pidfile); err != nil {
			return fmt.Errorf("failed to delete pidfile %s: %w", inst.pidfile, err)
		}
		if inst.sess != nil {
			inst.sess.Log().Log(inst.sess.Context(), logging.LevelHappy.Level(), "successfully deleted pidfile", slog.String("file", inst.pidfile))
		}
	}
	return nil
}

func verifyPidFiles(sess *session.Context, pidsdir string) ([]os.DirEntry, error) {

	pidfiles, err := os.ReadDir(pidsdir)
	if err != nil {
		return nil, err
	}

	var res []os.DirEntry
	for _, pidfile := range pidfiles {
		if pidfile.IsDir() || !strings.HasPrefix(pidfile.Name(), "instance-") {
			continue
		}

		if ok, err := verifyPidFile(sess, pidfile); err != nil {
			return nil, err
		} else if ok {
			res = append(res, pidfile)
		}
	}
	return res, nil
}

func verifyPidFile(sess *session.Context, pidfile os.DirEntry) (ok bool, err error) {
	pidfileAbs := filepath.Join(sess.Opts().Get("app.fs.path.pids").Value().String(), pidfile.Name())
	data, err := os.ReadFile(pidfileAbs)
	if err != nil {
		return false, err
	}
	pid := string(bytes.TrimSpace(data))
	pidInt, err := strconv.Atoi(pid)
	if err != nil || pidInt <= 0 {
		sess.Log().Log(sess.Context(), logging.LevelNotice.Level(), "removing invalid pid file",
			slog.String("file", pidfileAbs), slog.String("content", truncate(pid, 32)))
		return false, removeStale(pidfileAbs)
	}

	p, err := os.FindProcess(pidInt)
	if err != nil {
		return false, err
	}
	if err := p.Signal(syscall.Signal(0)); err != nil {
		if errors.Is(err, syscall.EPERM) {
			// process exists but belongs to another user
			return true, nil
		}
		sess.Log().Log(sess.Context(), logging.LevelNotice.Level(), fmt.Sprintf("previous process %d: %s", pidInt, err.Error()))
		return false, removeStale(pidfileAbs)
	}
	return true, nil
}

func removeStale(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}
