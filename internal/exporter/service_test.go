package exporter

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestWriteSnapshotSimklProfileUsesBareShape(t *testing.T) {
	directory := t.TempDir()
	payload := map[string][]map[string]any{
		"movies": {
			{
				"status":             "completed",
				"next_to_watch_info": map[string]any{"title": "ignored"},
				"movie":              map[string]any{"title": "Movie"},
			},
		},
		"shows": {
			{
				"status": "watching",
				"show":   map[string]any{"title": "Show"},
				"seasons": []any{
					map[string]any{
						"number": 1.0,
						"episodes": []any{
							map[string]any{
								"number":     2.0,
								"watched_at": "2026-04-06T12:00:00Z",
								"runtime":    42.0,
								"ids":        map[string]any{"tvdb_id": 123.0},
							},
						},
					},
				},
			},
		},
		"anime": {},
	}

	service := NewService()
	result, err := service.WriteSnapshot(Request{
		Profile:             ProfileSimkl,
		Types:               []string{"movies", "shows", "anime"},
		ExportDirectory:     directory,
		OutputFormat:        FormatCSV,
		Grouping:            GroupingSeparate,
		IncludeEpisodeFiles: true,
	}, payload, nil)
	if err != nil {
		t.Fatalf("WriteSnapshot returned error: %v", err)
	}

	if len(result.Files) != 1 {
		t.Fatalf("expected 1 written file, got %d", len(result.Files))
	}
	path := filepath.Join(directory, "SimklBackup", "watchlists.json")
	if result.Files[0].Path != path {
		t.Fatalf("expected %q, got %q", path, result.Files[0].Path)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read compat file: %v", err)
	}

	var document map[string]json.RawMessage
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatalf("failed to parse compat file: %v", err)
	}
	if len(document) != 3 {
		t.Fatalf("expected exactly movies/shows/anime keys, got %v", keysOf(document))
	}
	for _, key := range []string{"movies", "shows", "anime"} {
		if _, ok := document[key]; !ok {
			t.Fatalf("missing top-level key %q in %v", key, keysOf(document))
		}
	}

	var shows []map[string]any
	if err := json.Unmarshal(document["shows"], &shows); err != nil {
		t.Fatalf("failed to parse shows: %v", err)
	}
	if len(shows) != 1 {
		t.Fatalf("expected 1 show, got %d", len(shows))
	}
	if _, ok := shows[0]["next_to_watch_info"]; ok {
		t.Fatal("expected next_to_watch_info to be stripped")
	}

	seasons := shows[0]["seasons"].([]any)
	episodes := seasons[0].(map[string]any)["episodes"].([]any)
	episode := episodes[0].(map[string]any)
	if len(episode) != 2 {
		t.Fatalf("expected only number and watched_at, got %#v", episode)
	}
	if episode["number"] != 2.0 || episode["watched_at"] != "2026-04-06T12:00:00Z" {
		t.Fatalf("unexpected episode object: %#v", episode)
	}

	var anime []map[string]any
	if err := json.Unmarshal(document["anime"], &anime); err != nil {
		t.Fatalf("failed to parse anime: %v", err)
	}
	if len(anime) != 0 {
		t.Fatalf("expected an empty anime array, got %#v", anime)
	}
}

func keysOf(values map[string]json.RawMessage) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	return keys
}
