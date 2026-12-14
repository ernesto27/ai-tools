package executionlog

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRunInputs(t *testing.T) {
	got, err := NewRunInputs("")
	require.NoError(t, err)
	require.Nil(t, got)

	dir := t.TempDir()
	got, err = NewRunInputs(dir)
	require.NoError(t, err)
	require.Nil(t, got)

	want := RunInputs{
		Task: "  original task\nñ  ", Override: true,
		Images: []string{filepath.Join(dir, "image.png")}, Reviewers: []string{"alice", "bob"},
		NoVerification: true,
	}
	require.NoError(t, want.Save(dir))
	path := filepath.Join(dir, RunInputsFilename)
	info, err := os.Stat(path)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0600), info.Mode().Perm())
	got, err = NewRunInputs(dir)
	require.NoError(t, err)
	require.Equal(t, &want, got)
}

func TestNewRunInputsRequiresTaskField(t *testing.T) {
	for _, data := range []string{"{", "null", "{}", `{"task":null}`, `{"task":42}`} {
		t.Run(data, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, RunInputsFilename)
			require.NoError(t, os.WriteFile(path, []byte(data), 0600))
			_, err := NewRunInputs(dir)
			require.ErrorContains(t, err, path)
		})
	}

	dir := t.TempDir()
	require.NoError(t, (RunInputs{}).Save(dir))
	got, err := NewRunInputs(dir)
	require.NoError(t, err)
	require.Equal(t, &RunInputs{Images: []string{}, Reviewers: []string{}}, got)
}
