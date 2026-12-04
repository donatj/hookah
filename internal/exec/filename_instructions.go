//go:build unix

package exec

import (
	"fmt"
	"strings"
)

type filenameInstruction struct {
	key   string
	value string
}

// parseFilenameInstructions reads only the first instruction block in a filename.
func parseFilenameInstructions(filename string) ([]filenameInstruction, error) {
	start := strings.IndexByte(filename, '{')
	if start < 0 {
		return nil, nil
	}

	var instructions []filenameInstruction
	for i := start + 1; ; {
		keyStart := i
		for i < len(filename) && (filename[i] >= 'a' && filename[i] <= 'z' || filename[i] >= 'A' && filename[i] <= 'Z') {
			i++
		}
		if i == keyStart || i >= len(filename) || filename[i] != '=' {
			return nil, fmt.Errorf("invalid instruction key at byte %d", keyStart)
		}
		key := filename[keyStart:i]
		i++

		var value strings.Builder
		for i < len(filename) {
			if filename[i] == '\\' && i+1 < len(filename) && (filename[i+1] == ';' || filename[i+1] == '}' || filename[i+1] == '\\') {
				value.WriteByte(filename[i+1])
				i += 2
				continue
			}
			if filename[i] == ';' || filename[i] == '}' {
				break
			}
			value.WriteByte(filename[i])
			i++
		}
		if i == len(filename) {
			return nil, fmt.Errorf("unclosed instruction block")
		}
		instructions = append(instructions, filenameInstruction{key, value.String()})
		if filename[i] == '}' {
			return instructions, nil
		}
		i++
	}
}
