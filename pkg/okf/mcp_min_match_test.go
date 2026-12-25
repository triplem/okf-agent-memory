package okf

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestMCPSearchSchemaAdvertisesMinMatch(t *testing.T) {
	for _, tool := range GetMCPTools() {
		if tool["name"] != "okf_search" {
			continue
		}
		props := tool["inputSchema"].(map[string]any)["properties"].(map[string]any)
		prop, ok := props["min_match"].(map[string]any)
		if !ok {
			t.Fatalf("okf_search inputSchema missing min_match: %v", props)
		}
		if prop["type"] != "number" || prop["minimum"] != 0.0 || prop["maximum"] != 1.0 {
			t.Fatalf("min_match schema = %v, want number from 0 to 1", prop)
		}
		return
	}
	t.Fatal("okf_search tool not found")
}

func TestMCPSearchMinMatch(t *testing.T) {
	bundleDir := filepath.Join(t.TempDir(), "knowledge")
	if err := os.MkdirAll(bundleDir, 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"index.md":   "---\nokf_version: \"0.3\"\n---\n# Root\n",
		"log.md":     "# Log\n",
		"auth.md":    "---\ntype: Decision\ntitle: JWT authentication\ndescription: Token validation for the API gateway\n---\n# JWT\n",
		"billing.md": "---\ntype: Fact\ntitle: Billing overview\ndescription: Invoices and the payment gateway\n---\n# Billing\n",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(bundleDir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	inputs := []string{
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"okf_search","arguments":{"query":"jwt gateway","scope":"project"}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"okf_search","arguments":{"query":"jwt gateway","scope":"project","min_match":1}}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"okf_search","arguments":{"query":"jwt gateway","scope":"project","min_match":1.5}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"okf_search","arguments":{"query":"jwt gateway","scope":"project","min_match":"high"}}}`,
	}
	responses := runMCPConversation(t, bundleDir, inputs)
	if len(responses) != len(inputs) {
		t.Fatalf("expected %d responses, got %d", len(inputs), len(responses))
	}

	ids := func(i int) []string {
		t.Helper()
		rMap, _ := responses[i].Result.(map[string]any)
		if rMap["isError"] == true {
			t.Fatalf("response %d is an error: %v", i+1, rMap)
		}
		text := rMap["content"].([]any)[0].(map[string]any)["text"].(string)
		var results []SearchResult
		if err := json.Unmarshal([]byte(text), &results); err != nil {
			t.Fatalf("response %d: %v", i+1, err)
		}
		var out []string
		for _, r := range results {
			out = append(out, r.ConceptID)
		}
		return out
	}

	if got := ids(0); !slices.Equal(got, []string{"auth", "billing"}) {
		t.Errorf("without min_match = %v, want [auth billing]", got)
	}
	if got := ids(1); !slices.Equal(got, []string{"auth"}) {
		t.Errorf("min_match 1 = %v, want [auth]", got)
	}
	for _, i := range []int{2, 3} {
		rMap, _ := responses[i].Result.(map[string]any)
		text := rMap["content"].([]any)[0].(map[string]any)["text"].(string)
		if rMap["isError"] != true || !strings.Contains(text, "min_match") {
			t.Errorf("response %d = %v, want a min_match error", i+1, rMap)
		}
	}
}
