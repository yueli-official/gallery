// Package annotationimport reads the signed-off local export. It never extracts
// files, executes bundled tools, or reads model candidates into public labels.
package annotationimport

import (
	"archive/zip"
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/yueli-official/gallery/api/internal/annotations"
	"github.com/yueli-official/gallery/api/internal/gallery"
)

type Archive struct {
	Digest                           string
	Dataset                          string
	Vocabulary                       *annotations.Vocabulary
	Entries                          []Entry
	Subjects, Direct, Inferred, Used int
}

type Entry struct {
	ID            string
	PublicID      string
	AssetID       string
	UpdatedAt     string
	Width, Height int
	Preview       string
	Review        bool
	Source        string
	Document      annotations.Document
}

type manifest struct {
	Schema, Dataset, Status, Method, ArchiveRoot               string
	Images, Subjects, DirectLinks, DerivedOnlyLinks, UsedTerms int
	Files                                                      map[string]struct {
		Bytes  int64
		SHA256 string
	}
}

var termKey = regexp.MustCompile(`^ylf-[0-9]{4}$`)
var sha = regexp.MustCompile(`^[0-9a-f]{64}$`)

func digest(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }

func Read(filename, expected string) (*Archive, error) {
	file, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	h := sha256.New()
	size, err := io.Copy(h, io.LimitReader(file, 128<<20+1))
	if err != nil || size > 128<<20 {
		return nil, errors.New("cannot read annotation archive within 128 MiB")
	}
	sum := hex.EncodeToString(h.Sum(nil))
	if !sha.MatchString(expected) || sum != expected {
		return nil, errors.New("annotation archive SHA-256 mismatch")
	}
	z, err := zip.NewReader(file, size)
	if err != nil {
		return nil, err
	}
	files := map[string][]byte{}
	root := ""
	var total uint64
	for _, f := range z.File {
		if f.FileInfo().IsDir() {
			continue
		}
		dir, name, ok := strings.Cut(f.Name, "/")
		if root == "" {
			root = dir
		}
		if !ok || dir != root || name == "" || path.Clean(name) != name || strings.HasPrefix(name, "../") || files[name] != nil {
			return nil, errors.New("invalid archive layout")
		}
		if f.UncompressedSize64 > 64<<20 || total+f.UncompressedSize64 > 256<<20 {
			return nil, errors.New("archive contents too large")
		}
		total += f.UncompressedSize64
		stream, err := f.Open()
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(io.LimitReader(stream, int64(f.UncompressedSize64)+1))
		stream.Close()
		if err != nil || uint64(len(data)) != f.UncompressedSize64 {
			return nil, errors.New("invalid compressed file")
		}
		files[name] = data
	}
	var m manifest
	if json.Unmarshal(files["manifest.json"], &m) != nil || m.Schema != "yl-gallery-annotations/2" || m.Status != "local_final" || m.ArchiveRoot != root || m.Dataset == "" || len(m.Files) != len(files)-1 {
		return nil, errors.New("invalid final annotation manifest")
	}
	for name, item := range m.Files {
		b, ok := files[name]
		if !ok || name == "manifest.json" || int64(len(b)) != item.Bytes || digest(b) != item.SHA256 {
			return nil, errors.New("annotation manifest verification failed")
		}
	}
	terms, err := vocabulary(files)
	if err != nil {
		return nil, err
	}
	reviewRows, err := table(files["review/重点复核.csv"])
	if err != nil {
		return nil, err
	}
	reviews := map[string]bool{}
	for _, row := range reviewRows {
		reviews[row["id"]] = true
	}
	a := &Archive{Digest: sum, Dataset: m.Dataset}
	data := files["exports/image_tags.jsonl"]
	person := map[string]bool{}
	if err := a.readEntries(data, reviews, person, m); err != nil {
		return nil, err
	}
	for i := range terms {
		terms[i].Person = person[terms[i].Key]
	}
	version := digest([]byte(digest(files["data/vocabulary.csv"]) + digest(files["data/filter_choices.csv"])))
	a.Vocabulary, err = annotations.NewVocabulary(terms, version)
	if err != nil {
		return nil, err
	}
	if err := a.checkLinks(data, m); err != nil {
		return nil, err
	}
	return a, nil
}

func table(raw []byte) ([]map[string]string, error) {
	reader := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf})))
	header, err := reader.Read()
	if err != nil {
		return nil, err
	}
	var rows []map[string]string
	for {
		row, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		values := map[string]string{}
		for i, col := range header {
			values[strings.TrimSpace(col)] = strings.TrimSpace(row[i])
		}
		rows = append(rows, values)
	}
	return rows, nil
}

func list(value string) []string {
	if value == "" {
		return []string{}
	}
	return strings.Split(value, "|")
}

