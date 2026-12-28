package chatstore

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"kiki-llm-gatewayd/internal/filelock"
)

var (
	ErrInvalid  = errors.New("invalid chat session request")
	ErrMissing  = errors.New("chat session not found")
	ErrConflict = errors.New("chat session changed; reload before editing")
	ErrCapacity = errors.New("chat session storage limit reached")
	idPattern   = regexp.MustCompile("^[a-f0-9]{32}$")
)

const maxSessionBytes = 2 << 20
const maxSessions = 256

type Turn struct {
	ID     string `json:"id"`
	Prompt string `json:"prompt"`
	Answer string `json:"answer"`
	State  string `json:"state"`
}

type Summary struct {
	ID       string    `json:"id"`
	Title    string    `json:"title"`
	Model    string    `json:"model"`
	File     string    `json:"file"`
	Updated  time.Time `json:"updated"`
	Revision int       `json:"revision"`
}

type Session struct {
	Summary
	Turns []Turn `json:"turns"`
}

type Store struct {
	mu    sync.Mutex
	root  string
	owner *os.File
}

func Open(root string) (*Store, error) {
	if err := os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	owner, err := os.OpenFile(filepath.Join(abs, ".chat.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = filelock.Lock(owner); err != nil {
		owner.Close()
		return nil, fmt.Errorf("chat directory already in use: %w", err)
	}
	return &Store{root: abs, owner: owner}, nil
}

func (s *Store) Close() error { return s.owner.Close() }

func validText(value string, max int) bool {
	return strings.TrimSpace(value) != "" && len(value) <= max && utf8.ValidString(value)
}

func (s *Store) read(id string) (Session, error) {
	var session Session
	if !idPattern.MatchString(id) {
		return session, ErrInvalid
	}
	data, err := os.ReadFile(filepath.Join(s.root, id+".json"))
	if errors.Is(err, os.ErrNotExist) {
		return session, ErrMissing
	}
	if err != nil {
		return session, err
	}
	if len(data) > maxSessionBytes {
		return session, ErrCapacity
	}
	if err = json.Unmarshal(data, &session); err != nil {
		return session, err
	}
	if session.ID != id {
		return session, fmt.Errorf("chat session ID mismatch")
	}
	return session, nil
}

func (s *Store) write(session Session) error {
	data, err := json.Marshal(session)
	if err != nil {
		return err
	}
	if len(data) > maxSessionBytes {
		return ErrCapacity
	}
	file, err := os.CreateTemp(s.root, ".chat-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(data)
	if err == nil {
		err = file.Sync()
	}
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(file.Name(), filepath.Join(s.root, session.ID+".json"))
}

func (s *Store) list() ([]Summary, error) {
	entries, err := os.ReadDir(s.root)
	if err != nil {
		return nil, err
	}
	out := make([]Summary, 0)
	for _, entry := range entries {
		id := strings.TrimSuffix(entry.Name(), ".json")
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") || !idPattern.MatchString(id) {
			continue
		}
		session, err := s.read(id)
		if err != nil {
			return nil, err
		}
		out = append(out, session.Summary)
	}
	slices.SortFunc(out, func(a, b Summary) int { return b.Updated.Compare(a.Updated) })
	return out, nil
}

func (s *Store) List() ([]Summary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.list()
}

func (s *Store) Get(id string) (Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.read(id)
}

func (s *Store) Create(title, model, file string) (Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !validText(title, 256) || !validText(model, 128) || !validText(file, 256) {
		return Session{}, ErrInvalid
	}
	all, err := s.list()
	if err != nil {
		return Session{}, err
	}
	if len(all) >= maxSessions {
		return Session{}, ErrCapacity
	}
	var random [16]byte
	if _, err = rand.Read(random[:]); err != nil {
		return Session{}, err
	}
	session := Session{Summary: Summary{ID: hex.EncodeToString(random[:]), Title: title, Model: model, File: file, Updated: time.Now().UTC(), Revision: 1}, Turns: []Turn{}}
	return session, s.write(session)
}

func (s *Store) Append(id string, revision int, turn Turn) (Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !idPattern.MatchString(turn.ID) || !validText(turn.Prompt, 128<<10) || len(turn.Answer) > 1<<20 || !utf8.ValidString(turn.Answer) || (turn.State != "complete" && turn.State != "interrupted") {
		return Session{}, ErrInvalid
	}
	session, err := s.read(id)
	if err != nil {
		return session, err
	}
	for _, existing := range session.Turns {
		if existing.ID == turn.ID {
			if existing == turn {
				return session, nil
			}
			return session, ErrConflict
		}
	}
	if session.Revision != revision {
		return session, ErrConflict
	}
	session.Turns = append(session.Turns, turn)
	session.Revision++
	session.Updated = time.Now().UTC()
	return session, s.write(session)
}

func (s *Store) Rename(id string, revision int, title string) (Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !validText(title, 256) {
		return Session{}, ErrInvalid
	}
	session, err := s.read(id)
	if err != nil {
		return session, err
	}
	if session.Revision != revision {
		return session, ErrConflict
	}
	session.Title = title
	session.Updated = time.Now().UTC()
	session.Revision++
	return session, s.write(session)
}

func (s *Store) Delete(id string, revision int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	session, err := s.read(id)
	if err != nil {
		return err
	}
	if session.Revision != revision {
		return ErrConflict
	}
	return os.Remove(filepath.Join(s.root, id+".json"))
}
