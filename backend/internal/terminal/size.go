// Package terminal bounds PTY resize values received from WebSocket clients
// before they reach Docker or an SSH session.
package terminal

const (
	MaxColumns = 500
	MaxRows    = 200
)

// ValidSize reports whether a terminal geometry is usable and bounded.
func ValidSize(cols, rows int) bool {
	return cols > 0 && rows > 0 && cols <= MaxColumns && rows <= MaxRows
}
