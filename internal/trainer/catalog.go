package trainer

import (
	"embed"
	"encoding/json"
	"fmt"
)

//go:embed content/*.json
var content embed.FS

type Task struct {
	ID          string   `json:"id"`
	Kind        string   `json:"kind"`
	Title       string   `json:"title"`
	Prompt      string   `json:"prompt"`
	Dataset     string   `json:"dataset,omitempty"`
	Output      []string `json:"output,omitempty"`
	Ordered     bool     `json:"ordered,omitempty"`
	Attrs       []string `json:"attrs,omitempty"`
	FDs         []FD     `json:"fds,omitempty"`
	Preserve    bool     `json:"preserve,omitempty"`
	Answer      string   `json:"answer,omitempty"`
	Explanation string   `json:"explanation,omitempty"`
	Source      string   `json:"source,omitempty"`
}

type FD struct {
	From []string `json:"from"`
	To   []string `json:"to"`
}

type Column struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

type Table struct {
	Name    string   `json:"name"`
	Columns []Column `json:"columns"`
	Rows    [][]any  `json:"rows"`
}

type Dataset struct {
	ID       string      `json:"id"`
	Tables   []Table     `json:"tables"`
	Variants [][][][]any `json:"variants,omitempty"`
}

type Catalog struct {
	Tasks    []Task    `json:"tasks"`
	Datasets []Dataset `json:"datasets"`
}

func Load() (Catalog, error) {
	var c Catalog
	for _, item := range []struct {
		file   string
		target any
	}{
		{"tasks", &c.Tasks}, {"datasets", &c.Datasets},
	} {
		data, err := content.ReadFile("content/" + item.file + ".json")
		if err != nil {
			return c, err
		}
		if err := json.Unmarshal(data, item.target); err != nil {
			return c, fmt.Errorf("%s: %w", item.file, err)
		}
	}
	return c, nil
}

func (c Catalog) Public() Catalog {
	tasks := append([]Task(nil), c.Tasks...)
	for i := range tasks {
		tasks[i].Answer = ""
		tasks[i].Explanation = ""
	}
	datasets := append([]Dataset(nil), c.Datasets...)
	for i := range datasets {
		datasets[i].Variants = nil
	}
	return Catalog{Tasks: tasks, Datasets: datasets}
}
