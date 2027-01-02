package cli

import (
	"fmt"
	"strings"
)

func oneTaskID(command string, args []string) (string, error) {
	if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
		return "", fmt.Errorf("%s requires exactly one task UUID\nACTION: Run 'jacazul-flow help %s'.", command, command)
	}
	return args[0], nil
}
