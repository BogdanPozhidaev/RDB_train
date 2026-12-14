package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"

	"golang.org/x/sys/windows"
	"sqltrainer/internal/update"
)

func registerUpdates(mux *http.ServeMux, ctx context.Context, manager *update.Manager, addr string, offline bool, shutdown func()) {
	mux.HandleFunc("GET /api/update", func(w http.ResponseWriter, r *http.Request) {
		sendJSON(w, manager.Status())
	})
	mux.HandleFunc("POST /api/update/check", func(w http.ResponseWriter, r *http.Request) {
		var input struct{}
		if !readJSON(w, r, &input) {
			return
		}
		manager.Refresh(ctx)
		sendJSON(w, manager.Status())
	})
	mux.HandleFunc("POST /api/update/restart", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Version string `json:"version"`
		}
		if !readJSON(w, r, &input) {
			return
		}
		state := manager.Status()
		if input.Version != state.Version || (state.Phase != "ready" && state.Phase != "retry") {
			http.Error(w, "Обновление ещё не готово.", http.StatusConflict)
			return
		}
		if err := manager.TryStart(input.Version, true, func(exe string) error {
			return startUpdated(exe, addr, true, offline)
		}); err != nil {
			http.Error(w, "Не удалось запустить обновление. Текущая версия доступна.", http.StatusServiceUnavailable)
			return
		}
		sendJSON(w, manager.Status())
		shutdown()
	})
}

func startUpdated(exe, addr string, noBrowser, offline bool) error {
	args := []string{"-listen", addr, "-after-update", strconv.Itoa(os.Getpid())}
	if noBrowser {
		args = append(args, "-no-browser")
	}
	if offline {
		args = append(args, "-offline")
	}
	cmd := exec.Command(exe, args...)
	cmd.Dir = filepath.Dir(exe)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}

func waitForPreviousProcess(pid uint32) error {
	if pid == 0 {
		return nil
	}
	handle, err := windows.OpenProcess(windows.SYNCHRONIZE, false, pid)
	if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
		return nil
	}
	if err != nil {
		return err
	}
	defer windows.CloseHandle(handle)
	status, err := windows.WaitForSingleObject(handle, 30000)
	if err != nil {
		return err
	}
	if status != windows.WAIT_OBJECT_0 {
		return errors.New("Предыдущая версия ещё завершает работу. Откройте тренажёр снова.")
	}
	return nil
}
