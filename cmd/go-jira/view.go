package main

import (
	"fmt"
	"io"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/appleboy/go-jira/pkg/util"

	jira "github.com/andygrunwald/go-jira"
	"github.com/spf13/cobra"
)

// viewBaseFields is the static part of the field selection `view` requests.
// The configurable epic and sprint custom field IDs are appended at runtime in
// viewFields so --epic-field / --sprint-field overrides apply.
var viewBaseFields = []string{
	"summary",
	"status",
	"issuetype",
	"priority",
	"assignee",
	"reporter",
	"created",
	"updated",
	"labels",
	"components",
	"description",
	"issuelinks",
	"subtasks",
	"comment",
}

// issueView is the stable, purpose-built representation of one issue emitted
// by `view --output json`. It is the contract agents consume, so it is kept
// independent of the raw jira.Issue shape. Slices are always non-nil so they
// encode as [] rather than null.
type issueView struct {
	Key         string             `json:"key"`
	URL         string             `json:"url"`
	Summary     string             `json:"summary"`
	Type        string             `json:"type"`
	Status      string             `json:"status"`
	Priority    string             `json:"priority"`
	Assignee    string             `json:"assignee"`
	Reporter    string             `json:"reporter"`
	Created     string             `json:"created"`
	Updated     string             `json:"updated"`
	Labels      []string           `json:"labels"`
	Components  []string           `json:"components"`
	Epic        string             `json:"epic"`
	Sprints     []string           `json:"sprints"`
	Description string             `json:"description"`
	Links       []issueViewLink    `json:"links"`
	Subtasks    []issueViewIssue   `json:"subtasks"`
	Comments    []issueViewComment `json:"comments"`
}

// issueViewLink is one issue link as seen from the viewed issue.
type issueViewLink struct {
	Type      string `json:"type"`      // relationship phrase, e.g. "blocks" / "is blocked by"
	Direction string `json:"direction"` // "outward" or "inward"
	Key       string `json:"key"`
	Summary   string `json:"summary"`
	Status    string `json:"status"`
}

// issueViewIssue is a compact reference to a related issue (subtask).
type issueViewIssue struct {
	Key     string `json:"key"`
	Summary string `json:"summary"`
	Status  string `json:"status"`
}

// issueViewComment is one comment; the body is Jira wiki markup, verbatim.
type issueViewComment struct {
	Author  string `json:"author"`
	Created string `json:"created"`
	Body    string `json:"body"`
}

// newViewCmd builds the `view` subcommand: fetch one issue with its
// description, links, subtasks, and comments, rendered as Markdown (default) or
// a stable JSON object.
func newViewCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "view <ISSUE-KEY>",
		Short: "View the full content of a single issue",
		Long: `View one issue in full: core fields, description, epic/sprint, issue links,
subtasks, and all comments.

Output defaults to Markdown (text) for humans and AI agents. Use --output json
for a stable structured object. Precedence: --output flag > OUTPUT/INPUT_OUTPUT
env > text. Description and comment bodies are Jira wiki markup, printed
verbatim.`,
		GroupID: groupIssues,
		Example: `  # Print the issue as Markdown
  go-jira view GAIA-123

  # Structured JSON for scripts and agents
  go-jira view GAIA-123 --output json | jq '.comments[0].author'

  # Custom epic/sprint field IDs for this Jira instance
  go-jira view GAIA-123 --epic-field customfield_10008 --sprint-field customfield_10007`,
		Args:         viewArgs,
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runView(cmd, args[0])
		},
	}
	addCommonFlags(cmd)
	addOAuthFlags(cmd)
	addAuthFlags(cmd)
	cmd.Flags().String(flagOutput, outputText,
		"Output format: text|json (env: OUTPUT / INPUT_OUTPUT)")
	addCustomFieldFlags(cmd)
	return cmd
}

// viewArgs requires exactly one positional issue key, reported as a usage error.
func viewArgs(_ *cobra.Command, args []string) error {
	if len(args) != 1 {
		return &cliError{
			code:    exitUsage,
			kind:    kindUsage,
			message: fmt.Sprintf("exactly one issue key is required, received %d", len(args)),
		}
	}
	// The key is interpolated into the REST path unescaped by the Jira client,
	// so reject anything that could redirect the request to another endpoint
	// (path separators, query/fragment markers, dot segments) or is blank.
	if key := args[0]; strings.TrimSpace(key) == "" ||
		strings.ContainsAny(key, "/\\?#% \t\r\n") || key == "." || key == ".." {
		return &cliError{
			code:    exitUsage,
			kind:    kindUsage,
			message: fmt.Sprintf("invalid issue key %q", args[0]),
		}
	}
	return nil
}

