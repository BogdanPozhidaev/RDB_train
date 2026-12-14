package localdb

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unsafe"

	"github.com/jackc/pgx/v5"
	"golang.org/x/sys/windows"
)

type DB struct {
	AdminURL       string
	ReaderURL      string
	ReaderPassword string
	bin            string
	root           string
	data           string
	log            *os.File
	process        *exec.Cmd
	done           chan struct{}
	job            windows.Handle
}

func findBin() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	candidates := []string{filepath.Join(filepath.Dir(exe), "postgres", "bin"), os.Getenv("SQLTRAINER_PG_BIN")}
	for _, path := range candidates {
		if path == "" {
			continue
		}
		if _, err := os.Stat(filepath.Join(path, "postgres.exe")); err == nil {
			return filepath.Abs(path)
		}
	}
	return "", errors.New("рядом с приложением отсутствует папка postgres/bin. Распакуйте весь архив приложения")
}

func command(ctx context.Context, path string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	return cmd
}

func Start(ctx context.Context) (_ *DB, err error) {
	bin, err := findBin()
	if err != nil {
		return nil, err
	}
	root, err := os.MkdirTemp("", "sqltrainer-pg-")
	if err != nil {
		return nil, err
	}
	db := &DB{root: root}
	defer func() {
		if err != nil {
			db.Close()
		}
	}()
	work := asciiPath(root)
	if work == "" {
		return nil, errors.New("PostgreSQL требуется путь к временной папке без кириллицы. Укажите подходящую папку в переменной TEMP")
	}
	db.data = filepath.Join(work, "data")
	db.bin = asciiPath(bin)
	if db.bin == "" {
		// Windows PostgreSQL can pass an ANSI installation path into the UTF-8
		// bootstrap script. Stage its runtime under an ASCII path in that case.
		runtimeDir := filepath.Join(work, "postgres")
		for _, name := range []string{"bin", "lib", "share"} {
			source := filepath.Join(filepath.Dir(bin), name)
			if err = os.CopyFS(filepath.Join(runtimeDir, name), os.DirFS(source)); err != nil {
				return nil, fmt.Errorf("копирование PostgreSQL: %w", err)
			}
		}
		db.bin = filepath.Join(runtimeDir, "bin")
	}
	secret := randomPassword()
	db.ReaderPassword = randomPassword()
	pwFile := filepath.Join(work, "password")
	if err = os.WriteFile(pwFile, []byte(secret+"\n"), 0600); err != nil {
		return nil, err
	}
	cmd := command(ctx, filepath.Join(db.bin, "initdb.exe"), "-D", db.data, "-U", "sql_owner", "--auth=scram-sha-256",
		"--pwfile="+pwFile, "--encoding=UTF8", "--locale=C", "--no-sync")
	if output, initErr := cmd.CombinedOutput(); initErr != nil {
		return nil, fmt.Errorf("initdb: %w\n%s", initErr, output)
	}
	if err = os.Remove(pwFile); err != nil {
		return nil, err
	}
	db.log, err = os.Create(filepath.Join(root, "postgres.log"))
	if err != nil {
		return nil, err
	}
	for range 4 {
		port, portErr := freePort()
		if portErr != nil {
			return nil, portErr
		}
		err = db.startProcess(port)
		if err != nil {
			return nil, err
		}
		base := "@127.0.0.1:" + port + "/postgres?sslmode=disable&connect_timeout=2"
		db.AdminURL = "postgres://sql_owner:" + secret + base
		db.ReaderURL = "postgres://sql_reader:" + db.ReaderPassword + base
		if err = db.waitReady(ctx); err == nil {
			return db, nil
		}
		select {
		case <-db.done:
			db.releaseJob()
			db.process = nil
		default:
			return nil, err
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	return nil, err
}

func randomPassword() string {
	var bytes [24]byte
	rand.Read(bytes[:])
	return hex.EncodeToString(bytes[:])
}

func asciiPath(path string) string {
	isASCII := func(s string) bool {
		return strings.IndexFunc(s, func(r rune) bool { return r > unicode.MaxASCII }) == -1
	}
	if isASCII(path) {
		return path
	}
	long, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return ""
	}
	var short [32768]uint16
	n, err := windows.GetShortPathName(long, &short[0], uint32(len(short)))
	if err != nil || n == 0 || n >= uint32(len(short)) {
		return ""
	}
	alias := windows.UTF16ToString(short[:n])
	if isASCII(alias) {
		return alias
	}
	return ""
}

func freePort() (string, error) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	defer l.Close()
	_, port, err := net.SplitHostPort(l.Addr().String())
	return port, err
}

func (db *DB) startProcess(port string) error {
	cmd := command(context.Background(), filepath.Join(db.bin, "postgres.exe"), "-D", db.data,
		"-h", "127.0.0.1", "-p", port, "-c", "max_connections=16", "-c", "shared_buffers=16MB", "-c", "jit=off")
	cmd.Stdout = db.log
	cmd.Stderr = db.log
	if err := cmd.Start(); err != nil {
		return err
	}
	db.process = cmd
	db.done = make(chan struct{})
	go func(done chan struct{}) { _ = cmd.Wait(); close(done) }(db.done)
	db.job = attachJob(cmd.Process.Pid)
	return nil
}

func attachJob(pid int) windows.Handle {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0
	}
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err == nil {
		var process windows.Handle
		process, err = windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(pid))
		if err == nil {
			defer windows.CloseHandle(process)
			if windows.AssignProcessToJobObject(job, process) == nil {
				return job
			}
		}
	}
	windows.CloseHandle(job)
	return 0
}

func (db *DB) waitReady(ctx context.Context) error {
	timeout, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	ticker := time.NewTicker(120 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-db.done:
			info, _ := os.ReadFile(db.log.Name())
			return fmt.Errorf("PostgreSQL завершился при запуске: %s", strings.TrimSpace(string(info)))
		case <-timeout.Done():
			return fmt.Errorf("PostgreSQL не запустился: %w", timeout.Err())
		case <-ticker.C:
			conn, err := pgx.Connect(timeout, db.AdminURL)
			if err == nil {
				conn.Close(timeout)
				return nil
			}
		}
	}
}

func (db *DB) releaseJob() {
	if db.job != 0 {
		windows.CloseHandle(db.job)
		db.job = 0
	}
}

func (db *DB) Close() {
	if db.process != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 7*time.Second)
		cmd := command(ctx, filepath.Join(db.bin, "pg_ctl.exe"), "-D", db.data, "-m", "fast", "-w", "-t", "5", "stop")
		cmd.Stdout = io.Discard
		cmd.Stderr = io.Discard
		_ = cmd.Run()
		cancel()
		db.releaseJob()
		_ = db.process.Process.Kill()
		<-db.done
	}
	if db.log != nil {
		db.log.Close()
	}
	if db.root != "" {
		_ = os.RemoveAll(db.root)
	}
}
