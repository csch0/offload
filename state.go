package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"
)

// Entry is one offloaded folder.
type Entry struct {
	Link   string    `json:"link"`   // where the symlink lives, e.g. ~/.cache/foo
	Target string    `json:"target"` // where the data lives, e.g. /Volumes/SSD/.cache/foo
	Root   string    `json:"root"`   // the root the data was moved to
	Moved  time.Time `json:"moved"`
}

type State struct {
	Links []Entry `json:"links"`
}

// statePath returns $XDG_CONFIG_HOME/offload/links.json or ~/.config/offload/links.json.
func statePath() (string, error) {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "offload", "links.json"), nil
}

func loadState() (*State, error) {
	p, err := statePath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return &State{}, nil
	}
	if err != nil {
		return nil, err
	}
	var s State
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

// save writes the state atomically (temp file + rename).
func (s *State) save() error {
	p, err := statePath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

func (s *State) find(link string) int {
	for i, e := range s.Links {
		if e.Link == link {
			return i
		}
	}
	return -1
}

func (s *State) add(e Entry) {
	if i := s.find(e.Link); i >= 0 {
		s.Links[i] = e
		return
	}
	s.Links = append(s.Links, e)
}

func (s *State) remove(link string) {
	if i := s.find(link); i >= 0 {
		s.Links = append(s.Links[:i], s.Links[i+1:]...)
	}
}
