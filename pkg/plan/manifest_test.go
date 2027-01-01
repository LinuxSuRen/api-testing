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
	return NewPlan("plan-1", "demo", "suite.yaml", "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", Execution{Seed: 7, Offline: true, Timeout: "30s"})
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

func TestResultValidation(t *testing.T) {
	start := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	result := NewResult(validPlan(), "run-1", start, start.Add(time.Second), StatusPassed, nil)
	require.NoError(t, result.Validate())

	result.Status = "running"
	assert.ErrorContains(t, result.Validate(), "unsupported result status")
}

func TestFileSHA256(t *testing.T) {
	path := filepath.Join(t.TempDir(), "source.yaml")
	require.NoError(t, os.WriteFile(path, []byte("name: demo\n"), 0644))
	digest, err := FileSHA256(path)
	require.NoError(t, err)
	assert.Equal(t, "8789e7eabb7ba5922a5087c25d315a1e5fbb6b0f97510862579d348428dbd9d4", digest)
}
