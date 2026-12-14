package galleryauthz

import (
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/yueli-official/foundation/go/authorization"
)

func TestCatalogV5MigrationMatchesCompiledDefinition(t *testing.T) {
	catalog := authorization.MustCompile(Definition())
	migration, err := os.ReadFile("../../manifest/sql/migrations/0031_authorization_images_v5.up.sql")
	if err != nil {
		t.Fatalf("read catalog migration: %v", err)
	}
	text := string(migration)
	if !strings.Contains(text, "catalog_version = "+strconv.FormatUint(uint64(catalog.Version()), 10)) {
		t.Fatalf("catalog migration does not install version %d", catalog.Version())
	}
	if !strings.Contains(text, "catalog_digest = '"+catalog.Digest()+"'") {
		t.Fatalf("catalog migration does not install compiled digest %q", catalog.Digest())
	}
	// The v4 migration owns the existing authenticated-user bindings.
	bindings, err := os.ReadFile("../../manifest/sql/migrations/0012_authorization_personal_tokens_v4.up.sql")
	if err != nil {
		t.Fatalf("read personal-token migration: %v", err)
	}
	for _, capability := range []authorization.CapabilityKey{
		CapabilitySubmissionCreate, CapabilitySubmissionReadOwn, CapabilitySubmissionWithdraw,
		CapabilityFavoriteRead, CapabilityFavoriteManage, CapabilityCommentCreate,
	} {
		if !strings.Contains(string(bindings), string(capability)) {
			t.Fatalf("catalog migration does not bind %q", capability)
		}
		if strings.Contains(text, string(capability)) {
			t.Fatalf("catalog migration changes authenticated-user capability %q", capability)
		}
	}
}
