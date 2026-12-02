package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// viewIssueJSON is a populated Jira DC issue response: description, epic,
// greenhopper sprint string, one outward "blocks" link, one subtask, and two
// comments.
const viewIssueJSON = `{
  "key": "GAIA-123",
  "fields": {
    "summary": "Fix the flaky login test",
    "status": {"name": "In Progress"},
    "issuetype": {"name": "Bug"},
    "priority": {"name": "High"},
    "assignee": {"name": "jdoe", "displayName": "Jane Doe"},
    "reporter": {"name": "rroe"},
    "created": "2026-11-01T09:30:00.000+0000",
    "updated": "2026-11-02T10:00:00.000+0000",
    "labels": ["ci", "flaky"],
    "components": [{"name": "api"}, {"name": "web"}],
    "description": "h2. Steps\n* run {{make test}}",
    "customfield_10101": "GAIA-42",
    "customfield_10100": ["com.atlassian.greenhopper.service.sprint.Sprint@1a2b[id=5,rapidViewId=9,state=ACTIVE,name=Sprint 7,startDate=2026-11-01]"],
    "issuelinks": [
      {"type": {"name": "Blocks", "inward": "is blocked by", "outward": "blocks"},
       "outwardIssue": {"key": "GAIA-200", "fields": {"summary": "Release 1.0", "status": {"name": "Open"}}}}
    ],
    "subtasks": [
      {"key": "GAIA-124", "fields": {"summary": "Add retry", "status": {"name": "Done"}}}
    ],
    "comment": {"comments": [
      {"author": {"displayName": "Alice"}, "created": "2026-11-01T10:00:00.000+0000", "body": "First *comment*"},
      {"author": {"name": "bob"}, "created": "2026-11-01T11:00:00.000+0000", "body": "Second comment"}
    ]}
  }
}`

// newViewServer serves body for /rest/api/2/issue/<key>, recording the
// requested fields query.
func newViewServer(t *testing.T, body string, gotFields *string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if gotFields != nil {
				*gotFields = r.URL.Query().Get("fields")
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(body))
		}),
	)
	t.Cleanup(server.Close)
	return server
}

func TestViewCmdTextDefault(t *testing.T) {
	server := newViewServer(t, viewIssueJSON, nil)

	out, err := runDataCmd(t, newViewCmd(), server.URL, "GAIA-123")
	if err != nil {
		t.Fatalf("view returned error: %v", err)
	}
	if !strings.HasPrefix(out, "# GAIA-123: Fix the flaky login test\n") {
		t.Errorf("output does not start with title:\n%s", out)
	}
	for _, want := range []string{
		"- **Status:** In Progress",
		"- **Type:** Bug",
		"- **Priority:** High",
		"- **Assignee:** Jane Doe",
		"- **Reporter:** rroe",
		"- **Labels:** ci, flaky",
		"- **Components:** api, web",
		"- **Epic:** GAIA-42",
		"- **Sprints:** Sprint 7",
		"- **URL:** " + server.URL + "/browse/GAIA-123",
		"## Description\n\nh2. Steps\n* run {{make test}}\n",
		"## Links\n\n- blocks GAIA-200: Release 1.0 [Open]\n",
		"## Subtasks\n\n- GAIA-124: Add retry [Done]\n",
		"## Comments (2)\n",
		"### Alice — 2026-11-01T10:00:00Z\n\nFirst *comment*\n",
		"### bob — 2026-11-01T11:00:00Z\n\nSecond comment\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
	if strings.Index(out, "### Alice") > strings.Index(out, "### bob") {
		t.Errorf("comments out of order:\n%s", out)
	}
	if strings.HasPrefix(strings.TrimSpace(out), "{") {
		t.Errorf("default output should be Markdown, got JSON:\n%s", out)
	}
}

func TestViewCmdJSON(t *testing.T) {
	server := newViewServer(t, viewIssueJSON, nil)

	out, err := runDataCmd(t, newViewCmd(), server.URL, "GAIA-123", "--output", "json")
	if err != nil {
		t.Fatalf("view returned error: %v", err)
	}
	var got issueView
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("output is not valid issueView JSON: %v\n%s", err, out)
	}
	if got.Key != "GAIA-123" || got.Summary != "Fix the flaky login test" ||
		got.Status != "In Progress" || got.Type != "Bug" || got.Priority != "High" ||
		got.Assignee != "Jane Doe" || got.Reporter != "rroe" || got.Epic != "GAIA-42" {
		t.Errorf("unexpected core fields: %+v", got)
	}
	if got.URL != server.URL+"/browse/GAIA-123" {
		t.Errorf("url = %q", got.URL)
	}
	if got.Created != "2026-11-01T09:30:00Z" {
		t.Errorf("created = %q", got.Created)
	}
	if len(got.Comments) == 0 || got.Comments[0].Created != "2026-11-01T10:00:00Z" {
		t.Errorf("comment created not normalized to RFC 3339: %+v", got.Comments)
	}
	if !slices.Equal(got.Labels, []string{"ci", "flaky"}) ||
		!slices.Equal(got.Components, []string{"api", "web"}) ||
		!slices.Equal(got.Sprints, []string{"Sprint 7"}) {
		t.Errorf(
			"labels/components/sprints = %v / %v / %v",
			got.Labels,
			got.Components,
			got.Sprints,
		)
	}
	wantLink := issueViewLink{
		Type: "blocks", Direction: "outward", Key: "GAIA-200",
		Summary: "Release 1.0", Status: "Open",
	}
	if len(got.Links) != 1 || got.Links[0] != wantLink {
		t.Errorf("links = %+v", got.Links)
	}
	if len(got.Subtasks) != 1 ||
		got.Subtasks[0] != (issueViewIssue{Key: "GAIA-124", Summary: "Add retry", Status: "Done"}) {
		t.Errorf("subtasks = %+v", got.Subtasks)
	}
	if len(got.Comments) != 2 || got.Comments[0].Author != "Alice" ||
		got.Comments[0].Body != "First *comment*" || got.Comments[1].Author != "bob" {
		t.Errorf("comments = %+v", got.Comments)
	}
	if got.Description != "h2. Steps\n* run {{make test}}" {
		t.Errorf("description should be verbatim wiki markup, got %q", got.Description)
	}
}

