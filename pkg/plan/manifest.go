/*
Copyright 2027 API Testing Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

	http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

// Package plan contains the versioned, deterministic execution manifests used
// to create and replay test runs.
package plan

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

// SchemaVersion identifies the first stable manifest shape.
const SchemaVersion = "atest.dev/plan/v1"

// Status is the terminal state recorded for a replay.
type Status string

const (
	StatusPassed Status = "passed"
	StatusFailed Status = "failed"
)

// Plan describes the inputs and options required to replay a test run.
type Plan struct {
	Schema     string            `json:"schema"`
	ID         string            `json:"id"`
	Name       string            `json:"name,omitempty"`
	Source     Source            `json:"source"`
	Execution  Execution         `json:"execution"`
	Extensions []Extension       `json:"extensions,omitempty"`
	Metadata   map[string]string `json:"metadata,omitempty"`
}

// Source identifies the local test suite used by a plan.
type Source struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

// Execution contains options that affect deterministic replay.
type Execution struct {
	Timeout string `json:"timeout,omitempty"`
}

// Extension records a dependency that can affect execution.
type Extension struct {
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
	Digest  string `json:"digest,omitempty"`
}

// ParseExtensionSpec parses name[@version][#sha256] metadata from the CLI.
func ParseExtensionSpec(value string) (Extension, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return Extension{}, errors.New("extension specification is required")
	}
	parts := strings.SplitN(value, "#", 2)
	nameVersion := strings.TrimSpace(parts[0])
	digest := ""
	if len(parts) == 2 {
		digest = strings.TrimSpace(parts[1])
		if !sha256Pattern.MatchString(digest) {
			return Extension{}, errors.New("extension digest must be a lowercase 64-character hexadecimal digest")
		}
	}
	parts = strings.SplitN(nameVersion, "@", 2)
	name := strings.TrimSpace(parts[0])
	if name == "" {
		return Extension{}, errors.New("extension name is required")
	}
	version := ""
	if len(parts) == 2 {
		version = strings.TrimSpace(parts[1])
	}
	return Extension{Name: name, Version: version, Digest: digest}, nil
}

// Result records the outcome of a replay.
type Result struct {
	Schema      string            `json:"schema"`
	PlanID      string            `json:"planId"`
	PlanDigest  string            `json:"planDigest"`
	RunID       string            `json:"runId"`
	StartedAt   time.Time         `json:"startedAt"`
	FinishedAt  time.Time         `json:"finishedAt"`
	Status      Status            `json:"status"`
	Error       string            `json:"error,omitempty"`
	Environment map[string]string `json:"environment,omitempty"`
}

var sha256Pattern = regexp.MustCompile(`^[a-f0-9]{64}$`)

// Validate checks the compatibility and required fields of a plan.
func (p Plan) Validate() error {
	if p.Schema != SchemaVersion {
		return fmt.Errorf("unsupported plan schema %q", p.Schema)
	}
	if strings.TrimSpace(p.ID) == "" {
		return errors.New("plan id is required")
	}
	if strings.TrimSpace(p.Source.Path) == "" {
		return errors.New("plan source path is required")
	}
	if !sha256Pattern.MatchString(p.Source.SHA256) {
		return errors.New("plan source sha256 must be a lowercase 64-character hexadecimal digest")
	}
	if p.Execution.Timeout != "" {
		if _, err := time.ParseDuration(p.Execution.Timeout); err != nil {
			return fmt.Errorf("invalid execution timeout: %w", err)
		}
	}
	for i, extension := range p.Extensions {
		if strings.TrimSpace(extension.Name) == "" {
			return fmt.Errorf("extension %d name is required", i)
		}
		if extension.Digest != "" && !sha256Pattern.MatchString(extension.Digest) {
			return fmt.Errorf("extension %d digest must be a lowercase 64-character hexadecimal digest", i)
		}
	}
	return nil
}

// Validate checks the compatibility and required fields of a result.
func (r Result) Validate() error {
	if r.Schema != SchemaVersion {
		return fmt.Errorf("unsupported result schema %q", r.Schema)
	}
	if strings.TrimSpace(r.PlanID) == "" || strings.TrimSpace(r.PlanDigest) == "" || strings.TrimSpace(r.RunID) == "" {
		return errors.New("result planId, planDigest, and runId are required")
	}
	if r.Status != StatusPassed && r.Status != StatusFailed {
		return fmt.Errorf("unsupported result status %q", r.Status)
	}
	if r.FinishedAt.Before(r.StartedAt) {
		return errors.New("result finishedAt cannot be before startedAt")
	}
	return nil
}

// NewPlan constructs a plan with the current schema version.
func NewPlan(id, name, sourcePath, sourceSHA string, execution Execution) Plan {
	return Plan{Schema: SchemaVersion, ID: id, Name: name, Source: Source{Path: sourcePath, SHA256: sourceSHA}, Execution: execution}
}

// NewResult constructs a result with the current schema version.
func NewResult(plan Plan, runID string, startedAt, finishedAt time.Time, status Status, runErr error) Result {
	result := Result{
		Schema:     SchemaVersion,
		PlanID:     plan.ID,
		PlanDigest: Digest(plan),
		RunID:      runID,
		StartedAt:  startedAt.UTC(),
		FinishedAt: finishedAt.UTC(),
		Status:     status,
		Environment: map[string]string{
			"go":   runtime.Version(),
			"os":   runtime.GOOS,
			"arch": runtime.GOARCH,
		},
	}
	if runErr != nil {
		result.Error = runErr.Error()
	}
	return result
}

// Digest returns the SHA-256 digest of the canonical plan JSON.
func Digest(p Plan) string {
	data, err := json.Marshal(p)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// FileSHA256 calculates the digest of a local source file.
func FileSHA256(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err = io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

// WritePlan writes a validated plan atomically as indented JSON.
func WritePlan(path string, p Plan) error {
	if err := p.Validate(); err != nil {
		return err
	}
	return writeJSON(path, p)
}

// ReadPlan loads and validates a plan.
func ReadPlan(path string) (Plan, error) {
	var result Plan
	if err := readJSON(path, &result); err != nil {
		return result, err
	}
	return result, result.Validate()
}

// WriteResult writes a validated result atomically as indented JSON.
func WriteResult(path string, result Result) error {
	if err := result.Validate(); err != nil {
		return err
	}
	return writeJSON(path, result)
}

// ReadResult loads and validates a result.
func ReadResult(path string) (Result, error) {
	var result Result
	if err := readJSON(path, &result); err != nil {
		return result, err
	}
	return result, result.Validate()
}

func writeJSON(path string, value interface{}) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err = os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".manifest-*")
	if err != nil {
		return err
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if _, err = temp.Write(data); err == nil {
		err = temp.Close()
	} else {
		_ = temp.Close()
	}
	if err != nil {
		return err
	}
	return os.Rename(tempName, path)
}

func readJSON(path string, target interface{}) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.DisallowUnknownFields()
	return decoder.Decode(target)
}
