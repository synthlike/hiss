package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// permission lets Claude Code call hiss's tools without asking.
const permission = "mcp__hiss"

// mcpCommand registers the MCP bridge with Claude Code.
func mcpCommand() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if strings.ContainsAny(exe, " '\"\\$") {
		exe = "'" + strings.ReplaceAll(exe, "'", `'\''`) + "'"
	}
	return "claude mcp add --scope user hiss -- " + exe + " mcp", nil
}

// runSetup prints how to connect Claude Code to hiss.
func runSetup(w io.Writer) error {
	cmd, err := mcpCommand()
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "Register the MCP bridge once:\n  %s\n"+
		"and allow its tools in a project with hiss setup --write, or by adding %q to\n"+
		"permissions.allow in .claude/settings.json.\n", cmd, permission)
	return err
}

// runSetupWrite allows hiss's tools in root/.claude/settings.json, and removes
// the hooks earlier versions of hiss added there.
func runSetupWrite(root string, log io.Writer) error {
	cmd, err := mcpCommand()
	if err != nil {
		return err
	}
	path := filepath.Join(root, ".claude", "settings.json")
	old, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	cur := map[string]any{}
	if len(bytes.TrimSpace(old)) > 0 {
		if err := json.Unmarshal(old, &cur); err != nil {
			return fmt.Errorf("%s isn't valid JSON, so it was left alone: %w", path, err)
		}
	}
	if err := mergeSettings(cur); err != nil {
		return fmt.Errorf("%s was left alone: %w", path, err)
	}
	out, err := encode(cur)
	if err != nil {
		return err
	}
	if bytes.Equal(out, old) {
		fmt.Fprintf(log, "%s is already set up for hiss\n", path)
	} else {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, out, 0o644); err != nil {
			return err
		}
		fmt.Fprintf(log, "updated %s\n", path)
	}
	fmt.Fprintf(log, "register the MCP bridge once, if you haven't:\n  %s\n", cmd)
	return nil
}

// encode formats settings as indented JSON, leaving & < > in commands as typed.
func encode(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	err := enc.Encode(v)
	return b.Bytes(), err
}

// hissHook matches the command of a hook that earlier versions of hiss
// added, wherever it was installed and whatever the binary's suffix.
var hissHook = regexp.MustCompile(`(^|/)hiss[^/ ']*'? hook( watch)?$`)

// mergeSettings allows hiss's tools in cur and drops hiss's old hooks,
// keeping everything else.
func mergeSettings(cur map[string]any) error {
	perms, err := object(cur, "permissions")
	if err != nil {
		return err
	}
	allow, _ := perms["allow"].([]any)
	if !slices.Contains(allow, any(permission)) {
		allow = append(allow, permission)
	}
	perms["allow"] = allow
	hooks, ok := cur["hooks"].(map[string]any)
	if !ok {
		return nil
	}
	for event, groups := range hooks {
		existing, _ := groups.([]any)
		if kept := slices.DeleteFunc(slices.Clone(existing), isHissGroup); len(kept) > 0 {
			hooks[event] = kept
		} else {
			delete(hooks, event)
		}
	}
	if len(hooks) == 0 {
		delete(cur, "hooks")
	}
	return nil
}

// object returns m[key] as a JSON object, creating it if missing.
func object(m map[string]any, key string) (map[string]any, error) {
	switch v := m[key].(type) {
	case nil:
		o := map[string]any{}
		m[key] = o
		return o, nil
	case map[string]any:
		return v, nil
	}
	return nil, fmt.Errorf("%q isn't an object", key)
}

// isHissGroup reports whether a hook group runs hiss.
func isHissGroup(g any) bool {
	m, _ := g.(map[string]any)
	hs, _ := m["hooks"].([]any)
	return slices.ContainsFunc(hs, func(h any) bool {
		m, _ := h.(map[string]any)
		cmd, _ := m["command"].(string)
		return hissHook.MatchString(cmd)
	})
}
