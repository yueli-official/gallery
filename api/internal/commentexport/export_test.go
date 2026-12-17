package commentexport

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestRecordPreservesThreadIdentityStatusAndUTC(t *testing.T) {
	instant := time.Date(2026, 7, 11, 8, 0, 0, 123000, time.FixedZone("test", 28800))
	for _, status := range []string{"pending", "approved", "spam", "trash"} {
		r := record{ResourceID: "019b1000-0000-7000-9000-000000000001", ResourceTitle: "示例", ID: "019b5000-0000-7000-9000-000000000002", ParentID: "019b5000-0000-7000-9000-000000000001", Content: "第一行\n第二行", Status: status, CreatedAt: instant, UpdatedAt: instant}
		var buf bytes.Buffer
		if err := r.encode(json.NewEncoder(&buf)); err != nil {
			t.Fatal(err)
		}
		if strings.Count(buf.String(), "\n") != 1 {
			t.Fatal("not one JSONL record")
		}
		var row map[string]string
		if err := json.Unmarshal(buf.Bytes(), &row); err != nil {
			t.Fatal(err)
		}
		if row["site"] != "gallery" || row["resourceType"] != "image" || row["resourceTitle"] != "示例" || row["id"] != "AZtQAAAAcACQAAAAAAAAAg" || row["resourceId"] != "AZsQAAAAcACQAAAAAAAAAQ" || row["parentId"] != "AZtQAAAAcACQAAAAAAAAAQ" || row["status"] != status || row["content"] != r.Content || row["createdAt"] != "2026-07-11T00:00:00.000123Z" || len(row) != 12 {
			t.Fatal("export differs from migration contract")
		}
	}
	bad := record{ID: "broken"}
	if err := bad.encode(json.NewEncoder(&bytes.Buffer{})); err == nil {
		t.Fatal("invalid source ID was exported")
	}
	bad = record{ID: "019b5000-0000-7000-9000-000000000002", ResourceID: "019b1000-0000-7000-9000-000000000001", UserKey: "private-subject"}
	if err := bad.encode(json.NewEncoder(&bytes.Buffer{})); err == nil {
		t.Fatal("private subject must not be exported as a public user key")
	}
}
