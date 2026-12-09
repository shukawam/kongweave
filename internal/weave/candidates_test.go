package weave

import (
	"fmt"
	"strings"
	"testing"
)

const candidateSentinel = "7777777"

func serviceTarget(name string) string {
	return Target{Kind: "plugins", Name: "cors", Scope: map[string]string{"service": name}}.String()
}

func corsServices(n int) string {
	var b strings.Builder
	b.WriteString("_format_version: \"3.0\"\nservices:\n")
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, " - name: svc-%02d\n   host: h.example.com\n   plugins:\n    - name: cors\n      config: {max_age: %s}\n", i, candidateSentinel)
	}
	return b.String()
}

func refuteValue(t *testing.T, err error) {
	t.Helper()
	if strings.Contains(err.Error(), candidateSentinel) {
		t.Fatalf("diagnostic leaked a configuration value: %q", err)
	}
}

func TestAmbiguousPatchListsCandidatesInSourceOrder(t *testing.T) {
	_, err := Load(fixture(t, "deck", corsServices(3), "patches:\n - op: remove\n   target: {kind: plugins, name: cors}\n"))
	want := "expected 1, actual 3; candidates: " + strings.Join([]string{serviceTarget("svc-01"), serviceTarget("svc-02"), serviceTarget("svc-03")}, ", ")
	assertError(t, err, want)
	refuteValue(t, err)
	if strings.Contains(err.Error(), " more") {
		t.Fatalf("unexpected overflow marker: %q", err)
	}
}

func TestCandidateListIsCapped(t *testing.T) {
	_, err := Load(fixture(t, "deck", corsServices(13), "patches:\n - op: remove\n   target: {kind: plugins, name: cors}\n"))
	assertError(t, err, "expected 1, actual 13; candidates: "+serviceTarget("svc-01")+", ")
	if !strings.HasSuffix(err.Error(), serviceTarget("svc-10")+", and 3 more") {
		t.Fatalf("cap or overflow count wrong: %q", err)
	}
	if strings.Contains(err.Error(), serviceTarget("svc-11")) {
		t.Fatalf("candidate beyond the cap listed: %q", err)
	}
	refuteValue(t, err)

	r := mustLoad(t, fixture(t, "deck", corsServices(10), ""))
	_, err = r.Explain(Target{Kind: "plugins", Name: "cors"}, "")
	assertError(t, err, "(including deleted resources); candidates: "+serviceTarget("svc-01"))
	if strings.Contains(err.Error(), " more") {
		t.Fatalf("exactly ten candidates must not report overflow: %q", err)
	}
}

func TestAmbiguousExplainIncludesDeletedCandidates(t *testing.T) {
	r := mustLoad(t, fixture(t, "deck", corsServices(3), "patches:\n - op: remove\n   target: {kind: plugins, name: cors, scope: {service: svc-02}}\n"))
	_, err := r.Explain(Target{Kind: "plugins", Name: "cors"}, "/config/max_age")
	want := "expected 1, actual 3 (including deleted resources); candidates: " + strings.Join([]string{serviceTarget("svc-01"), serviceTarget("svc-02"), serviceTarget("svc-03")}, ", ")
	assertError(t, err, want)
	refuteValue(t, err)
}

func TestExplainCandidatesFollowFirstAppearance(t *testing.T) {
	patch := "patches:\n - op: remove\n   target: {kind: plugins, name: cors, scope: {service: svc-01}}\n - op: merge\n   target: {kind: plugins, name: cors, scope: {service: svc-02}}\n   value: {config: {max_age: 1}}\n"
	r := mustLoad(t, fixture(t, "deck", corsServices(2), patch))
	_, err := r.Explain(Target{Kind: "plugins", Name: "cors"}, "")
	assertError(t, err, "candidates: "+serviceTarget("svc-01")+", "+serviceTarget("svc-02"))
	if strings.Count(err.Error(), serviceTarget("svc-02")) != 1 {
		t.Fatalf("identities must be deduplicated: %q", err)
	}
}

func TestAddConflictIncludesExistingIdentity(t *testing.T) {
	_, err := Load(fixture(t, "deck", deckBase, "patches:\n - op: add\n   target: {kind: services, name: api}\n   value: {name: api, host: other.example.com}\n"))
	assertError(t, err, "expected 0, actual 1; candidates: "+Target{Kind: "services", Name: "api", Scope: map[string]string{}}.String())
	if strings.Contains(err.Error(), "base.example.com") || strings.Contains(err.Error(), "other.example.com") || strings.Contains(err.Error(), "60000") {
		t.Fatalf("diagnostic leaked a configuration value: %q", err)
	}
}

func TestMissingTargetHasNoCandidates(t *testing.T) {
	_, err := Load(fixture(t, "deck", corsServices(2), "patches:\n - op: remove\n   target: {kind: plugins, name: missing}\n"))
	assertError(t, err, "expected 1, actual 0")
	if strings.Contains(err.Error(), "candidates") {
		t.Fatalf("unexpected candidates: %q", err)
	}
}
