package keeper

import (
	"os/exec"
	"testing"
)

func TestFormatCommandEscapesDoubleQuotedPrompt(t *testing.T) {
	prompt := `Say "hi" and cost $(date) and ` + "`id`" + ` and \`
	cases := []struct {
		name, template, want string
	}{
		{"unquoted", `printf '%s' {prompt}`, prompt},
		{"single quoted", `printf '%s' '{prompt}'`, prompt},
		{"double quoted", `printf '%s' "prefix {prompt}"`, "prefix " + prompt},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			command := FormatCommand(tc.template, "gpt-5", prompt)
			out, err := exec.Command("sh", "-c", command).Output()
			if err != nil {
				t.Fatalf("command %q: %v", command, err)
			}
			if string(out) != tc.want {
				t.Fatalf("output = %q, want %q (command %q)", out, tc.want, command)
			}
		})
	}
}
