// Package uuiddisplay formats UUIDs for human-facing output only.
package uuiddisplay

// Mode is the display convention resolved once for an invocation.
type Mode string

const (
	Short Mode = "short"
	Full  Mode = "full"
)

// Format never alters the identity. Short and the zero-value mode display
// at most the first eight characters; Full returns the original UUID.
func (mode Mode) Format(id string) string {
	if mode == Full || len(id) <= 8 {
		return id
	}
	return id[:8]
}
