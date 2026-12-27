package annotations

import (
	"errors"
	"testing"
)

func TestObservationClosureIsPerSubject(t *testing.T) {
	term := func(key string, person bool, parents ...string) Term {
		return Term{Key: key, Name: key, Dimension: "subject", Branch: "test", Person: person, Implies: parents}
	}
	v, err := NewVocabulary([]Term{term("scene", false), term("a", true, "b", "c"), term("b", true, "c"), term("c", true)}, "v1")
	if err != nil {
		t.Fatal(err)
	}
	links, err := v.Links(Document{Scene: []string{"scene"}, Subjects: []Subject{{1, "左", []string{"a", "c"}}, {2, "右", []string{"b"}}}})
	if err != nil || len(links) != 6 {
		t.Fatalf("links %v, %v", links, err)
	}
	expected := map[Link]bool{
		{0, "", "scene", false}: true, {1, "左", "a", false}: true, {1, "左", "c", false}: true, {1, "左", "b", true}: true,
		{2, "右", "b", false}: true, {2, "右", "c", true}: true,
	}
	for _, link := range links {
		if !expected[link] {
			t.Fatalf("unexpected link %v", link)
		}
		delete(expected, link)
	}
	for _, bad := range []Document{
		{Scene: []string{"a", "a"}}, {Scene: []string{"unknown"}},
		{Subjects: []Subject{{1, "左", []string{"a"}}, {1, "右", []string{"b"}}}},
		{Subjects: []Subject{{0, "左", []string{"a"}}}}, {Subjects: []Subject{{1, "上", []string{"a"}}}},
		{Subjects: []Subject{{1, "右", []string{"scene"}}}}, {Subjects: []Subject{{1, "右", nil}}},
	} {
		if _, err := v.Links(bad); !errors.Is(err, ErrInvalid) {
			t.Fatalf("accepted bad document %#v", bad)
		}
	}
	for _, bad := range [][]Term{
		{term("a", true, "a")}, {term("a", true, "b"), term("b", true, "a")}, {term("a", true, "missing")},
		{term("a", true), term("a", true)},
	} {
		if _, err := NewVocabulary(bad, "v"); !errors.Is(err, ErrInvalid) {
			t.Fatalf("accepted invalid vocabulary %#v", bad)
		}
	}
}
