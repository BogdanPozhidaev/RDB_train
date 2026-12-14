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
