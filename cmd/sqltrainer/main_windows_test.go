package main

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"sqltrainer/internal/trainer"
)

func TestTicketStructureAndCatalog(t *testing.T) {
	c, err := trainer.Load()
	if err != nil {
		t.Fatal(err)
	}
	api := newAPI(&trainer.Grader{Catalog: c}, fstest.MapFS{}, func() {})
	recorder := httptest.NewRecorder()
	api.ServeHTTP(recorder, httptest.NewRequest("GET", "/api/catalog", nil))
	if recorder.Code != 200 {
		t.Fatal(recorder.Code)
	}
	if body := recorder.Body.String(); strings.Contains(body, `"answer":`) || strings.Contains(body, `"variants":`) || strings.Contains(body, `"explanation":`) {
		t.Fatal("каталог выдаёт решения или дополнительные наборы до проверки")
	}
	var response struct {
		trainer.Catalog
		Tickets []ticket
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	seen := make(map[string]bool)
	kinds := make(map[string]string)
	for _, task := range c.Tasks {
		kinds[task.ID] = task.Kind
	}
	for _, entry := range response.Tickets {
		if len(entry.Tasks) != 3 {
			t.Fatalf("билет %d: %v", entry.Number, entry.Tasks)
		}
		for i, kind := range []string{"ra", "sql", "bcnf"} {
			id := entry.Tasks[i]
			if kinds[id] != kind {
				t.Fatalf("билет %d, задание %d: %s", entry.Number, i+1, id)
			}
			seen[id] = true
		}
	}
	if len(seen) != len(c.Tasks) {
		t.Fatalf("в билетах покрыто %d/%d заданий", len(seen), len(c.Tasks))
	}
}

func TestStudyCatalogAndLabResponses(t *testing.T) {
	catalog, err := trainer.Load()
	if err != nil {
		t.Fatal(err)
	}
	taskKinds := make(map[string]string)
	for _, task := range catalog.Tasks {
		taskKinds[task.ID] = task.Kind
	}
	for _, entry := range controls {
		count := 0
		if len(entry.Tasks) != 10 {
			t.Fatalf("контрольная %d: %d задач", entry.Number, len(entry.Tasks))
		}
		for _, id := range entry.Tasks {
			kind, ok := taskKinds[id]
			if !ok || (kind == "bcnf" && entry.Number != len(controls)) {
				t.Fatalf("контрольная %d: %s", entry.Number, id)
			}
			if kind == "ra" {
				count++
			}
		}
		if count != 9 {
			t.Fatalf("контрольная %d содержит %d задач по РА", entry.Number, count)
		}
	}
	api := newAPI(&trainer.Grader{Catalog: catalog}, fstest.MapFS{}, func() {})
	get := httptest.NewRecorder()
	api.ServeHTTP(get, httptest.NewRequest("GET", "/api/labs/2?variant=3&round=2", nil))
	if get.Code != 200 || !strings.Contains(get.Body.String(), "ingredients") || strings.Contains(get.Body.String(), `"answer":`) {
		t.Fatalf("неверный ответ каталога ЛР: %s", get.Body)
	}
	request := httptest.NewRequest("POST", "/api/lab-check", strings.NewReader(`{"number":1,"variant":1,"round":1,"id":"connect","choice":1}`))
	check := httptest.NewRecorder()
	api.ServeHTTP(check, request)
	if check.Code != 200 || !strings.Contains(check.Body.String(), `"correct":true`) {
		t.Fatalf("верный ответ теста отклонён: %s", check.Body)
	}
}