// runViewWithEnv runs view like runDataCmd but with OUTPUT set, since
// runDataCmd clears the output env vars.
func runViewWithEnv(
	t *testing.T,
	serverURL, outputEnv string,
	extraArgs ...string,
) (string, error) {
	t.Helper()
	for _, k := range []string{
		"JIRA_OAUTH_REFRESH_TOKEN", "INPUT_OUTPUT",
		"EPIC_FIELD", "INPUT_EPIC_FIELD", "SPRINT_FIELD", "INPUT_SPRINT_FIELD",
	} {
		t.Setenv(k, "")
	}
	t.Setenv("OUTPUT", outputEnv)
	cmd := newViewCmd()
	cmd.SetArgs(append([]string{
		"--env-file", "", "--base-url", serverURL, "--insecure", "--token", "test-token",
	}, extraArgs...))
	var runErr error
	out := captureStdout(t, func() { runErr = cmd.Execute() })
	return out, runErr
}

func TestViewCmdOutputPrecedence(t *testing.T) {
	server := newViewServer(t, viewIssueJSON, nil)

	t.Run("env json without flag gives JSON", func(t *testing.T) {
		out, err := runViewWithEnv(t, server.URL, "json", "GAIA-123")
		if err != nil {
			t.Fatalf("view returned error: %v", err)
		}
		var got issueView
		if err := json.Unmarshal([]byte(out), &got); err != nil || got.Key != "GAIA-123" {
			t.Errorf("expected JSON output, got err=%v:\n%s", err, out)
		}
	})

	t.Run("flag text beats env json", func(t *testing.T) {
		out, err := runViewWithEnv(t, server.URL, "json", "GAIA-123", "--output", "text")
		if err != nil {
			t.Fatalf("view returned error: %v", err)
		}
		if !strings.HasPrefix(out, "# GAIA-123: ") {
			t.Errorf("expected Markdown output:\n%s", out)
		}
	})

	t.Run("flag default is text", func(t *testing.T) {
		if def := newViewCmd().Flags().Lookup(flagOutput).DefValue; def != outputText {
			t.Errorf("--output default = %q, want %q", def, outputText)
		}
	})
}

