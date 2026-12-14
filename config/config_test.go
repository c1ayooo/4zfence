package fenceconfig

import (
	"strings"
	"testing"
	"time"
)

// The zero configuration is valid and means "no judge": every documented
// default applies on a copy, never on the caller's value.
func TestDefaultsFillTheDocumentedValuesWithoutMutatingTheInput(t *testing.T) {
	in := Config{Scope: []string{"  bash ", "", "http "}}
	out := in.Defaults()
	if out.Mode != "auto" || out.Timeout != "3s" || out.Concurrency != DefaultLLMConcurrency {
		t.Fatalf("defaults = mode %q timeout %q concurrency %d", out.Mode, out.Timeout, out.Concurrency)
	}
	if out.OnError != "" {
		t.Fatalf("on_error is only filled for llm/hybrid, got %q", out.OnError)
	}
	if got := strings.Join(out.Scope, "|"); got != "bash|http" {
		t.Fatalf("scope is not trimmed and de-emptied: %q", got)
	}
	if out.LLM.MaxTokens != DefaultLLMMaxTokens {
		t.Fatalf("llm.max_tokens default = %d", out.LLM.MaxTokens)
	}
	if in.Mode != "" || in.Timeout != "" || in.Concurrency != 0 || in.Scope[0] != "  bash " {
		t.Fatalf("the caller's configuration was mutated: %+v", in)
	}
	// A blank tool name is refused as written (scope is not normalised before
	// the check); the zero configuration itself is valid.
	if err := in.Validate(); err == nil {
		t.Fatal("a blank scope entry must be refused")
	}
	if err := (Config{}).Validate(); err != nil {
		t.Fatalf("the zero configuration must validate: %v", err)
	}
}

// Every refusal names its field, so an operator's file points at the key.
func TestValidateNamesTheRefusedField(t *testing.T) {
	llm := LLMConfig{BaseURL: "http://judge.local/v1", Model: "judge"}
	cases := []struct {
		name string
		in   Config
		want string
	}{
		{"unknown provider", Config{Provider: "magic"}, "fence provider 必须是"},
		{"unknown mode", Config{Mode: "strict"}, "fence mode 必须是"},
		{"empty tool name in scope", Config{Scope: []string{"bash", "  "}}, "fence scope 中的工具名不能为空"},
		{"allow prefixes outside safe mode", Config{Mode: "auto", AllowPrefixes: []string{"ls"}}, "仅在 mode=safe 时生效"},
		{"empty allow prefix", Config{Mode: "safe", AllowPrefixes: []string{" "}}, "不能包含空字符串前缀"},
		{"unknown on_error", Config{Provider: ProviderLLM, OnError: "ignore", LLM: llm}, "fence on_error 必须是"},
		{"on_error without an llm judge", Config{OnError: "block"}, "仅适用于 provider=llm 或 provider=hybrid"},
		{"zero timeout", Config{Timeout: "0s"}, "fence timeout 必须是正 duration"},
		{"negative timeout", Config{Timeout: "-1s"}, "fence timeout 必须是正 duration"},
		{"unparseable timeout", Config{Timeout: "soon"}, "fence timeout 必须是正 duration"},
		{"oversized concurrency", Config{Concurrency: 1025}, "fence concurrency 必须在 1 到 1024"},
		{"llm endpoint without an llm judge", Config{LLM: llm}, "fence.llm 仅在 provider=llm 或 provider=hybrid 时生效"},
		{"missing base_url", Config{Provider: ProviderLLM, LLM: LLMConfig{Model: "judge"}}, "fence.llm.base_url 是 provider=llm/hybrid 的必填项"},
		{"non-http base_url", Config{Provider: ProviderLLM, LLM: LLMConfig{BaseURL: "ftp://judge.local", Model: "judge"}}, "必须是 http(s) 地址"},
		{"missing model", Config{Provider: ProviderHybrid, LLM: LLMConfig{BaseURL: "http://judge.local/v1"}}, "fence.llm.model 是 provider=llm/hybrid 的必填项"},
		{"temperature above two", Config{Provider: ProviderLLM, LLM: LLMConfig{BaseURL: "http://judge.local/v1", Model: "judge", Temperature: 2.5}}, "fence.llm.temperature 必须在 0 到 2"},
		{"max_tokens too large", Config{Provider: ProviderLLM, LLM: LLMConfig{BaseURL: "http://judge.local/v1", Model: "judge", MaxTokens: 5000}}, "fence.llm.max_tokens 必须在 1 到 4096"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.in.Validate()
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Validate() = %v, want a reason containing %q", err, tc.want)
			}
		})
	}
	// A zero concurrency means the default, not a refusal.
	if err := (Config{Concurrency: 0}).Validate(); err != nil {
		t.Fatalf("zero concurrency reads as the default: %v", err)
	}
	for _, provider := range []string{ProviderLLM, ProviderHybrid} {
		in := Config{Provider: provider, OnError: "review", Scope: []string{"bash"}, LLM: llm}
		if err := in.Validate(); err != nil {
			t.Fatalf("a complete %s judge must validate: %v", provider, err)
		}
	}
	safe := Config{Mode: "safe", AllowPrefixes: []string{"ls ", "cat"}}
	if err := safe.Validate(); err != nil {
		t.Fatalf("a safe-mode allow list must validate: %v", err)
	}
}

