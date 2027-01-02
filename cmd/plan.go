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

package cmd

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/linuxsuren/api-testing/pkg/plan"
	"github.com/spf13/cobra"
)

type planOptions struct {
	source     string
	output     string
	name       string
	timeout    time.Duration
	extensions []string
}

func createPlanCommand() *cobra.Command {
	command := &cobra.Command{Use: "plan", Short: "Create and replay deterministic test plans"}
	command.AddCommand(createPlanCreateCommand(), createPlanValidateCommand(), createPlanReplayCommand())
	return command
}

func createPlanCreateCommand() *cobra.Command {
	opt := &planOptions{}
	command := &cobra.Command{
		Use:   "create",
		Short: "Create a versioned plan from a local test suite",
		Args:  cobra.NoArgs,
		RunE: func(command *cobra.Command, _ []string) error {
			if strings.TrimSpace(opt.source) == "" {
				return errors.New("source is required")
			}
			if opt.output == "" {
				opt.output = opt.source + ".plan.json"
			}
			digest, err := plan.FileSHA256(opt.source)
			if err != nil {
				return err
			}
			id := fmt.Sprintf("plan-%s", digest[:16])
			relative, err := filepath.Rel(filepath.Dir(opt.output), opt.source)
			if err != nil {
				return err
			}
			extensions, err := parsePlanExtensions(opt.extensions)
			if err != nil {
				return err
			}
			manifest := plan.NewPlan(id, opt.name, relative, digest, plan.Execution{Timeout: formatDuration(opt.timeout)})
			manifest.Extensions = extensions
			if err = plan.WritePlan(opt.output, manifest); err != nil {
				return err
			}
			command.Printf("created plan %s\n", opt.output)
			return nil
		},
	}
	flags := command.Flags()
	flags.StringVar(&opt.source, "source", "", "Local test suite path")
	flags.StringVar(&opt.output, "output", "", "Plan output path")
	flags.StringVar(&opt.name, "name", "", "Human-readable plan name")
	flags.DurationVar(&opt.timeout, "request-timeout", 0, "Per-request timeout recorded in the plan")
	flags.StringArrayVar(&opt.extensions, "extension", nil, "Extension snapshot as name[@version][#sha256], repeatable")
	return command
}

func createPlanValidateCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "validate <plan.json>",
		Short: "Validate a versioned plan",
		Args:  cobra.ExactArgs(1),
		RunE: func(command *cobra.Command, args []string) error {
			manifest, err := plan.ReadPlan(args[0])
			if err != nil {
				return err
			}
			command.Printf("valid plan %s (%s)\n", manifest.ID, plan.Digest(manifest))
			return nil
		},
	}
}

func createPlanReplayCommand() *cobra.Command {
	var resultPath string
	command := &cobra.Command{
		Use:   "replay <plan.json>",
		Short: "Replay a local test plan and write its result manifest",
		Args:  cobra.ExactArgs(1),
		RunE: func(command *cobra.Command, args []string) error {
			manifest, err := plan.ReadPlan(args[0])
			if err != nil {
				return err
			}
			if resultPath == "" {
				resultPath = strings.TrimSuffix(args[0], filepath.Ext(args[0])) + ".result.json"
			}
			sourcePath := manifest.Source.Path
			if !filepath.IsAbs(sourcePath) {
				sourcePath = filepath.Join(filepath.Dir(args[0]), sourcePath)
			}
			currentDigest, err := plan.FileSHA256(sourcePath)
			if err != nil {
				return err
			}
			if currentDigest != manifest.Source.SHA256 {
				return fmt.Errorf("source digest changed for %s", sourcePath)
			}

			started := time.Now().UTC()
			runCommand := createRunCommand()
			runCommand.SetOut(command.OutOrStdout())
			runCommand.SetErr(command.ErrOrStderr())
			runArgs := []string{"--pattern", sourcePath}
			if manifest.Execution.Timeout != "" {
				runArgs = append(runArgs, "--request-timeout", manifest.Execution.Timeout)
			}
			runCommand.SetArgs(runArgs)
			runErr := runCommand.Execute()
			finished := time.Now().UTC()
			status := plan.StatusPassed
			if runErr != nil {
				status = plan.StatusFailed
			}
			result := plan.NewResult(manifest, fmt.Sprintf("run-%d", started.UnixNano()), started, finished, status, runErr)
			if writeErr := plan.WriteResult(resultPath, result); writeErr != nil {
				return writeErr
			}
			command.Printf("wrote result %s\n", resultPath)
			return runErr
		},
	}
	command.Flags().StringVar(&resultPath, "result", "", "Result manifest output path")
	return command
}

func formatDuration(value time.Duration) string {
	if value == 0 {
		return ""
	}
	return value.String()
}

func parsePlanExtensions(values []string) ([]plan.Extension, error) {
	result := make([]plan.Extension, 0, len(values))
	for _, value := range values {
		extension, err := plan.ParseExtensionSpec(value)
		if err != nil {
			return nil, err
		}
		result = append(result, extension)
	}
	return result, nil
}
