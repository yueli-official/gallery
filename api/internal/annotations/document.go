// Package annotations keeps scene and person observations separate from
// ordinary classification assignments and derives their searchable closure.
package annotations

import (
	"errors"
	"fmt"
	"sort"
)

var ErrInvalid = errors.New("invalid gallery annotations")
var ErrConflict = errors.New("annotation version conflict")

type Term struct {
	Key        string   `json:"key"`
	Name       string   `json:"name"`
	Dimension  string   `json:"dimension"`
	Branch     string   `json:"branch"`
	Aliases    []string `json:"aliases"`
	Implies    []string `json:"implies"`
	Definition string   `json:"definition"`
	Person     bool     `json:"person"`
	Group      string   `json:"displayGroup"`
	Tier       int      `json:"tier"`
	Ordinal    int      `json:"ordinal"`
	ValueID    string   `json:"valueId"`
	ValueSlug  string   `json:"valueSlug"`
}

type Vocabulary struct {
	Version string
	Terms   map[string]Term
	closure map[string][]string
}

type Subject struct {
	Slot     int      `json:"slot"`
	Position string   `json:"position"`
	Observed []string `json:"observedKeys"`
}

type Document struct {
	Scene    []string  `json:"sceneObservedKeys"`
	Subjects []Subject `json:"partialSubjectDetails"`
}

type Link struct {
	Slot     int    `json:"slot"`
	Position string `json:"position"`
	Key      string `json:"key"`
	Inferred bool   `json:"inferred"`
}

func NewVocabulary(terms []Term, version string) (*Vocabulary, error) {
	v := &Vocabulary{Version: version, Terms: make(map[string]Term, len(terms)), closure: make(map[string][]string)}
	names := map[string]bool{}
	for _, t := range terms {
		if t.Key == "" || t.Name == "" || t.Dimension == "" || t.Branch == "" || names[t.Name] || v.Terms[t.Key].Key != "" {
			return nil, fmt.Errorf("%w: missing or duplicate vocabulary entry", ErrInvalid)
		}
		names[t.Name] = true
		v.Terms[t.Key] = t
	}
	visiting := map[string]bool{}
	var visit func(string) error
	visit = func(key string) error {
		if _, done := v.closure[key]; done {
			return nil
		}
		t, ok := v.Terms[key]
		if !ok || visiting[key] {
			return fmt.Errorf("%w: unknown or cyclic implication at %s", ErrInvalid, key)
		}
		visiting[key] = true
		all := map[string]bool{}
		for _, parent := range t.Implies {
			if err := visit(parent); err != nil {
				return err
			}
			all[parent] = true
			for _, ancestor := range v.closure[parent] {
				all[ancestor] = true
			}
		}
		v.closure[key] = sortedKeys(all)
		delete(visiting, key)
		return nil
	}
	for key := range v.Terms {
		if err := visit(key); err != nil {
			return nil, err
		}
	}
	return v, nil
}

func sortedKeys(set map[string]bool) []string {
	result := make([]string, 0, len(set))
	for key := range set {
		result = append(result, key)
	}
	sort.Strings(result)
	return result
}

// Derive works per slot. A direct observation takes precedence over the same
// implication, even when multiple paths in the vocabulary lead to it.
func (v *Vocabulary) Derive(keys []string) ([]string, error) {
	direct, derived := map[string]bool{}, map[string]bool{}
	for _, key := range keys {
		if _, ok := v.Terms[key]; !ok || direct[key] {
			return nil, ErrInvalid
		}
		direct[key] = true
		for _, parent := range v.closure[key] {
			derived[parent] = true
		}
	}
	for key := range direct {
		delete(derived, key)
	}
	return sortedKeys(derived), nil
}

func (v *Vocabulary) Links(doc Document) ([]Link, error) {
	var links []Link
	seen := map[int]bool{}
	for _, subject := range append([]Subject{{Observed: doc.Scene}}, doc.Subjects...) {
		if seen[subject.Slot] || subject.Slot < 0 || subject.Slot > 32 || len(subject.Observed) > len(v.Terms) {
			return nil, ErrInvalid
		}
		seen[subject.Slot] = true
		if subject.Slot > 0 {
			switch subject.Position {
			case "主位", "左", "右", "前", "后", "中":
			default:
				return nil, ErrInvalid
			}
			if len(subject.Observed) == 0 {
				return nil, ErrInvalid
			}
		}
		derived, err := v.Derive(subject.Observed)
		if err != nil {
			return nil, err
		}
		for _, key := range subject.Observed {
			if subject.Slot > 0 && !v.Terms[key].Person {
				return nil, ErrInvalid
			}
			links = append(links, Link{subject.Slot, subject.Position, key, false})
		}
		for _, key := range derived {
			links = append(links, Link{subject.Slot, subject.Position, key, true})
		}
	}
	return links, nil
}
