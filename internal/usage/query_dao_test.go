package usage

import (
	"strings"
	"testing"
)

func TestBuildListQueryIncludesAccountEmail(t *testing.T) {
	t.Parallel()

	q := buildListQuery("WHERE 1=1")

	if !strings.Contains(q, "COALESCE(a.email, '') AS account_email") {
		t.Fatalf("query missing account_email projection: %s", q)
	}
	if !strings.Contains(q, "LEFT JOIN oai_accounts a ON a.id = u.account_id") {
		t.Fatalf("query missing account join: %s", q)
	}
}
