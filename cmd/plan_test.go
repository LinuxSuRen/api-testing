package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/linuxsuren/api-testing/pkg/plan"
	"github.com/stretchr/testify/require"
)

func TestPlanCommandCreateValidateAndReplay(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "suite.yaml")
	planPath := filepath.Join(dir, "suite.plan.json")
	resultPath := filepath.Join(dir, "suite.result.json")
	require.NoError(t, os.WriteFile(source, []byte("name: empty\nitems: []\n"), 0644))

	create := createPlanCommand()
	create.SetArgs([]string{"create", "--source", source, "--output", planPath, "--request-timeout", "11s", "--extension", "store-git@1.2.3#0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"})
	require.NoError(t, create.Execute())

	validate := createPlanCommand()
	validate.SetArgs([]string{"validate", planPath})
	require.NoError(t, validate.Execute())

	replay := createPlanCommand()
	var output bytes.Buffer
	replay.SetOut(&output)
	replay.SetArgs([]string{"replay", planPath, "--result", resultPath})
	require.NoError(t, replay.Execute())

	result, err := plan.ReadResult(resultPath)
	require.NoError(t, err)
	require.Equal(t, plan.StatusPassed, result.Status)
	require.Contains(t, output.String(), "wrote result")
	manifest, err := plan.ReadPlan(planPath)
	require.NoError(t, err)
	require.Equal(t, "11s", manifest.Execution.Timeout)
	require.Equal(t, []plan.Extension{{Name: "store-git", Version: "1.2.3", Digest: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"}}, manifest.Extensions)
}

func TestPlanReplayRejectsChangedSource(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "suite.yaml")
	planPath := filepath.Join(dir, "suite.plan.json")
	require.NoError(t, os.WriteFile(source, []byte("name: empty\nitems: []\n"), 0644))

	create := createPlanCommand()
	create.SetArgs([]string{"create", "--source", source, "--output", planPath})
	require.NoError(t, create.Execute())
	require.NoError(t, os.WriteFile(source, []byte("name: changed\nitems: []\n"), 0644))

	replay := createPlanCommand()
	replay.SetArgs([]string{"replay", planPath})
	require.ErrorContains(t, replay.Execute(), "source digest changed")
}

func TestPlanCreateDefaultsOutputAndRejectsMissingSource(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "suite.yaml")
	require.NoError(t, os.WriteFile(source, []byte("name: empty\nitems: []\n"), 0644))

	create := createPlanCommand()
	create.SetArgs([]string{"create", "--source", source})
	require.NoError(t, create.Execute())
	_, err := plan.ReadPlan(source + ".plan.json")
	require.NoError(t, err)

	missing := createPlanCommand()
	missing.SetArgs([]string{"create"})
	require.ErrorContains(t, missing.Execute(), "source is required")
}

func TestPlanReplayWritesFailedResult(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "suite.yaml")
	planPath := filepath.Join(dir, "suite.plan.json")
	resultPath := filepath.Join(dir, "suite.result.json")
	require.NoError(t, os.WriteFile(source, []byte("name: invalid\nitems: [{name: broken}]\n"), 0644))

	create := createPlanCommand()
	create.SetArgs([]string{"create", "--source", source, "--output", planPath})
	require.NoError(t, create.Execute())

	replay := createPlanCommand()
	replay.SetArgs([]string{"replay", planPath, "--result", resultPath})
	require.Error(t, replay.Execute())
	result, err := plan.ReadResult(resultPath)
	require.NoError(t, err)
	require.Equal(t, plan.StatusFailed, result.Status)
	require.NotEmpty(t, result.Error)
	require.NotEmpty(t, result.Environment["go"])
	require.NotEmpty(t, result.Environment["os"])
	require.NotEmpty(t, result.Environment["arch"])
}

func TestPlanCreateRejectsInvalidExtension(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "suite.yaml")
	require.NoError(t, os.WriteFile(source, []byte("name: empty\nitems: []\n"), 0644))

	create := createPlanCommand()
	create.SetArgs([]string{"create", "--source", source, "--extension", "store-git#bad"})
	require.ErrorContains(t, create.Execute(), "extension digest must be")
}
