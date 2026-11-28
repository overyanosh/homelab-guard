// Package criticallabels injects the guard.critical label into compose YAML
// documents for services matching the configured critical types. The insertion
// is textual (like deploy/add-guard-labels.py), so user formatting and comments
// are preserved unless the document is rewritten by the caller.
package criticallabels

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/overyanosh/homelab-guard/backend/internal/criticaltypes"
	"gopkg.in/yaml.v3"
)

// Added describes one service that received the label.
type Added struct {
	Service    string `json:"service"`
	Category   string `json:"category"`
	CategoryID string `json:"category_id"`
}

var (
	serviceKeyRe = regexp.MustCompile(`^  ([A-Za-z0-9._-]+):\s*$`)
	// labelsKeyRe matches an empty mapping entry "    labels:" (inline values
	// such as "labels: {}" are deliberately not rewritten).
	labelsKeyRe = regexp.MustCompile(`^    labels:\s*$`)
)

type composeDoc struct {
	Services map[string]struct {
		Image         string `yaml:"image"`
		ContainerName string `yaml:"container_name"`
	} `yaml:"services"`
}

// Augment adds guard.critical: "true" to every service whose image, container
// name or service name matches an enabled critical category. Services already
// carrying the label are left untouched. It returns the (possibly) updated
// document and the list of additions.
func Augment(doc string, cfg criticaltypes.Config) (string, []Added, error) {
	if !cfg.Enabled || !cfg.InjectLabels || strings.TrimSpace(doc) == "" {
		return doc, nil, nil
	}

	crlf := strings.Contains(doc, "\r\n")
	normalized := strings.ReplaceAll(doc, "\r\n", "\n")
	lines := strings.Split(normalized, "\n")

	var parsed composeDoc
	if err := yaml.Unmarshal([]byte(normalized), &parsed); err != nil {
		return doc, nil, fmt.Errorf("invalid compose YAML: %w", err)
	}
	if len(parsed.Services) == 0 {
		return doc, nil, nil
	}

	// Locate the top-level services: block.
	start := -1
	for i, line := range lines {
		if strings.TrimRight(line, " \t") == "services:" {
			start = i
			break
		}
	}
	if start < 0 {
		return doc, nil, nil
	}

	type block struct {
		name  string
		start int
		end   int
	}
	blocks := make([]block, 0)
	for i := start + 1; i < len(lines); {
		m := serviceKeyRe.FindStringSubmatch(lines[i])
		if m == nil {
			if trimmed := strings.TrimSpace(lines[i]); trimmed != "" &&
				!strings.HasPrefix(trimmed, "#") && indentOf(lines[i]) == 0 {
				break
			}
			i++
			continue
		}
		end := i + 1
		for end < len(lines) {
			line := lines[end]
			if strings.TrimSpace(line) == "" || strings.HasPrefix(strings.TrimSpace(line), "#") {
				end++
				continue
			}
			if indentOf(line) <= 2 {
				break
			}
			end++
		}
		blocks = append(blocks, block{name: m[1], start: i, end: end})
		i = end
	}

	added := make([]Added, 0)
	for idx := len(blocks) - 1; idx >= 0; idx-- {
		b := blocks[idx]
		svc, ok := parsed.Services[b.name]
		if !ok {
			continue
		}
		cat, ok := cfg.Match(svc.Image, svc.ContainerName, b.name)
		if !ok {
			continue
		}

		blockLines := lines[b.start:b.end]
		if hasCriticalLabel(blockLines) {
			continue
		}

		// Find the service's labels block, if any.
		labelsIdx := -1
		inlineLabels := false
		for k, line := range blockLines {
			trimmed := strings.TrimRight(line, " \t")
			if labelsKeyRe.MatchString(trimmed) {
				labelsIdx = k
				break
			}
			if indentOf(line) == 4 && strings.HasPrefix(strings.TrimSpace(line), "labels:") {
				inlineLabels = true
				break
			}
		}
		if inlineLabels {
			// Rewriting an inline map/slice safely is not worth the risk.
			continue
		}

		if labelsIdx < 0 {
			// Insert a fresh labels mapping just after the service key.
			insertion := []string{
				"    labels:",
				`      guard.critical: "true"`,
			}
			lines = append(lines[:b.start+1], append(insertion, lines[b.start+1:]...)...)
		} else {
			// The labels block ends at the first blank line or dedent.
			labelsEnd := labelsIdx + 1
			listStyle := false
			for labelsEnd < len(blockLines) {
				line := blockLines[labelsEnd]
				if strings.TrimSpace(line) == "" {
					break
				}
				if indentOf(line) <= 4 {
					break
				}
				if strings.HasPrefix(strings.TrimSpace(line), "- ") {
					listStyle = true
				}
				labelsEnd++
			}
			entry := `      guard.critical: "true"`
			if listStyle {
				entry = `      - "guard.critical=true"`
			}
			insertAt := b.start + labelsEnd
			lines = append(lines[:insertAt], append([]string{entry}, lines[insertAt:]...)...)
		}

		added = append(added, Added{Service: b.name, Category: cat.Label, CategoryID: cat.ID})
	}

	if len(added) == 0 {
		return doc, nil, nil
	}

	out := strings.Join(lines, "\n")
	var check any
	if err := yaml.Unmarshal([]byte(out), &check); err != nil {
		return doc, nil, fmt.Errorf("generated compose is invalid: %w", err)
	}
	if crlf {
		out = strings.ReplaceAll(out, "\n", "\r\n")
	}
	return out, added, nil
}

func hasCriticalLabel(lines []string) bool {
	for _, line := range lines {
		if strings.Contains(strings.ToLower(line), "guard.critical") {
			return true
		}
	}
	return false
}

func indentOf(line string) int {
	return len(line) - len(strings.TrimLeft(line, " "))
}
