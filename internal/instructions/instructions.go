//go:build unix

package instructions

import (
	"errors"
	"fmt"
	"strings"
)

var (
	// ErrInvalidInstructionKey indicates that an instruction key is missing or invalid.
	ErrInvalidInstructionKey = errors.New("invalid instruction key")
	// ErrUnexpectedClosingBrace indicates an unescaped closing brace in instruction text.
	ErrUnexpectedClosingBrace = errors.New("unexpected closing brace")
	// ErrUnclosedInstructionBlock indicates that a filename's instruction block is not closed.
	ErrUnclosedInstructionBlock = errors.New("unclosed instruction block")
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
func (s Instructions) Get(key string) string {
	for i := len(s) - 1; i >= 0; i-- {
		if s[i].Key == key {
			return s[i].Value
		}
	}
	return ""
}

// Parser reads instructions from text or filenames.
type Parser struct{}

// NewParser creates an instruction parser.
func NewParser() *Parser {
	return &Parser{}
}

// Parse reads instructions from the contents of a block, without braces.
func (p *Parser) Parse(input string) (Instructions, error) {
	var instructions Instructions
	for i := 0; ; {
		keyStart := i
		for i < len(input) && (input[i] >= 'a' && input[i] <= 'z' || input[i] >= 'A' && input[i] <= 'Z') {
			i++
		}
		if i == keyStart || i >= len(input) || input[i] != '=' {
			return nil, errors.Join(ErrInvalidInstructionKey, fmt.Errorf("at byte %d", keyStart))
		}
		key := input[keyStart:i]
		i++

		var value strings.Builder
		for i < len(input) {
			if input[i] == '\\' && i+1 < len(input) && (input[i+1] == ';' || input[i+1] == '}' || input[i+1] == '\\') {
				value.WriteByte(input[i+1])
				i += 2
				continue
			}
			if input[i] == ';' {
				break
			}
			if input[i] == '}' {
				return nil, errors.Join(ErrUnexpectedClosingBrace, fmt.Errorf("at byte %d", i))
			}
			value.WriteByte(input[i])
			i++
		}
		instructions = append(instructions, Instruction{Key: key, Value: value.String()})
		if i == len(input) {
			return instructions, nil
		}
		i++
	}
}

// ParseInstructionsFromFilename reads only the first instruction block in a filename.
func (p *Parser) ParseInstructionsFromFilename(filename string) (Instructions, error) {
	start := strings.IndexByte(filename, '{')
	if start < 0 {
		return nil, nil
	}

	for i := start + 1; i < len(filename); i++ {
		if filename[i] == '\\' && i+1 < len(filename) && (filename[i+1] == ';' || filename[i+1] == '}' || filename[i+1] == '\\') {
			i++
			continue
		}
		if filename[i] == '}' {
			return p.Parse(filename[start+1 : i])
		}
	}
	return nil, ErrUnclosedInstructionBlock
}
