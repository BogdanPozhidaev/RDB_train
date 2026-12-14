package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
	"sqltrainer/internal/localdb"
	"sqltrainer/internal/trainer"
	"sqltrainer/internal/update"
	"sqltrainer/web"
)

//go:embed version.txt
var versionText string
var buildVersion string

func currentVersion() string {
	if buildVersion != "" {
		return buildVersion
	}
	return strings.TrimSpace(versionText)
}

func main() {
	noBrowser := flag.Bool("no-browser", false, "не открывать браузер")
	addr := flag.String("listen", "127.0.0.1:17381", "локальный адрес интерфейса")
	offline := flag.Bool("offline", false, "не обращаться к GitHub за обновлениями")
	afterUpdate := flag.Uint("after-update", 0, "дождаться завершения предыдущего процесса")
	flag.Parse()
	err := waitForPreviousProcess(uint32(*afterUpdate))
	if err == nil {
		err = run(*addr, *noBrowser, *offline, *afterUpdate != 0)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		if !*noBrowser {
			text, _ := windows.UTF16PtrFromString(err.Error())
			title, _ := windows.UTF16PtrFromString("SQL Тренажёр")
			_, _ = windows.MessageBox(0, text, title, windows.MB_OK|windows.MB_ICONERROR)
		}
		os.Exit(1)
	}
}

func openBrowser(url string) {
	cmd := exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", url)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if cmd.Start() == nil {
		go cmd.Wait()
	}
}

func run(addr string, noBrowser, offline, afterUpdate bool) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil || host != "127.0.0.1" {
		return errors.New("Используйте локальный адрес 127.0.0.1:порт.")
	}
	listener, err := net.Listen("tcp4", addr)
	if err != nil {
		open, runningVersion := alreadyOpen(addr)
		if open {
			if runningVersion != currentVersion() && !update.Newer(runningVersion, currentVersion()) {
				return errors.New("Уже запущена другая версия тренажёра. Нажмите «Завершить работу» в её меню и откройте новую версию.")
			}
			if !noBrowser {
				openBrowser("http://" + addr)
			}
			return nil
		}
		return err
	}
	defer listener.Close()
	url := "http://" + listener.Addr().String()
	manager := update.New(update.Storage(), currentVersion(), offline)
	if !afterUpdate {
		if version, _ := manager.Preferred(); version != "" {
			if err := manager.TryStart(version, false, func(exe string) error {
				return startUpdated(exe, listener.Addr().String(), noBrowser, offline)
			}); err == nil {
				return nil
			}
		}
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	files, err := fs.Sub(web.Assets, "dist")
	if err != nil {
		return err
	}
	if _, err = fs.Stat(files, "index.html"); err != nil {
		return errors.New("Веб-интерфейс не собран. Запустите scripts/build.ps1.")
	}
	catalog, err := trainer.Load()
	if err != nil {
		return err
	}
	startup, endStartup := context.WithTimeout(ctx, 55*time.Second)
	defer endStartup()
	db, err := localdb.Start(startup)
	if err != nil {
		return err
	}
	defer db.Close()
	grader, err := trainer.NewGrader(startup, catalog, db.AdminURL, db.ReaderURL, db.ReaderPassword)
	if err != nil {
		return err
	}

	mux := newAPI(grader, files, cancel)
	registerUpdates(mux, ctx, manager, listener.Addr().String(), offline, cancel)
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != listener.Addr().String() {
			http.Error(w, "Неверный адрес.", http.StatusForbidden)
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; base-uri 'none'")
		if r.URL.Path == "/" || r.URL.Path == "/index.html" {
			w.Header().Set("Cache-Control", "no-store")
		}
		if r.Method == http.MethodPost && (r.Header.Get("Content-Type") != "application/json" || (r.Header.Get("Origin") != "" && r.Header.Get("Origin") != url)) {
			http.Error(w, "Неверный источник запроса.", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	}), ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 8 * time.Second, WriteTimeout: 72 * time.Second, IdleTimeout: 30 * time.Second}
	if exe, err := os.Executable(); err == nil {
		if err := manager.Confirm(exe); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
	}
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	go manager.Run(ctx)
	fmt.Println(url)
	if !noBrowser {
		openBrowser(url)
	}
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		stop, stopCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer stopCancel()
		err := server.Shutdown(stop)
		if errors.Is(err, context.DeadlineExceeded) {
			err = server.Close()
		}
		manager.Wait(stop)
		return err
	}
}

