//go:build unix

package exec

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