func TestViewCmdEmptyFields(t *testing.T) {
	server := newViewServer(
		t,
		`{"key":"GAIA-1","fields":{"summary":"bare","status":{"name":"Open"}}}`,
		nil,
	)

	out, err := runDataCmd(t, newViewCmd(), server.URL, "GAIA-1")
	if err != nil {
		t.Fatalf("view returned error: %v", err)
	}
	for _, want := range []string{"# GAIA-1: bare", "- **Assignee:** Unassigned", "_No description_"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
	for _, unwanted := range []string{"## Links", "## Subtasks", "## Comments", "**Epic:**", "**Sprints:**"} {
		if strings.Contains(out, unwanted) {
			t.Errorf("output should omit %q:\n%s", unwanted, out)
		}
	}

	out, err = runDataCmd(t, newViewCmd(), server.URL, "GAIA-1", "--output", "json")
	if err != nil {
		t.Fatalf("view json returned error: %v", err)
	}
	for _, want := range []string{`"labels": []`, `"links": []`, `"subtasks": []`, `"comments": []`, `"sprints": []`} {
		if !strings.Contains(out, want) {
			t.Errorf("JSON missing %s:\n%s", want, out)
		}
	}
}

func TestBuildIssueViewNilFields(t *testing.T) {
	server := newViewServer(t, `{"key":"GAIA-2"}`, nil)

	out, err := runDataCmd(t, newViewCmd(), server.URL, "GAIA-2")
	if err != nil {
		t.Fatalf("view returned error: %v", err)
	}
	if !strings.Contains(out, "# GAIA-2: ") || !strings.Contains(out, "_No description_") {
		t.Errorf("unexpected output:\n%s", out)
	}
}

func TestViewCmdArgs(t *testing.T) {
	for _, args := range [][]string{{}, {"A-1", "B-2"}} {
		cmd := newViewCmd()
		cmd.SetArgs(args)
		err := cmd.Execute()
		ce, ok := errors.AsType[*cliError](err)
		if !ok || ce.code != exitUsage {
			t.Fatalf("args %v: want usage cliError, got %v", args, err)
		}
		if !strings.Contains(ce.message, "exactly one issue key is required") {
			t.Errorf("args %v: message = %q", args, ce.message)
		}
	}
}

func TestViewCmdInvalidKey(t *testing.T) {
	for _, key := range []string{"", " ", "../myself", "GAIA-1?expand=x", "GAIA-1#x", "..", "A/B"} {
		cmd := newViewCmd()
		cmd.SetArgs([]string{key})
		err := cmd.Execute()
		ce, ok := errors.AsType[*cliError](err)
		if !ok || ce.code != exitUsage {
			t.Fatalf("key %q: want usage cliError, got %v", key, err)
		}
	}
}

func TestViewCmdNotFound(t *testing.T) {
	server := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"errorMessages":["Issue Does Not Exist"],"errors":{}}`))
		}),
	)
	defer server.Close()

	out, err := runDataCmd(t, newViewCmd(), server.URL, "GAIA-999999")
	if err == nil {
		t.Fatal("expected error for 404")
	}
	if !strings.Contains(err.Error(), "GAIA-999999") {
		t.Errorf("error should mention the key: %v", err)
	}
	if out != "" {
		t.Errorf("stdout should be empty on error, got %q", out)
	}
}

func TestViewCmdRequestedFields(t *testing.T) {
	var gotFields string
	server := newViewServer(t, viewIssueJSON, &gotFields)

	if _, err := runDataCmd(t, newViewCmd(), server.URL, "GAIA-123",
		"--epic-field", "customfield_1", "--sprint-field", "customfield_2"); err != nil {
		t.Fatalf("view returned error: %v", err)
	}
	want := "summary,status,issuetype,priority,assignee,reporter,created,updated," +
		"labels,components,description,issuelinks,subtasks,comment,customfield_1,customfield_2"
	if gotFields != want {
		t.Errorf("fields = %q, want %q", gotFields, want)
	}
}

func TestSprintNames(t *testing.T) {
	tests := []struct {
		name string
		in   any
		want []string
	}{
		{"nil", nil, []string{}},
		{
			"greenhopper",
			[]any{"x.Sprint@1[id=1,name=S1,state=CLOSED]", "x.Sprint@2[id=2,name=S2]"},
			[]string{"S1", "S2"},
		},
		{"object", []any{map[string]any{"id": 3.0, "name": "S3"}}, []string{"S3"}},
		{"raw fallback", []any{"weird"}, []string{"weird"}},
		{
			"name with comma",
			[]any{"x.Sprint@3[id=3,name=Sprint 7, Q3,state=ACTIVE]"},
			[]string{"Sprint 7, Q3"},
		},
		{"scalar", 42.0, []string{"42"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := sprintNames(tt.in); !slices.Equal(got, tt.want) {
				t.Errorf("sprintNames(%v) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}

func TestBrowseURL(t *testing.T) {
	tests := []struct {
		name, base, want string
	}{
		{"plain", "https://jira.example.com", "https://jira.example.com/browse/GAIA-1"},
		{"trailing slash", "https://jira.example.com/", "https://jira.example.com/browse/GAIA-1"},
		{"context path", "https://example.com/jira/", "https://example.com/jira/browse/GAIA-1"},
		{
			"userinfo stripped",
			"https://user:s3cret@jira.example.com",
			"https://jira.example.com/browse/GAIA-1",
		},
		{
			"query and fragment stripped",
			"https://jira.example.com/jira?x=1#frag",
			"https://jira.example.com/jira/browse/GAIA-1",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := browseURL(tt.base, "GAIA-1"); got != tt.want {
				t.Errorf("browseURL(%q) = %q, want %q", tt.base, got, tt.want)
			}
		})
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

func TestRenderIssueMarkdownWriteError(t *testing.T) {
	err := renderIssueMarkdown(failingWriter{}, issueView{Key: "GAIA-1"})
	if err == nil || !strings.Contains(err.Error(), "disk full") {
		t.Errorf("want write error, got %v", err)
	}
}