func TestLLMTimeoutReadsTheConfiguredDuration(t *testing.T) {
	if d := (Config{}).LLMTimeout(); d != 3*time.Second {
		t.Fatalf("the default timeout = %v", d)
	}
	if d := (Config{Timeout: "1500ms"}).LLMTimeout(); d != 1500*time.Millisecond {
		t.Fatalf("a configured timeout = %v", d)
	}
}

// Older documents carried the judge knobs under guardrail. The move is
// in-memory only; the caller's save path is what writes it (已决 19).
func TestMigrateDocumentMovesTheLegacyJudgeKeys(t *testing.T) {
	guardrail := map[string]any{
		"mode": "safe", "on_error": "block", "shadow": true, "timeout": "5s",
		"scope": []any{"bash"}, "provider": "hybrid", "review_timeout": "2m",
	}
	doc := map[string]any{"guardrail": guardrail, "mcp": map[string]any{"servers": []any{}}}

	moved, note := MigrateDocument(doc)
	if !moved {
		t.Fatal("legacy keys were not reported as moved")
	}
	for _, key := range []string{"on_error", "shadow", "timeout", "scope", "provider"} {
		if !strings.Contains(note, key) {
			t.Fatalf("the note does not name %q: %q", key, note)
		}
	}
	fence, ok := doc["fence"].(map[string]any)
	if !ok {
		t.Fatal("the fence section was not created")
	}
	if fence["provider"] != "hybrid" || fence["on_error"] != "block" || fence["timeout"] != "5s" || fence["shadow"] != true {
		t.Fatalf("the judge knobs did not move: %+v", fence)
	}
	// provider/mode in their guardrail spelling name the approval queue and
	// stay there; so does a key this section never owned.
	for _, key := range []string{"mode", "review_timeout"} {
		if _, gone := guardrail[key]; !gone {
			t.Fatalf("guardrail.%s was taken away", key)
		}
	}
	if len(fence) != 5 {
		t.Fatalf("fence carries only the moved keys: %+v", fence)
	}
	if _, kept := doc["mcp"]; !kept {
		t.Fatal("an unrelated section was dropped")
	}
}

func TestMigrateDocumentLetsTheExistingFenceSectionWin(t *testing.T) {
	guardrail := map[string]any{"on_error": "block", "shadow": true}
	doc := map[string]any{
		"guardrail": guardrail,
		"fence":     map[string]any{"on_error": "allow", "provider": "llm"},
	}
	moved, _ := MigrateDocument(doc)
	if !moved {
		t.Fatal("the legacy keys were removed, so the move is reported")
	}
	fence := doc["fence"].(map[string]any)
	if fence["on_error"] != "allow" || fence["provider"] != "llm" || fence["shadow"] != true {
		t.Fatalf("an existing fence value was overwritten, or a free key was not moved in: %+v", fence)
	}
	if _, stillThere := guardrail["on_error"]; stillThere {
		t.Fatal("a conflicting legacy key must still be removed from guardrail")
	}
}

func TestMigrateDocumentLeavesDocumentsWithoutLegacyKeysAlone(t *testing.T) {
	cases := map[string]map[string]any{
		"no guardrail":                     {"fence": map[string]any{"provider": "jev"}},
		"guardrail is not a section":       {"guardrail": "safe"},
		"guardrail owns only its own keys": {"guardrail": map[string]any{"mode": "auto", "provider": "jev", "review_timeout": "1m"}},
	}
	for name, doc := range cases {
		before := len(doc)
		if moved, note := MigrateDocument(doc); moved || note != "" {
			t.Fatalf("%s: moved = %v, note = %q", name, moved, note)
		}
		if len(doc) != before {
			t.Fatalf("%s: the document changed", name)
		}
	}
	if moved, _ := MigrateDocument(nil); moved {
		t.Fatal("a nil document has nothing to move")
	}
}

func TestMigrateSectionsRewritesTheSectionMapInPlace(t *testing.T) {
	sections := map[string]map[string]any{
		"guardrail": {"mode": "auto", "timeout": "4s", "llm": map[string]any{"model": "judge"}},
		"fence":     nil,
		"search":    {"enabled": true},
	}
	moved, _ := MigrateSections(sections)
	if !moved {
		t.Fatal("legacy keys were not reported as moved")
	}
	fence := sections["fence"]
	if fence["timeout"] != "4s" {
		t.Fatalf("fence.timeout = %v", fence["timeout"])
	}
	if llm, ok := fence["llm"].(map[string]any); !ok || llm["model"] != "judge" {
		t.Fatalf("the nested llm section was not carried: %+v", fence["llm"])
	}
	if gr := sections["guardrail"]; gr["mode"] != "auto" {
		t.Fatalf("guardrail.mode = %v", gr["mode"])
	}
	if sections["search"]["enabled"] != true {
		t.Fatal("an unrelated section was dropped")
	}
	if moved, _ := MigrateSections(nil); moved {
		t.Fatal("a nil section map has nothing to move")
	}
}
