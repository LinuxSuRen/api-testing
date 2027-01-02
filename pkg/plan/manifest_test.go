package plan

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func validPlan() Plan {
	return NewPlan("plan-1", "demo", "suite.yaml", "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", Execution{Timeout: "30s"})
}

func TestPlanRoundTripAndDigest(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "plan.json")
	expected := validPlan()
	require.NoError(t, WritePlan(path, expected))

	actual, err := ReadPlan(path)
	require.NoError(t, err)
	assert.Equal(t, expected, actual)
	assert.Len(t, Digest(actual), 64)
	assert.Equal(t, Digest(expected), Digest(actual))
}

func TestPlanRejectsUnknownFields(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plan.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"schema":"atest.dev/plan/v1","id":"x","source":{"path":"a","sha256":"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"},"execution":{"seed":1,"offline":true},"unknown":true}`), 0644))
	_, err := ReadPlan(path)
	assert.ErrorContains(t, err, "unknown field")
}

func TestPlanValidationErrors(t *testing.T) {
	tests := []struct {
		name string
		edit func(*Plan)
		want string
	}{
		{name: "schema", edit: func(value *Plan) { value.Schema = "atest.dev/plan/v0" }, want: "unsupported plan schema"},
		{name: "id", edit: func(value *Plan) { value.ID = "" }, want: "plan id is required"},
		{name: "source path", edit: func(value *Plan) { value.Source.Path = "" }, want: "plan source path is required"},
		{name: "source digest", edit: func(value *Plan) { value.Source.SHA256 = "bad" }, want: "lowercase 64-character"},
		{name: "timeout", edit: func(value *Plan) { value.Execution.Timeout = "invalid" }, want: "invalid execution timeout"},
		{name: "extension", edit: func(value *Plan) { value.Extensions = []Extension{{}} }, want: "extension 0 name is required"},
		{name: "extension digest", edit: func(value *Plan) { value.Extensions = []Extension{{Name: "store", Digest: "bad"}} }, want: "extension 0 digest must be"},
	}
	for _, item := range tests {
		t.Run(item.name, func(t *testing.T) {
			value := validPlan()
			item.edit(&value)
			assert.ErrorContains(t, value.Validate(), item.want)
		})
	}
}

func TestParseExtensionSpec(t *testing.T) {
	value, err := ParseExtensionSpec(" store-git@1.2.3#0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef ")
	require.NoError(t, err)
	assert.Equal(t, Extension{Name: "store-git", Version: "1.2.3", Digest: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"}, value)

	value, err = ParseExtensionSpec("terminal")
	require.NoError(t, err)
	assert.Equal(t, Extension{Name: "terminal"}, value)
	assert.ErrorContains(t, func() error { _, err := ParseExtensionSpec(""); return err }(), "specification is required")
	assert.ErrorContains(t, func() error { _, err := ParseExtensionSpec("#bad"); return err }(), "extension digest must be")
}

func TestResultValidation(t *testing.T) {
	start := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	result := NewResult(validPlan(), "run-1", start, start.Add(time.Second), StatusPassed, nil)
	require.NoError(t, result.Validate())

	result.Status = "running"
	assert.ErrorContains(t, result.Validate(), "unsupported result status")
}

func TestResultRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "result.json")
	start := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	expected := NewResult(validPlan(), "run-1", start, start.Add(time.Second), StatusFailed, assert.AnError)
	require.NoError(t, WriteResult(path, expected))

	actual, err := ReadResult(path)
	require.NoError(t, err)
	assert.Equal(t, expected, actual)
}

func TestManifestReadAndWriteErrors(t *testing.T) {
	_, err := ReadPlan(filepath.Join(t.TempDir(), "missing.json"))
	assert.Error(t, err)
	_, err = ReadResult(filepath.Join(t.TempDir(), "missing.json"))
	assert.Error(t, err)
	assert.ErrorContains(t, WritePlan(filepath.Join(t.TempDir(), "invalid.json"), Plan{}), "unsupported plan schema")
}

func TestResultValidationErrors(t *testing.T) {
	start := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		edit func(*Result)
		want string
	}{
		{name: "schema", edit: func(value *Result) { value.Schema = "atest.dev/result/v0" }, want: "unsupported result schema"},
		{name: "identifiers", edit: func(value *Result) { value.RunID = "" }, want: "planId, planDigest, and runId are required"},
		{name: "status", edit: func(value *Result) { value.Status = "running" }, want: "unsupported result status"},
		{name: "time", edit: func(value *Result) { value.FinishedAt = start.Add(-time.Second) }, want: "finishedAt cannot be before"},
	}
	for _, item := range tests {
		t.Run(item.name, func(t *testing.T) {
			value := NewResult(validPlan(), "run-1", start, start.Add(time.Second), StatusPassed, nil)
			item.edit(&value)
			assert.ErrorContains(t, value.Validate(), item.want)
		})
	}
}

func TestFileSHA256(t *testing.T) {
	path := filepath.Join(t.TempDir(), "source.yaml")
	require.NoError(t, os.WriteFile(path, []byte("name: demo\n"), 0644))
	digest, err := FileSHA256(path)
	require.NoError(t, err)
	assert.Equal(t, "8789e7eabb7ba5922a5087c25d315a1e5fbb6b0f97510862579d348428dbd9d4", digest)
}
