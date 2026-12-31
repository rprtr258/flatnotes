package config

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestSettings(t *testing.T) {
	t.Parallel()
	data, err := yaml.Marshal(Defaults())
	require.NoError(t, err)
	result := Resolve("~~~yaml config\n" + string(data) + "~~~")
	require.Empty(t, result.Issues)
	require.Equal(t, Defaults(), result.Settings)
	require.Len(t, result.Sources, 5)
	require.Equal(t, []string{"auto", "light", "dark"}, Schema().Properties["ui"].Properties["theme"].Enum)

	state := Resolve("# Settings\n~~~yaml config\nui: {theme: dark, home: First}\ndoctor:\n  ignore: [{rule: missing-file, path: 'Archive/**'}]\n~~~\n\n~~~yaml config\nui:\n  home: Work\ndoctor: {ignore: []}\n~~~")
	require.Empty(t, state.Issues)
	require.Equal(t, "dark", state.Settings.UI.Theme)
	require.Equal(t, "Work", state.Settings.UI.Home)
	require.Empty(t, state.Settings.Doctor.Ignore)
	require.Equal(t, 10, state.Sources["ui.home"])
	require.Equal(t, 3, state.Sources["ui.theme"])
}

func TestSettingsValidation(t *testing.T) {
	t.Parallel()
	for _, src := range []string{
		"ui: {theme: sky}", "ui: null", "ui: {home: 123}", "editor: {lineNumbers: yes}", "unknown: true",
		"doctor: {ignore: [foo]}", "doctor: {ignore: [{rule: test}]}", "ui: {}\nui: {}", "ui: {home: x, home: z}", "[]", "ui: [", "{}\n---\n{}", "ui: &a {home: *a}",
	} {
		got, issues := Parse("~~~yaml config\nui: {theme: light}\n~~~\n\n~~~yaml config\n" + src + "\n~~~")
		require.NotEmpty(t, issues, src)
		require.GreaterOrEqual(t, issues[0].Line, 6, src)
		require.Equal(t, Defaults(), got, src)
	}
	for _, src := range []string{"~~~yaml config", "~~~yaml config\n", "~~~yaml config\nui: {}\n"} {
		_, issues := Parse(src)
		require.NotEmpty(t, issues, src)
	}
	for _, src := range []string{"~~~yaml\nunknown: true\n~~~", "> ~~~yaml config\n> bad: 1\n> ~~~", "~~~~markdown\n~~~yaml config\nunknown: true\n~~~\n~~~~"} {
		_, issues := Parse(src)
		require.Empty(t, issues, src)
	}
}
