//go:build unix

package instructions

import (
	"fmt"
	"strings"
)

// Instruction contains a key and its value.
type Instruction struct {
	Key   string
	Value string
}

// Instructions is an ordered list of instructions.
type Instructions []Instruction

// Get returns the value of the last instruction with the given key.
// It returns an empty string if the key is not present.
func (instructions Instructions) Get(key string) string {
	for i := len(instructions) - 1; i >= 0; i-- {
		if instructions[i].Key == key {
			return instructions[i].Value
		}
	}
	return ""
}

// ParseInstructionsFromFilename reads only the first instruction block in a filename.
func ParseInstructionsFromFilename(filename string) (Instructions, error) {
	start := strings.IndexByte(filename, '{')
	if start < 0 {
		return nil, nil
	}

	var instructions Instructions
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
		instructions = append(instructions, Instruction{Key: key, Value: value.String()})
		if filename[i] == '}' {
			return instructions, nil
		}
		i++
	}
}