func alreadyOpen(addr string) (open bool, version string) {
	client := http.Client{Timeout: 700 * time.Millisecond}
	response, err := client.Get("http://" + addr + "/api/health")
	if err != nil {
		return false, ""
	}
	defer response.Body.Close()
	return response.StatusCode == http.StatusOK && response.Header.Get("X-SQL-Trainer") == "ready",
		response.Header.Get("X-SQL-Trainer-Version")
}

type submission struct {
	ID     string `json:"id"`
	Answer string `json:"answer"`
}
type review struct {
	ID string `json:"id"`
	trainer.Verdict
	Answer      string `json:"answer"`
	Explanation string `json:"explanation"`
}
type ticket struct {
	Number int      `json:"number"`
	Tasks  []string `json:"tasks"`
}

func makeTickets(tasks []trainer.Task) []ticket {
	byKind := make(map[string][]string)
	for _, t := range tasks {
		byKind[t.Kind] = append(byKind[t.Kind], t.ID)
	}
	var tickets []ticket
	for i := range max(len(byKind["ra"]), len(byKind["sql"]), len(byKind["bcnf"])) {
		var ids []string
		for _, kind := range []string{"ra", "sql", "bcnf"} {
			ids = append(ids, byKind[kind][i%len(byKind[kind])])
		}
		tickets = append(tickets, ticket{i + 1, ids})
	}
	return tickets
}

var controls = []ticket{
	{1, []string{"ra-salary-no-children", "ra-october", "ra-athletes", "ra-no-school", "ra-inactive-teams", "ra-city-union", "ra-sport-cartesian", "ra-pupils-without-school", "ra-home-city", "sql-order-one-kind"}},
	{2, []string{"ra-one-child", "ra-one-dept", "ra-all-schools", "ra-one-school", "ra-school-home", "ra-namesakes", "ra-coaches", "ra-same-name", "ra-one-event", "sql-students-reports"}},
	{3, []string{"ra-children", "ra-several-roles", "ra-all-roles", "ra-all-departments", "ra-every-project", "ra-several-projects", "ra-one-project", "ra-department-coverage", "ra-home-stadium", "bcnf-grades"}},
}