func vocabulary(files map[string][]byte) ([]annotations.Term, error) {
	rows, err := table(files["data/vocabulary.csv"])
	if err != nil {
		return nil, err
	}
	choices, err := table(files["data/filter_choices.csv"])
	if err != nil {
		return nil, err
	}
	type choice struct {
		name        string
		tier, order int
	}
	selected := map[string]choice{}
	for i, row := range choices {
		tier := map[string]int{"优先展示": 1, "展开筛选": 2}[row["层次建议"]]
		if tier == 0 || row["组名"] == "" {
			return nil, errors.New("invalid filter group")
		}
		for j, key := range list(row["词键"]) {
			if _, ok := selected[key]; ok {
				return nil, errors.New("duplicate recommendation")
			}
			selected[key] = choice{row["组名"], tier, i*100 + j}
		}
	}
	terms := make([]annotations.Term, 0, len(rows))
	for i, row := range rows {
		key := row["key"]
		if !termKey.MatchString(key) {
			return nil, errors.New("invalid vocabulary key")
		}
		t := annotations.Term{Key: key, Name: row["name"], Dimension: row["dimension"], Branch: row["branch"],
			Aliases: list(row["aliases"]), Implies: list(row["implies"]), Definition: row["scope"],
			Group: row["dimension"] + " · " + row["branch"], Tier: 3, Ordinal: i, ValueSlug: row["site_slug"]}
		if row["site_value_id"] != "" {
			id, err := gallery.DatabaseID(row["site_value_id"])
			if err != nil || t.ValueSlug == "" {
				return nil, errors.New("invalid site mapping")
			}
			t.ValueID = id
		}
		if c, ok := selected[key]; ok {
			t.Group, t.Tier, t.Ordinal = c.name, c.tier, c.order
			if t.ValueID == "" {
				t.ValueSlug = key
			}
			delete(selected, key)
		}
		terms = append(terms, t)
	}
	if len(selected) > 0 || len(terms) == 0 {
		return nil, errors.New("unresolved filter vocabulary")
	}
	return terms, nil
}

func (a *Archive) readEntries(data []byte, reviews, person map[string]bool, m manifest) error {
	seen, assets, public := map[string]bool{}, map[string]bool{}, map[string]bool{}
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		var row struct {
			Schema, Status, Method, ID, PublicID, AssetID, UpdatedAt, ReviewedAt string
			Width, Height                                                        int
			Metrics                                                              struct {
				ID, Rendition, PreviewSHA256 string
				Width, Height                int
			}
			annotations.Document
		}
		if err := json.Unmarshal(scanner.Bytes(), &row); err != nil {
			return err
		}
		id, err := gallery.DatabaseID(row.ID)
		asset, assetErr := gallery.DatabaseID(row.AssetID)
		if err != nil || assetErr != nil || seen[id] || assets[asset] || public[row.PublicID] || len(row.PublicID) != 8 ||
			row.Schema != "yl-image-tags/2" || row.Method != m.Method || row.Status != "local_final" || row.UpdatedAt == "" ||
			row.Metrics.Rendition != "masonry-sm" || row.Metrics.ID != row.ID || !sha.MatchString(row.Metrics.PreviewSHA256) ||
			row.Width <= 0 || row.Height <= 0 || row.Width != row.Metrics.Width || row.Height != row.Metrics.Height {
			return fmt.Errorf("invalid or duplicate image at line %d", len(a.Entries)+1)
		}
		seen[id], assets[asset], public[row.PublicID] = true, true, true
		a.Entries = append(a.Entries, Entry{ID: id, PublicID: row.PublicID, AssetID: asset, UpdatedAt: row.UpdatedAt, Width: row.Width, Height: row.Height,
			Preview: row.Metrics.PreviewSHA256, Source: m.Dataset + "/" + row.Method + "/" + row.ReviewedAt, Review: reviews[row.ID], Document: row.Document})
		delete(reviews, row.ID)
		a.Subjects += len(row.Document.Subjects)
		for _, s := range row.Document.Subjects {
			for _, k := range s.Observed {
				person[k] = true
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	if len(reviews) > 0 || len(a.Entries) != m.Images || m.Images == 0 || a.Subjects != m.Subjects {
		return errors.New("annotation item counts do not match manifest")
	}
	return nil
}

func (a *Archive) checkLinks(data []byte, m manifest) error {
	used := map[string]bool{}
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for i := 0; scanner.Scan(); i++ {
		doc := a.Entries[i].Document
		var row struct {
			Observed []string `json:"observedKeys"`
			Inferred []string `json:"inferredKeys"`
			Subjects []struct {
				Inferred []string `json:"inferredKeys"`
			} `json:"partialSubjectDetails"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &row); err != nil {
			return err
		}
		observed := map[string]bool{}
		for _, key := range doc.Scene {
			observed[key] = true
		}
		for j, s := range doc.Subjects {
			for _, key := range s.Observed {
				observed[key] = true
			}
			derived, err := a.Vocabulary.Derive(s.Observed)
			slices.Sort(row.Subjects[j].Inferred)
			if err != nil || !slices.Equal(derived, row.Subjects[j].Inferred) {
				return fmt.Errorf("subject mismatch at line %d", i+1)
			}
			for _, key := range derived {
				t := a.Vocabulary.Terms[key]
				t.Person = true
				a.Vocabulary.Terms[key] = t
			}
		}
		derived, err := a.Vocabulary.Derive(row.Observed)
		slices.Sort(row.Inferred)
		if err != nil || !slices.Equal(derived, row.Inferred) || len(observed) != len(row.Observed) {
			return fmt.Errorf("image mismatch at line %d", i+1)
		}
		for _, key := range row.Observed {
			if !observed[key] {
				return errors.New("scene and person observations do not match image")
			}
			used[key] = true
		}
		for _, key := range derived {
			used[key] = true
		}
		if _, err := a.Vocabulary.Links(doc); err != nil {
			return fmt.Errorf("invalid slots at line %d: %w", i+1, err)
		}
		a.Direct += len(row.Observed)
		a.Inferred += len(row.Inferred)
	}
	a.Used = len(used)
	if a.Direct != m.DirectLinks || a.Inferred != m.DerivedOnlyLinks || a.Used != m.UsedTerms {
		return errors.New("annotation link counts do not match manifest")
	}
	return scanner.Err()
}