func runView(cmd *cobra.Command, key string) error {
	config, err := loadDataConfig(cmd)
	if err != nil {
		return err
	}
	// loadConfig falls back to JSON when neither the flag nor the env var is
	// set; view defaults to text instead, without touching the global default.
	if !flagChanged(cmd, flagOutput) && util.GetGlobalValue("output") == "" {
		config.output = outputText
	}

	ctx, cancel := cmdContextWithTimeout(cmd, time.Minute)
	defer cancel()

	jiraClient, err := resolveJiraClient(ctx, config)
	if err != nil {
		return err
	}

	issue, resp, err := jiraClient.Issue.GetWithContext(ctx, key, &jira.GetQueryOptions{
		Fields: strings.Join(viewFields(config), ","),
	})
	if resp != nil && resp.Body != nil {
		defer resp.Body.Close()
	}
	if err != nil {
		return fmt.Errorf("error getting issue %s: %w", key, err)
	}

	view := buildIssueView(issue, config)
	if config.output == outputText {
		if err := renderIssueMarkdown(os.Stdout, view); err != nil {
			return fmt.Errorf("writing issue %s: %w", key, err)
		}
		return nil
	}
	return emitResult(config, view, nil)
}

// browseURL builds <base-url>/browse/<key>, preserving any Jira context path
// but dropping userinfo, query, and fragment so credentials embedded in the
// base URL are never printed and the key always lands in the path.
func browseURL(baseURL, key string) string {
	u, err := url.Parse(baseURL)
	if err != nil {
		return ""
	}
	u.User = nil
	u.RawQuery = ""
	u.ForceQuery = false
	u.Fragment = ""
	u.RawFragment = ""
	return u.JoinPath("browse", key).String()
}

// viewFields returns the fields requested from Jira: the static set plus the
// configured epic and sprint custom field IDs.
func viewFields(config Config) []string {
	fields := make([]string, 0, len(viewBaseFields)+2)
	fields = append(fields, viewBaseFields...)
	fields = append(fields, config.epicField, config.sprintField)
	return fields
}

// buildIssueView maps a jira.Issue into the stable issueView, tolerating nil
// or partially populated fields.
func buildIssueView(iss *jira.Issue, config Config) issueView {
	v := issueView{
		Key:        iss.Key,
		URL:        browseURL(config.baseURL, iss.Key),
		Summary:    issueSummary(iss),
		Status:     issueStatusName(iss),
		Labels:     []string{},
		Components: []string{},
		Sprints:    []string{},
		Links:      []issueViewLink{},
		Subtasks:   []issueViewIssue{},
		Comments:   []issueViewComment{},
	}
	f := iss.Fields
	if f == nil {
		return v
	}

	v.Type = f.Type.Name
	if f.Priority != nil {
		v.Priority = f.Priority.Name
	}
	v.Assignee = userName(f.Assignee)
	v.Reporter = userName(f.Reporter)
	v.Created = formatJiraTime(f.Created)
	v.Updated = formatJiraTime(f.Updated)
	v.Description = f.Description
	if f.Labels != nil {
		v.Labels = f.Labels
	}
	for _, c := range f.Components {
		if c != nil && c.Name != "" {
			v.Components = append(v.Components, c.Name)
		}
	}
	if s, ok := f.Unknowns[config.epicField].(string); ok {
		v.Epic = s
	}
	v.Sprints = sprintNames(f.Unknowns[config.sprintField])

	for _, l := range f.IssueLinks {
		if l == nil {
			continue
		}
		switch {
		case l.OutwardIssue != nil:
			v.Links = append(
				v.Links,
				newViewLink(l.Type.Outward, l.Type.Name, "outward", l.OutwardIssue),
			)
		case l.InwardIssue != nil:
			v.Links = append(
				v.Links,
				newViewLink(l.Type.Inward, l.Type.Name, "inward", l.InwardIssue),
			)
		}
	}
	for _, s := range f.Subtasks {
		if s == nil {
			continue
		}
		ref := issueViewIssue{Key: s.Key, Summary: s.Fields.Summary}
		if s.Fields.Status != nil {
			ref.Status = s.Fields.Status.Name
		}
		v.Subtasks = append(v.Subtasks, ref)
	}
	if f.Comments != nil {
		for _, c := range f.Comments.Comments {
			if c == nil {
				continue
			}
			v.Comments = append(v.Comments, issueViewComment{
				Author:  userName(&c.Author),
				Created: formatJiraTimeString(c.Created),
				Body:    c.Body,
			})
		}
	}
	return v
}

func newViewLink(phrase, name, direction string, other *jira.Issue) issueViewLink {
	if phrase == "" {
		phrase = name
	}
	return issueViewLink{
		Type:      phrase,
		Direction: direction,
		Key:       other.Key,
		Summary:   issueSummary(other),
		Status:    issueStatusName(other),
	}
}

// userName prefers the display name, falling back to the username.
func userName(u *jira.User) string {
	if u == nil {
		return ""
	}
	if u.DisplayName != "" {
		return u.DisplayName
	}
	return u.Name
}