func newAPI(grader *trainer.Grader, files fs.FS, shutdown func()) *http.ServeMux {
	mux := http.NewServeMux()
	tasks := make(map[string]trainer.Task)
	for _, t := range grader.Catalog.Tasks {
		tasks[t.ID] = t
	}
	tickets := makeTickets(grader.Catalog.Tasks)
	grade := func(ctx context.Context, s submission) review {
		t := tasks[s.ID]
		return review{s.ID, grader.Check(ctx, t, s.Answer), t.Answer, t.Explanation}
	}
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-SQL-Trainer", "ready")
		w.Header().Set("X-SQL-Trainer-Version", currentVersion())
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("GET /api/catalog", func(w http.ResponseWriter, r *http.Request) {
		sendJSON(w, struct {
			trainer.Catalog
			Tickets  []ticket `json:"tickets"`
			Controls []ticket `json:"controls"`
		}{grader.Catalog.Public(), tickets, controls})
	})
	mux.HandleFunc("POST /api/check", func(w http.ResponseWriter, r *http.Request) {
		var s submission
		if !readJSON(w, r, &s) {
			return
		}
		if _, ok := tasks[s.ID]; !ok {
			http.Error(w, "Задание не найдено.", http.StatusNotFound)
			return
		}
		sendJSON(w, grade(r.Context(), s))
	})
	gradeTicket := func(entries []ticket) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			var request struct {
				Number  int          `json:"number"`
				Answers []submission `json:"answers"`
			}
			if !readJSON(w, r, &request) {
				return
			}
			if request.Number < 1 || request.Number > len(entries) {
				http.Error(w, "Комплект не найден.", http.StatusBadRequest)
				return
			}
			ids := entries[request.Number-1].Tasks
			if len(request.Answers) != len(ids) {
				http.Error(w, "Нужны ответы на все задания комплекта.", http.StatusBadRequest)
				return
			}
			result := make([]review, len(ids))
			for i, s := range request.Answers {
				if s.ID != ids[i] {
					http.Error(w, "Задания не совпадают с билетом.", http.StatusBadRequest)
					return
				}
			}
			for i, s := range request.Answers {
				result[i] = grade(r.Context(), s)
			}
			sendJSON(w, result)
		}
	}
	mux.HandleFunc("POST /api/exam", gradeTicket(tickets))
	mux.HandleFunc("POST /api/control", gradeTicket(controls))
	mux.HandleFunc("GET /api/labs", func(w http.ResponseWriter, r *http.Request) {
		sendJSON(w, struct {
			Labs     []trainer.Lab        `json:"labs"`
			Variants []trainer.LabVariant `json:"variants"`
			Rounds   int                  `json:"rounds"`
		}{trainer.Labs, trainer.LabVariants, trainer.MaxLabRound})
	})
	mux.HandleFunc("GET /api/labs/{number}", func(w http.ResponseWriter, r *http.Request) {
		number, _ := strconv.Atoi(r.PathValue("number"))
		variant, _ := strconv.Atoi(r.URL.Query().Get("variant"))
		round, _ := strconv.Atoi(r.URL.Query().Get("round"))
		sheet, ok := trainer.MakeLabSheet(number, variant, round)
		if !ok {
			http.Error(w, "Нет такого комплекта лабораторной.", http.StatusNotFound)
			return
		}
		sendJSON(w, sheet)
	})
	mux.HandleFunc("POST /api/lab-check", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Number  int    `json:"number"`
			Variant int    `json:"variant"`
			Round   int    `json:"round"`
			ID      string `json:"id"`
			Answer  string `json:"answer"`
			Choice  *int   `json:"choice"`
		}
		if !readJSON(w, r, &input) {
			return
		}
		sheet, ok := trainer.MakeLabSheet(input.Number, input.Variant, input.Round)
		if !ok {
			http.Error(w, "Нет такого комплекта лабораторной.", http.StatusNotFound)
			return
		}
		if input.Choice != nil {
			for _, q := range sheet.Lab.Quiz {
				if q.ID != input.ID {
					continue
				}
				if *input.Choice < 0 || *input.Choice >= len(q.Options) {
					http.Error(w, "Выберите один из вариантов ответа.", http.StatusBadRequest)
					return
				}
				correct := q.Answer == *input.Choice
				message := "Попробуйте ещё раз."
				if correct {
					message = "Правильный ответ."
				}
				sendJSON(w, trainer.LabVerdict{Verdict: trainer.Verdict{Correct: correct, Message: message}, Explanation: q.Explanation})
				return
			}
		} else {
			for _, task := range sheet.Tasks {
				if task.ID == input.ID {
					sendJSON(w, grader.CheckLab(r.Context(), task, input.Answer))
					return
				}
			}
		}
		http.Error(w, "Задание не найдено.", http.StatusNotFound)
	})
	mux.HandleFunc("POST /api/exit", func(w http.ResponseWriter, r *http.Request) {
		var request struct{}
		if !readJSON(w, r, &request) {
			return
		}
		sendJSON(w, struct{}{})
		shutdown()
	})
	mux.Handle("GET /", http.FileServer(http.FS(files)))
	return mux
}

func readJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 510_000))
	dec.DisallowUnknownFields()
	if err := dec.Decode(target); err != nil {
		http.Error(w, "Некорректный запрос.", http.StatusBadRequest)
		return false
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		http.Error(w, "Некорректный запрос.", http.StatusBadRequest)
		return false
	}
	return true
}

func sendJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(value)
}
