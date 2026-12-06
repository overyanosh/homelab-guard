package updater

import (
	"reflect"
	"strings"
	"testing"
)

func TestSplitCommandLine(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  []string
	}{
		{
			name:  "valkey scalar",
			input: `valkey-server --save 30 1 --loglevel warning`,
			want:  []string{"valkey-server", "--save", "30", "1", "--loglevel", "warning"},
		},
		{
			name:  "double quote keeps spaces",
			input: `sh -c "echo hello world"`,
			want:  []string{"sh", "-c", "echo hello world"},
		},
		{
			name:  "single quote keeps spaces",
			input: `echo 'a b' c`,
			want:  []string{"echo", "a b", "c"},
		},
		{
			name:  "escaped space",
			input: `echo a\ b`,
			want:  []string{"echo", "a b"},
		},
		{
			name:  "empty quoted argument",
			input: `echo ""`,
			want:  []string{"echo", ""},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := splitCommandLine(tc.input)
			if err != nil {
				t.Fatalf("splitCommandLine(%q): %v", tc.input, err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("splitCommandLine(%q) = %#v, want %#v", tc.input, got, tc.want)
			}
		})
	}
}

func TestSplitCommandLineRejectsUnterminatedQuotes(t *testing.T) {
	for _, input := range []string{`echo "unterminated`, `echo 'unterminated`, `echo trailing\`} {
		if _, err := splitCommandLine(input); err == nil {
			t.Fatalf("splitCommandLine(%q) accepted invalid input", input)
		}
	}
}

func TestParseComposeScalarCommandSplitsArguments(t *testing.T) {
	doc := `services:
  searxng-redis:
    image: valkey/valkey:latest
    command: valkey-server --save 30 1 --loglevel warning
`
	svc, err := ParseComposeService(doc, "searxng-redis", map[string]string{})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"valkey-server", "--save", "30", "1", "--loglevel", "warning"}
	if !reflect.DeepEqual(svc.Command, want) {
		t.Fatalf("unexpected command %#v, want %#v", svc.Command, want)
	}
}

func TestParseComposeScalarCommandKeepsQuotedArguments(t *testing.T) {
	doc := `services:
  web:
    image: alpine:3
    command: sh -c "echo hello world"
`
	svc, err := ParseComposeService(doc, "web", map[string]string{})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"sh", "-c", "echo hello world"}
	if !reflect.DeepEqual(svc.Command, want) {
		t.Fatalf("unexpected command %#v, want %#v", svc.Command, want)
	}
}

func TestParseComposeScalarEntrypointSplitsArguments(t *testing.T) {
	doc := `services:
  web:
    image: alpine:3
    entrypoint: sh -c 'echo ready'
`
	svc, err := ParseComposeService(doc, "web", map[string]string{})
	if err != nil {
		t.Fatal(err)
	}
	if !svc.EntrypointSet {
		t.Fatal("entrypoint should be marked as set")
	}
	want := []string{"sh", "-c", "echo ready"}
	if !reflect.DeepEqual(svc.Entrypoint, want) {
		t.Fatalf("unexpected entrypoint %#v, want %#v", svc.Entrypoint, want)
	}
}

func TestParseComposeCommandListIsKept(t *testing.T) {
	doc := `services:
  web:
    image: alpine:3
    command: ["sh", "-c", "echo hello world"]
`
	svc, err := ParseComposeService(doc, "web", map[string]string{})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"sh", "-c", "echo hello world"}
	if !reflect.DeepEqual(svc.Command, want) {
		t.Fatalf("unexpected command %#v, want %#v", svc.Command, want)
	}
}

func TestParseComposeCommandRejectsUnterminatedQuote(t *testing.T) {
	doc := `services:
  web:
    image: alpine:3
    command: sh -c "echo hello
`
	_, err := ParseComposeService(doc, "web", map[string]string{})
	if err == nil || !strings.Contains(err.Error(), "guillemet") {
		t.Fatalf("expected quote error, got %v", err)
	}
}

func TestValidateComposeWarnsScalarCommand(t *testing.T) {
	doc := `services:
  searxng-redis:
    image: valkey/valkey:latest
    command: valkey-server --save 30 1 --loglevel warning
`
	res := ValidateCompose(doc, "")
	if !res.Valid {
		t.Fatalf("compose should be valid: %+v", res.Errors)
	}
	found := false
	for _, warning := range res.Warnings {
		if warning.Field == "searxng-redis.command" && strings.Contains(warning.Message, "découpée en 6 arguments") {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected scalar command warning, got %+v", res.Warnings)
	}
}

func TestValidateComposeWarnsShellSyntax(t *testing.T) {
	doc := `services:
  web:
    image: alpine:3
    command: sh -c "echo one && echo two"
`
	res := ValidateCompose(doc, "")
	if !res.Valid {
		t.Fatalf("compose should be valid: %+v", res.Errors)
	}
	found := false
	for _, warning := range res.Warnings {
		if warning.Field == "web.command" && strings.Contains(warning.Message, "opérateurs shell") {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected shell syntax warning, got %+v", res.Warnings)
	}
}
