package updater

import (
	"errors"
	"strings"
)

// splitCommandLine splits a Compose command/entrypoint scalar the same way
// Docker Compose does: shell-like words without executing a shell. Quotes and
// backslash escapes group or protect arguments, but operators such as ;, &&, |
// or $ are not interpreted.
func splitCommandLine(input string) ([]string, error) {
	var args []string
	var current strings.Builder
	var inSingle, inDouble, escaped, started bool

	flush := func() {
		if started {
			args = append(args, current.String())
			current.Reset()
			started = false
		}
	}

	for i := 0; i < len(input); i++ {
		c := input[i]
		if escaped {
			current.WriteByte(c)
			started = true
			escaped = false
			continue
		}
		if inSingle {
			if c == '\'' {
				inSingle = false
			} else {
				current.WriteByte(c)
			}
			started = true
			continue
		}
		if inDouble {
			switch c {
			case '"':
				inDouble = false
			case '\\':
				escaped = true
			default:
				current.WriteByte(c)
			}
			started = true
			continue
		}
		switch c {
		case ' ', '\t', '\n', '\r':
			flush()
		case '\'':
			inSingle = true
			started = true
		case '"':
			inDouble = true
			started = true
		case '\\':
			escaped = true
			started = true
		default:
			current.WriteByte(c)
			started = true
		}
	}
	if escaped {
		return nil, errors.New("barre oblique inverse finale")
	}
	if inSingle {
		return nil, errors.New("guillemet simple non fermé")
	}
	if inDouble {
		return nil, errors.New("guillemet double non fermé")
	}
	flush()
	return args, nil
}

// parseCommandValue normalises a Compose command/entrypoint value. A scalar is
// split into words; a sequence is kept as-is. Environment substitution runs
// before splitting, matching Compose.
func parseCommandValue(raw any, vars map[string]string) ([]string, error) {
	switch value := raw.(type) {
	case nil:
		return nil, nil
	case string:
		expanded := substituteEnv(value, vars)
		if strings.TrimSpace(expanded) == "" {
			return []string{}, nil
		}
		return splitCommandLine(expanded)
	case []any:
		out := make([]string, 0, len(value))
		for _, item := range value {
			out = append(out, substituteEnv(strVal(item), vars))
		}
		return out, nil
	default:
		return nil, errors.New("doit être une chaîne ou une liste")
	}
}

// hasShellSyntax reports whether a scalar relies on shell operators. Such a
// scalar is valid, but the operators are passed literally to the process.
func hasShellSyntax(value string) bool {
	return strings.ContainsAny(value, ";&|<>`$")
}
