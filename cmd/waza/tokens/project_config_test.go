package tokens

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/microsoft/waza/internal/clierrors"
	"github.com/microsoft/waza/internal/execution"
	"github.com/microsoft/waza/internal/projectconfig"
	"github.com/stretchr/testify/require"
)

func assertTokensProjectConfigError(t *testing.T, err error, diagnostic string) {
	t.Helper()
	require.Error(t, err)
	exitErr, ok := errors.AsType[*clierrors.ExitCodeError](err)
	require.True(t, ok, "malformed .waza.yaml must return ExitCodeError, got %T", err)
	require.Equal(t, exitConfigError, exitErr.Code)
	require.False(t, exitErr.Verdict)
	_, isLoadErr := errors.AsType[*projectconfig.LoadError](err)
	require.True(t, isLoadErr, "malformed .waza.yaml must wrap *projectconfig.LoadError, got %T", err)
	require.Contains(t, err.Error(), diagnostic)
	require.Contains(t, err.Error(), "https://microsoft.github.io/waza/reference/waza-yaml/")
	require.NotContains(t, err.Error(), "secret-marker")
}

func TestTokensSubcommands_RejectMalformedProjectConfig(t *testing.T) {
	const badConfig = "defaults:\n  unexpected: secret-marker\n"
	const diagnostic = `.waza.yaml line 2: unknown key "unexpected"`

	cases := []struct {
		name string
		args []string
	}{
		{name: "check no args", args: []string{"check"}},
		{name: "check skill name", args: []string{"check", "demo"}},
		{name: "check explicit path", args: []string{"check", "./README.md"}},
		{name: "count skill name", args: []string{"count", "demo"}},
		{name: "profile no args", args: []string{"profile"}},
		{name: "profile skill name", args: []string{"profile", "demo"}},
		{name: "profile explicit path", args: []string{"profile", "./skills/demo"}},
		{name: "suggest no args", args: []string{"suggest"}},
		{name: "suggest skill name", args: []string{"suggest", "demo"}},
		{name: "suggest explicit path", args: []string{"suggest", "./README.md"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			writeWazaYaml(t, dir, badConfig)
			writeSkill(t, filepath.Join(dir, "skills", "demo"), "demo")
			require.NoError(t, os.WriteFile(filepath.Join(dir, "README.md"), []byte("# Demo\n"), 0o644))
			t.Chdir(dir)

			cmd := NewCommand()
			var out, errOut bytes.Buffer
			cmd.SetOut(&out)
			cmd.SetErr(&errOut)
			cmd.SetArgs(tc.args)

			err := cmd.Execute()
			assertTokensProjectConfigError(t, err, diagnostic)
			require.Empty(t, out.String())
		})
	}
}

func TestTokensCompare_RejectsMalformedProjectConfig(t *testing.T) {
	const badConfig = "defaults:\n  unexpected: secret-marker\n"
	const diagnostic = `.waza.yaml line 2: unknown key "unexpected"`

	for _, tc := range []struct {
		name string
		args []string
	}{
		{name: "skills", args: []string{"compare", "--skills"}},
		{name: "strict", args: []string{"compare", "--strict"}},
		{name: "threshold", args: []string{"compare", "--threshold", "10"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := initRepo(t)
			writeSkill(t, filepath.Join(dir, "skills", "demo"), "demo")
			require.NoError(t, os.WriteFile(filepath.Join(dir, "README.md"), []byte("# V1\n"), 0o644))
			commit(t, dir, "initial")

			writeWazaYaml(t, dir, badConfig)

			cmd := NewCommand()
			var out, errOut bytes.Buffer
			cmd.SetOut(&out)
			cmd.SetErr(&errOut)
			cmd.SetArgs(tc.args)

			err := cmd.Execute()
			assertTokensProjectConfigError(t, err, diagnostic)
			require.Empty(t, out.String())
		})
	}
}

func TestTokensBatch_RejectsMalformedSkillLocalProjectConfig(t *testing.T) {
	const badConfig = "defaults:\n  unexpected: secret-marker\n"
	const diagnostic = `.waza.yaml line 2: unknown key "unexpected"`

	for _, sub := range []string{"check", "suggest"} {
		t.Run(sub, func(t *testing.T) {
			dir := t.TempDir()
			writeSkill(t, filepath.Join(dir, "skills", "alpha"), "alpha")
			writeSkill(t, filepath.Join(dir, "skills", "beta"), "beta")
			writeWazaYaml(t, filepath.Join(dir, "skills", "beta"), badConfig)
			t.Chdir(dir)

			cmd := NewCommand()
			var out, errOut bytes.Buffer
			cmd.SetOut(&out)
			cmd.SetErr(&errOut)
			cmd.SetArgs([]string{sub})

			err := cmd.Execute()
			assertTokensProjectConfigError(t, err, diagnostic)
		})
	}
}

func TestTokensSuggestCopilot_MalformedConfigDoesNotInitializeEngine(t *testing.T) {
	dir := t.TempDir()
	writeWazaYaml(t, dir, "defaults:\n  unexpected: secret-marker\n")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "README.md"), []byte("# Demo\n"), 0o644))
	t.Chdir(dir)

	orig := newChatEngine
	called := false
	newChatEngine = func(modelID string) execution.AgentEngine {
		called = true
		return orig(modelID)
	}
	t.Cleanup(func() { newChatEngine = orig })

	cmd := NewCommand()
	cmd.SetOut(new(bytes.Buffer))
	cmd.SetErr(new(bytes.Buffer))
	cmd.SetArgs([]string{"suggest", "--copilot", "./README.md"})

	err := cmd.Execute()
	assertTokensProjectConfigError(t, err, `.waza.yaml line 2: unknown key "unexpected"`)
	require.False(t, called, "Copilot engine must not be constructed when .waza.yaml is invalid")
}

func TestTokensCountAndProfile_HonorValidCustomSkillsPath(t *testing.T) {
	dir := t.TempDir()
	writeWazaYaml(t, dir, "paths:\n  skills: custom-skills\n")
	writeSkill(t, filepath.Join(dir, "custom-skills", "alpha"), "alpha")
	t.Chdir(dir)

	for _, args := range [][]string{{"count", "alpha"}, {"profile", "alpha"}} {
		t.Run(args[0], func(t *testing.T) {
			cmd := NewCommand()
			var out bytes.Buffer
			cmd.SetOut(&out)
			cmd.SetErr(new(bytes.Buffer))
			cmd.SetArgs(args)

			require.NoError(t, cmd.Execute())
			require.NotEmpty(t, out.String())
		})
	}
}
