package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestExitOnUpdate(t *testing.T) {
	cases := map[string]func(t *testing.T, path string){
		// What copying a new Mohtaat.app over the old one does.
		"replaced": func(t *testing.T, path string) {
			tmp := path + ".new"
			if err := os.WriteFile(tmp, []byte("new build"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(tmp, path); err != nil {
				t.Fatal(err)
			}
		},
		"rewritten": func(t *testing.T, path string) {
			if err := os.WriteFile(path, []byte("a longer new build"), 0o755); err != nil {
				t.Fatal(err)
			}
		},
		// Mohtaat.app moved to the Trash.
		"removed": func(t *testing.T, path string) {
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "mohtaatd")
			if err := os.WriteFile(path, []byte("old build"), 0o755); err != nil {
				t.Fatal(err)
			}
			changed := make(chan struct{})
			go exitOnUpdate(path, 10*time.Millisecond, func() { close(changed) })

			// Left alone, it stays.
			select {
			case <-changed:
				t.Fatal("reported a change that did not happen")
			case <-time.After(60 * time.Millisecond):
			}
			change(t, path)
			select {
			case <-changed:
			case <-time.After(2 * time.Second):
				t.Fatal("change not noticed")
			}
		})
	}
}