// formatJiraTime renders a Jira timestamp as RFC 3339, or "" when unset.
func formatJiraTime(t jira.Time) string {
	tt := time.Time(t)
	if tt.IsZero() {
		return ""
	}
	return tt.Format(time.RFC3339)
}

// formatJiraTimeString normalizes a raw Jira timestamp string (e.g. a comment's
// "2024-01-02T03:04:05.000+0000") to RFC 3339 so it matches created/updated,
// returning the input unchanged when it does not parse.
func formatJiraTimeString(s string) string {
	if s == "" {
		return ""
	}
	if t, err := time.Parse("2006-01-02T15:04:05.000-0700", s); err == nil {
		return t.Format(time.RFC3339)
	}
	return s
}

// sprintNamePattern extracts name=... from Jira DC's greenhopper sprint string,
// e.g. "com.atlassian.greenhopper.service.sprint.Sprint@1a2b[id=5,state=ACTIVE,name=Sprint 7,...]".
// The name itself is not escaped, so it may contain commas; capture lazily up
// to the next ",key=" pair or the closing bracket.
var sprintNamePattern = regexp.MustCompile(`[\[,]name=(.*?)(?:,[A-Za-z]+=|\]$|$)`)

// sprintNames extracts sprint names from the sprint custom field on a
// best-effort basis: greenhopper strings yield their name=, objects their
// "name" key, and anything else falls back to its raw value. A missing field
// yields an empty list.
func sprintNames(raw any) []string {
	names := []string{}
	var items []any
	switch r := raw.(type) {
	case nil:
		return names
	case []any:
		items = r
	default:
		items = []any{r}
	}
	for _, item := range items {
		switch s := item.(type) {
		case nil:
			continue
		case string:
			if m := sprintNamePattern.FindStringSubmatch(s); m != nil {
				names = append(names, m[1])
			} else {
				names = append(names, s)
			}
		case map[string]any:
			if n, ok := s["name"].(string); ok && n != "" {
				names = append(names, n)
			} else {
				names = append(names, fmt.Sprint(s))
			}
		default:
			names = append(names, fmt.Sprint(s))
		}
	}
	return names
}

// renderIssueMarkdown writes the issue as a Markdown document. Empty sections
// are omitted, except Description, which shows a placeholder. It returns the
// write error so a failed or truncated stdout is reported, not silently lost.
func renderIssueMarkdown(w io.Writer, v issueView) error {
	var b strings.Builder

	fmt.Fprintf(&b, "# %s: %s\n\n", v.Key, v.Summary)

	meta := func(label, value string) {
		if value != "" {
			fmt.Fprintf(&b, "- **%s:** %s\n", label, value)
		}
	}
	meta("Status", v.Status)
	meta("Type", v.Type)
	meta("Priority", v.Priority)
	assignee := v.Assignee
	if assignee == "" {
		assignee = "Unassigned"
	}
	meta("Assignee", assignee)
	meta("Reporter", v.Reporter)
	meta("Created", v.Created)
	meta("Updated", v.Updated)
	meta("Labels", strings.Join(v.Labels, ", "))
	meta("Components", strings.Join(v.Components, ", "))
	meta("Epic", v.Epic)
	meta("Sprints", strings.Join(v.Sprints, ", "))
	meta("URL", v.URL)

	b.WriteString("\n## Description\n\n")
	if strings.TrimSpace(v.Description) == "" {
		b.WriteString("_No description_\n")
	} else {
		b.WriteString(strings.TrimRight(v.Description, "\n"))
		b.WriteString("\n")
	}

	if len(v.Links) > 0 {
		b.WriteString("\n## Links\n\n")
		for _, l := range v.Links {
			fmt.Fprintf(&b, "- %s %s%s\n", l.Type, l.Key, refSuffix(l.Summary, l.Status))
		}
	}

	if len(v.Subtasks) > 0 {
		b.WriteString("\n## Subtasks\n\n")
		for _, s := range v.Subtasks {
			fmt.Fprintf(&b, "- %s%s\n", s.Key, refSuffix(s.Summary, s.Status))
		}
	}

	if len(v.Comments) > 0 {
		fmt.Fprintf(&b, "\n## Comments (%d)\n", len(v.Comments))
		for _, c := range v.Comments {
			author := c.Author
			if author == "" {
				author = "Unknown"
			}
			fmt.Fprintf(&b, "\n### %s — %s\n\n", author, c.Created)
			b.WriteString(strings.TrimRight(c.Body, "\n"))
			b.WriteString("\n")
		}
	}

	_, err := io.WriteString(w, b.String())
	return err
}

// refSuffix formats ": summary [status]" for a related issue, omitting empty parts.
func refSuffix(summary, status string) string {
	var s string
	if summary != "" {
		s = ": " + summary
	}
	if status != "" {
		s += " [" + status + "]"
	}
	return s
}
