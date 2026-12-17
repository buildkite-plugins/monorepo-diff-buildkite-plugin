package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/buildkite/bintest/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// validatePipelineWithAgent runs buildkite-agent pipeline upload --dry-run
// to verify the generated YAML is structurally valid. Skips gracefully if
// buildkite-agent is not installed.
func validatePipelineWithAgent(t *testing.T, pipelinePath string) {
	t.Helper()
	agentPath, err := exec.LookPath("buildkite-agent")
	if err != nil {
		t.Log("buildkite-agent not installed; skipping dry-run validation")
		return
	}
	// --agent-access-token is required by the agent even for --dry-run; "dummy" satisfies the check without a real token
	cmd := exec.Command(agentPath, "pipeline", "upload", pipelinePath, "--dry-run", "--agent-access-token", "dummy")
	out, err := cmd.CombinedOutput()
	t.Log(string(out))
	require.NoError(t, err, "Buildkite rejected generated YAML")
}

func mockGeneratePipeline(steps []Step, plugin Plugin) (*os.File, bool, error) {
	mockFile, err := os.Create("pipeline.txt")
	if err != nil {
		return nil, false, err
	}

	_, err = mockFile.WriteString(`steps:
  - command: echo "hello"
`)
	if err != nil {
		return nil, false, err
	}

	if err := mockFile.Close(); err != nil {
		return nil, false, err
	}

	return mockFile, true, nil
}

func TestUploadPipelineCallsBuildkiteAgentCommand(t *testing.T) {
	plugin := Plugin{Diff: "echo ./foo-service", Interpolation: true}

	agent, err := bintest.NewMock("buildkite-agent")
	require.NoError(t, err)

	oldPath := os.Getenv("PATH")
	t.Cleanup(func() { _ = os.Setenv("PATH", oldPath) })
	_ = os.Setenv("PATH", filepath.Dir(agent.Path)+":"+oldPath)

	agent.
		Expect("pipeline", "upload", "pipeline.txt").
		AndExitWith(0)

	cmd, args, err := uploadPipeline(plugin, mockGeneratePipeline)

	assert.Equal(t, "buildkite-agent", cmd)
	assert.Equal(t, []string{"pipeline", "upload", "pipeline.txt"}, args)
	assert.NoError(t, err)

	require.NoError(t, agent.CheckAndClose(t))
}

func TestUploadPipelineCallsBuildkiteAgentCommandWithInterpolation(t *testing.T) {
	plugin := Plugin{Diff: "echo ./foo-service", Interpolation: false}

	agent, err := bintest.NewMock("buildkite-agent")
	require.NoError(t, err)

	oldPath := os.Getenv("PATH")
	t.Cleanup(func() { _ = os.Setenv("PATH", oldPath) })
	_ = os.Setenv("PATH", filepath.Dir(agent.Path)+":"+oldPath)

	agent.
		Expect("pipeline", "upload", "pipeline.txt", "--no-interpolation").
		AndExitWith(0)

	cmd, args, err := uploadPipeline(plugin, mockGeneratePipeline)

	assert.Equal(t, "buildkite-agent", cmd)
	assert.Equal(t, []string{"pipeline", "upload", "pipeline.txt", "--no-interpolation"}, args)
	assert.NoError(t, err)

	require.NoError(t, agent.CheckAndClose(t))
}

func TestUploadPipelineCancelsIfThereIsNoDiffOutput(t *testing.T) {
	plugin := Plugin{Diff: "echo"}
	cmd, args, err := uploadPipeline(plugin, mockGeneratePipeline)

	assert.Equal(t, "", cmd)
	assert.Equal(t, []string{}, args)
	assert.Equal(t, nil, err)
}

func TestUploadPipelineWithEmptyGeneratedPipeline(t *testing.T) {
	plugin := Plugin{Diff: "echo ./bar-service"}
	cmd, args, err := uploadPipeline(plugin, generatePipeline)

	assert.Equal(t, "", cmd)
	assert.Equal(t, []string{}, args)
	assert.Equal(t, nil, err)
}

// TestUploadPipelineUploadsSkipOnlyPipeline locks in an intentional behaviour
// change: previously, if no watch matched and there was no default step,
// nothing was uploaded. With skip_on_no_changes enabled, an unmatched watch
// now produces a skip-placeholder step, so the pipeline has content and gets
// uploaded even though nothing "really" matched.
func TestUploadPipelineUploadsSkipOnlyPipeline(t *testing.T) {
	plugin := Plugin{
		Diff:            "echo ./bar-service",
		Interpolation:   true,
		SkipOnNoChanges: true,
		Watch: []WatchConfig{
			{
				Paths: []string{"unrelated/"},
				Steps: []Step{{Command: "echo should-not-run"}},
			},
		},
	}

	agent, err := bintest.NewMock("buildkite-agent")
	require.NoError(t, err)

	oldPath := os.Getenv("PATH")
	t.Cleanup(func() { _ = os.Setenv("PATH", oldPath) })
	_ = os.Setenv("PATH", filepath.Dir(agent.Path)+":"+oldPath)

	agent.
		Expect("pipeline", "upload", bintest.MatchAny()).
		AndExitWith(0)

	cmd, args, err := uploadPipeline(plugin, generatePipeline)

	assert.Equal(t, "buildkite-agent", cmd)
	require.Len(t, args, 3)
	assert.Equal(t, []string{"pipeline", "upload"}, args[:2])
	assert.NoError(t, err)

	require.NoError(t, agent.CheckAndClose(t))
}

func TestDiff(t *testing.T) {
	want := []string{
		"services/foo/serverless.yml",
		"services/bar/config.yml",
		"ops/bar/config.yml",
		"README.md",
	}

	got, err := diff(`printf 'services/foo/serverless.yml\nservices/bar/config.yml\n\nops/bar/config.yml\nREADME.md\n'`)

	assert.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestDiffWithSubshell(t *testing.T) {
	want := []string{
		"user-service/infrastructure/cloudfront.yaml",
		"user-service/my config/settings.yaml",
		"user-service/serverless.yaml",
	}
	got, err := diff("cat e2e/multiple-paths")
	assert.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestDiffRealisticGitOutput(t *testing.T) {
	// Fixture mirrors git diff --name-only output: plain paths, C-style
	// quoted paths (tab, octal emoji), and paths with spaces.
	want := []string{
		"normal/path.go",
		"path/with\tescape.go",
		"directory/File Name With Spaces.md",
		"projects/17_🪁_emoji.py",
		"another dir/some file.txt",
	}
	got, err := diff("cat e2e/diff-output-realistic")
	assert.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestDiffWithQuotedPaths(t *testing.T) {
	want := []string{
		"projects/test/pages/17_🪁_testfile.py",
		"normal/file.txt",
	}
	got, err := diff(`printf '"projects/test/pages/17_\360\237\252\201_testfile.py"\nnormal/file.txt\n'`)
	assert.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestDiffWithSpacesInFilenames(t *testing.T) {
	// Simulates git diff --name-only output with one filename per line,
	// where some filenames contain spaces.
	want := []string{
		"directory/File Name With Spaces.md",
		"another dir/some file.txt",
		"no-spaces.go",
	}

	// printf produces newline-separated output, just like git diff --name-only
	got, err := diff(`printf 'directory/File Name With Spaces.md\nanother dir/some file.txt\nno-spaces.go\n'`)
	assert.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestDiffSingleFile(t *testing.T) {
	want := []string{
		"services/foo/serverless.yml",
	}

	got, err := diff(`printf 'services/foo/serverless.yml\n'`)
	assert.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestDiffWithSpacesInFilenamesSingleFile(t *testing.T) {
	want := []string{
		"directory/File Name With Spaces.md",
	}

	// printf produces newline-separated output, just like git diff --name-only
	got, err := diff(`printf 'directory/File Name With Spaces.md\n'`)
	assert.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestDiffEmptyOutput(t *testing.T) {
	got, err := diff(`printf ''`)
	assert.NoError(t, err)
	assert.Equal(t, []string{}, got)
}

func TestDiffWhitespaceOnlyOutput(t *testing.T) {
	got, err := diff(`printf '\n\n\n'`)
	assert.NoError(t, err)
	assert.Equal(t, []string{}, got)
}

func TestDiffWhitespaceOnlyNoNewlines(t *testing.T) {
	got, err := diff(`printf '   \t  '`)
	assert.NoError(t, err)
	assert.Equal(t, []string{}, got)
}

func TestDiffSingleFileNoTrailingNewline(t *testing.T) {
	// Legacy compat: custom diff commands may not emit a trailing newline
	want := []string{"services/foo/serverless.yml"}
	got, err := diff(`printf 'services/foo/serverless.yml'`)
	assert.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestDiffWindowsLineEndings(t *testing.T) {
	want := []string{
		"services/foo/file.go",
		"services/bar/file.go",
	}
	got, err := diff(`printf 'services/foo/file.go\r\nservices/bar/file.go\r\n'`)
	assert.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestDiffQuotedPathsWithSpaces(t *testing.T) {
	// Git C-style quotes paths with special chars; spaces alone don't trigger quoting,
	// but paths with both spaces and special chars will be quoted.
	want := []string{
		"projects/my docs/17_🪁_file.py",
		"normal/file.txt",
	}
	got, err := diff(`printf '"projects/my docs/17_\360\237\252\201_file.py"\nnormal/file.txt\n'`)
	assert.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestStepsToTriggerWithEmojiPaths(t *testing.T) {
	watch := []WatchConfig{
		{
			Paths: []string{"projects/**"},
			Steps: []Step{{Trigger: "test-pipeline"}},
		},
	}

	changedFiles := []string{
		"projects/test/pages/17_🪁_testfile.py",
		"other/file.txt",
	}

	steps, err := stepsToTrigger(changedFiles, watch, false)
	assert.NoError(t, err)
	assert.Equal(t, []Step{{Trigger: "test-pipeline"}}, steps)
}

func TestPipelinesToTriggerGetsListOfPipelines(t *testing.T) {
	want := []string{"service-1", "service-2", "service-4"}

	watch := []WatchConfig{
		{
			Paths: []string{"watch-path-1"},
			Steps: []Step{{Trigger: "service-1"}},
		},
		{
			Paths: []string{"watch-path-2/", "watch-path-3/", "watch-path-4"},
			Steps: []Step{{Trigger: "service-2"}},
		},
		{
			Paths: []string{"watch-path-5"},
			Steps: []Step{{Trigger: "service-3"}},
		},
		{
			Paths: []string{"watch-path-2"},
			Steps: []Step{{Trigger: "service-4"}},
		},
	}

	changedFiles := []string{
		"watch-path-1/text.txt",
		"watch-path-2/.gitignore",
		"watch-path-2/src/index.go",
		"watch-path-4/test/index_test.go",
	}

	pipelines, err := stepsToTrigger(changedFiles, watch, false)
	assert.NoError(t, err)
	var got []string

	for _, v := range pipelines {
		got = append(got, v.Trigger)
	}

	assert.Equal(t, want, got)
}

func TestPipelinesStepsToTrigger(t *testing.T) {
	testCases := map[string]struct {
		ChangedFiles []string
		WatchConfigs []WatchConfig
		Expected     []Step
	}{
		"service-1": {
			ChangedFiles: []string{
				"watch-path-1/text.txt",
				"watch-path-2/.gitignore",
			},
			WatchConfigs: []WatchConfig{{
				Paths: []string{"watch-path-1"},
				Steps: []Step{{Trigger: "service-1"}},
			}},
			Expected: []Step{
				{Trigger: "service-1"},
			},
		},
		"service-1-2": {
			ChangedFiles: []string{
				"watch-path-1/text.txt",
				"watch-path-2/.gitignore",
			},
			WatchConfigs: []WatchConfig{
				{
					Paths: []string{"watch-path-1"},
					Steps: []Step{{Trigger: "service-1"}},
				},
				{
					Paths: []string{"watch-path-2"},
					Steps: []Step{{Trigger: "service-2"}},
				},
			},
			Expected: []Step{
				{Trigger: "service-1"},
				{Trigger: "service-2"},
			},
		},
		"extension wildcard": {
			ChangedFiles: []string{
				"text.txt",
				".gitignore",
			},
			WatchConfigs: []WatchConfig{
				{
					Paths: []string{"*.txt"},
					Steps: []Step{{Trigger: "txt"}},
				},
			},
			Expected: []Step{
				{Trigger: "txt"},
			},
		},
		"extension wildcard in subdir": {
			ChangedFiles: []string{
				"docs/text.txt",
			},
			WatchConfigs: []WatchConfig{
				{
					Paths: []string{"docs/*.txt"},
					Steps: []Step{{Trigger: "txt"}},
				},
			},
			Expected: []Step{
				{Trigger: "txt"},
			},
		},
		"directory wildcard": {
			ChangedFiles: []string{
				"docs/text.txt",
			},
			WatchConfigs: []WatchConfig{
				{
					Paths: []string{"**/text.txt"},
					Steps: []Step{{Trigger: "txt"}},
				},
			},
			Expected: []Step{
				{Trigger: "txt"},
			},
		},
		"directory and extension wildcard": {
			ChangedFiles: []string{
				"package/other.txt",
			},
			WatchConfigs: []WatchConfig{
				{
					Paths: []string{"*/*.txt"},
					Steps: []Step{{Trigger: "txt"}},
				},
			},
			Expected: []Step{
				{Trigger: "txt"},
			},
		},
		"double directory and extension wildcard": {
			ChangedFiles: []string{
				"package/docs/other.txt",
			},
			WatchConfigs: []WatchConfig{
				{
					Paths: []string{"**/*.txt"},
					Steps: []Step{{Trigger: "txt"}},
				},
			},
			Expected: []Step{
				{Trigger: "txt"},
			},
		},
		"default configuration": {
			ChangedFiles: []string{
				"unmatched/file.txt",
			},
			WatchConfigs: []WatchConfig{
				{
					Paths: []string{"app/"},
					Steps: []Step{{Trigger: "app-deploy"}},
				},
				{
					Paths: []string{"test/bin/"},
					Steps: []Step{{Command: "echo Make Changes to Bin"}},
				},
				{
					Default: struct{}{},
					Steps:   []Step{{Command: "buildkite-agent pipeline upload other_tests.yml"}},
				},
			},
			Expected: []Step{
				{Command: "buildkite-agent pipeline upload other_tests.yml"},
			},
		},
		"skips service-2": {
			ChangedFiles: []string{
				"watch-path/text.txt",
			},
			WatchConfigs: []WatchConfig{
				{
					Paths: []string{"watch-path"},
					Steps: []Step{{Trigger: "service-1"}},
				},
				{
					Paths:     []string{"watch-path"},
					SkipPaths: []string{"watch-path/text.txt"},
					Steps:     []Step{{Trigger: "service-2"}},
				},
			},
			Expected: []Step{
				{Trigger: "service-1"},
			},
		},
		"skips extension wildcard": {
			ChangedFiles: []string{
				"text.secret.txt",
			},
			WatchConfigs: []WatchConfig{
				{
					Paths: []string{"*.txt"},
					Steps: []Step{{Trigger: "service-1"}},
				},
				{
					Paths:     []string{"*.txt"},
					SkipPaths: []string{"*.secret.txt"},
					Steps:     []Step{{Trigger: "service-2"}},
				},
			},
			Expected: []Step{
				{Trigger: "service-1"},
			},
		},
		"skips extension wildcard in subdir": {
			ChangedFiles: []string{
				"docs/text.secret.txt",
			},
			WatchConfigs: []WatchConfig{
				{
					Paths: []string{"**/*.txt"},
					Steps: []Step{{Trigger: "service-1"}},
				},
				{
					Paths:     []string{"**/*.txt"},
					SkipPaths: []string{"docs/*.txt"},
					Steps:     []Step{{Trigger: "service-2"}},
				},
			},
			Expected: []Step{
				{Trigger: "service-1"},
			},
		},
		"step is included even when one of the files is skipped": {
			ChangedFiles: []string{
				"docs/text.secret.txt",
				"docs/text.txt",
			},
			WatchConfigs: []WatchConfig{
				{
					Paths: []string{"**/*.txt"},
					Steps: []Step{{Trigger: "service-1"}},
				},
				{
					Paths:     []string{"**/*.txt"},
					SkipPaths: []string{"docs/*.secret.txt"},
					Steps:     []Step{{Trigger: "service-2"}},
				},
			},
			Expected: []Step{
				{Trigger: "service-1"},
				{Trigger: "service-2"},
			},
		},
		"fails if not path is included": {
			ChangedFiles: []string{
				"docs/text.txt",
			},
			WatchConfigs: []WatchConfig{
				{
					SkipPaths: []string{"docs/*.secret.txt"},
					Steps:     []Step{{Trigger: "service-1"}},
				},
			},
			Expected: []Step{},
		},
		"step is not included if except path is set": {
			ChangedFiles: []string{
				"main/test/test.txt",
				"main/test/test2.txt",
				"main/other/other.txt",
			},
			WatchConfigs: []WatchConfig{
				{
					Paths:       []string{"**/*"},
					ExceptPaths: []string{"main/other/**/*"},
					Steps:       []Step{{Trigger: "service-1"}},
				},
				{
					Paths: []string{"main/other/**/*"},
					Steps: []Step{{Trigger: "service-2"}},
				},
			},
			Expected: []Step{
				{Trigger: "service-2"},
			},
		},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			steps, err := stepsToTrigger(tc.ChangedFiles, tc.WatchConfigs, false)
			assert.NoError(t, err)
			assert.Equal(t, tc.Expected, steps)
		})
	}
}

func TestStepsToTriggerSkipOnNoChanges(t *testing.T) {
	testCases := map[string]struct {
		ChangedFiles    []string
		WatchConfigs    []WatchConfig
		SkipOnNoChanges bool
		Expected        []Step
	}{
		"unmatched step is emitted with skip when enabled": {
			ChangedFiles: []string{"app/main.go"},
			WatchConfigs: []WatchConfig{
				{
					Paths: []string{"services/"},
					Steps: []Step{{Trigger: "deploy-services"}},
				},
				{
					Paths: []string{"app/"},
					Steps: []Step{{Trigger: "deploy-app"}},
				},
			},
			SkipOnNoChanges: true,
			Expected: []Step{
				{Trigger: "deploy-services", Skip: skipNoChangesMessage},
				{Trigger: "deploy-app"},
			},
		},
		"unmatched step is omitted when disabled (legacy behaviour)": {
			ChangedFiles: []string{"app/main.go"},
			WatchConfigs: []WatchConfig{
				{
					Paths: []string{"services/"},
					Steps: []Step{{Trigger: "deploy-services"}},
				},
				{
					Paths: []string{"app/"},
					Steps: []Step{{Trigger: "deploy-app"}},
				},
			},
			SkipOnNoChanges: false,
			Expected: []Step{
				{Trigger: "deploy-app"},
			},
		},
		"matched step is never marked skipped": {
			ChangedFiles: []string{"services/main.go"},
			WatchConfigs: []WatchConfig{
				{
					Paths: []string{"services/"},
					Steps: []Step{{Trigger: "deploy-services"}},
				},
			},
			SkipOnNoChanges: true,
			Expected: []Step{
				{Trigger: "deploy-services"},
			},
		},
		"excepted watch stays fully omitted when disabled (legacy behaviour)": {
			ChangedFiles: []string{"main/other/file.txt"},
			WatchConfigs: []WatchConfig{
				{
					Paths:       []string{"**/*"},
					ExceptPaths: []string{"main/other/**/*"},
					Steps:       []Step{{Trigger: "service-1"}},
				},
			},
			SkipOnNoChanges: false,
			Expected:        []Step{},
		},
		"excepted watch is emitted with a distinct skip reason when enabled": {
			ChangedFiles: []string{"main/other/file.txt"},
			WatchConfigs: []WatchConfig{
				{
					Paths:       []string{"**/*"},
					ExceptPaths: []string{"main/other/**/*"},
					Steps:       []Step{{Trigger: "service-1"}},
				},
			},
			SkipOnNoChanges: true,
			Expected: []Step{
				{Trigger: "service-1", Skip: skipExceptPathMessage},
			},
		},
		"default watch still fires when nothing matches, skipped placeholders don't count as a match": {
			ChangedFiles: []string{"unmatched/file.txt"},
			WatchConfigs: []WatchConfig{
				{
					Paths: []string{"app/"},
					Steps: []Step{{Trigger: "app-deploy"}},
				},
				{
					Default: struct{}{},
					Steps:   []Step{{Command: "buildkite-agent pipeline upload other_tests.yml"}},
				},
			},
			SkipOnNoChanges: true,
			Expected: []Step{
				{Trigger: "app-deploy", Skip: skipNoChangesMessage},
				{Command: "buildkite-agent pipeline upload other_tests.yml"},
			},
		},
		"group step is emitted with skip when its watch path doesn't match": {
			ChangedFiles: []string{"app/main.go"},
			WatchConfigs: []WatchConfig{
				{
					Paths: []string{"services/"},
					Steps: []Step{{
						Group: "CI/CD Infrastructure",
						Key:   "group:cicd",
						Steps: []Step{
							{Command: "echo deploy"},
						},
					}},
				},
				{
					Paths: []string{"app/"},
					Steps: []Step{{
						Command:   "echo build-app",
						DependsOn: "group:cicd",
					}},
				},
			},
			SkipOnNoChanges: true,
			Expected: []Step{
				{
					Group: "CI/CD Infrastructure",
					Key:   "group:cicd",
					Skip:  skipNoChangesMessage,
					Steps: []Step{
						{Command: "echo deploy"},
					},
				},
				{
					Command:   "echo build-app",
					DependsOn: "group:cicd",
				},
			},
		},
		"changes excluded entirely by skip_path get a distinct skip reason, not 'no changes detected'": {
			ChangedFiles: []string{"services/api/README.md"},
			WatchConfigs: []WatchConfig{
				{
					Paths:     []string{"services/api/"},
					SkipPaths: []string{"services/api/README.md"},
					Steps:     []Step{{Trigger: "deploy-api"}},
				},
			},
			SkipOnNoChanges: true,
			Expected: []Step{
				{Trigger: "deploy-api", Skip: skipPathExcludedMessage},
			},
		},
		"watch entry with no path configured is not injected as a skip placeholder": {
			ChangedFiles: []string{"vendor/lib.go"},
			WatchConfigs: []WatchConfig{
				{
					SkipPaths: []string{"vendor/"},
					Steps:     []Step{{Command: "echo deploy-something"}},
				},
			},
			SkipOnNoChanges: true,
			Expected:        []Step{},
		},
		"two watch entries sharing a key don't produce duplicate steps when only one matches": {
			ChangedFiles: []string{"path-a/main.go"},
			WatchConfigs: []WatchConfig{
				{
					Paths: []string{"path-a/"},
					Steps: []Step{{
						Group: "Deploy",
						Key:   "group:deploy",
						Steps: []Step{{Command: "echo deploy"}},
					}},
				},
				{
					Paths: []string{"path-b/"},
					Steps: []Step{{
						Group: "Deploy",
						Key:   "group:deploy",
						Steps: []Step{{Command: "echo deploy"}},
					}},
				},
			},
			SkipOnNoChanges: true,
			Expected: []Step{
				{
					Group: "Deploy",
					Key:   "group:deploy",
					Steps: []Step{{Command: "echo deploy"}},
				},
			},
		},
		"two watch entries sharing a key that both genuinely match are not silently collapsed": {
			ChangedFiles: []string{"path-a/main.go", "path-b/main.go"},
			WatchConfigs: []WatchConfig{
				{
					Paths: []string{"path-a/"},
					Steps: []Step{{Command: "echo a", Key: "dup"}},
				},
				{
					Paths: []string{"path-b/"},
					Steps: []Step{{Command: "echo b", Key: "dup"}},
				},
			},
			SkipOnNoChanges: true,
			Expected: []Step{
				{Command: "echo a", Key: "dup"},
				{Command: "echo b", Key: "dup"},
			},
		},
		"two watch entries sharing a key that both go unmatched keep the more specific skip_path reason": {
			ChangedFiles: []string{"other/file.txt", "path-b/README.md"},
			WatchConfigs: []WatchConfig{
				{
					Paths: []string{"path-a/"},
					Steps: []Step{{Command: "echo a", Key: "dup"}},
				},
				{
					Paths:     []string{"path-b/"},
					SkipPaths: []string{"path-b/README.md"},
					Steps:     []Step{{Command: "echo b", Key: "dup"}},
				},
			},
			SkipOnNoChanges: true,
			Expected: []Step{
				{Command: "echo b", Key: "dup", Skip: skipPathExcludedMessage},
			},
		},
		"a skip placeholder appended first is replaced in place by a later real match sharing the same key": {
			ChangedFiles: []string{"services/main.go"},
			WatchConfigs: []WatchConfig{
				{
					Paths: []string{"app/"},
					Steps: []Step{{Key: "shared-key", Trigger: "placeholder-first"}},
				},
				{
					Paths: []string{"services/"},
					Steps: []Step{{Key: "shared-key", Trigger: "real-match-second"}},
				},
			},
			SkipOnNoChanges: true,
			Expected: []Step{
				{Key: "shared-key", Trigger: "real-match-second"},
			},
		},
		"a chain of watches sharing a key converges on the real match regardless of collision order": {
			ChangedFiles: []string{"docs/generated/api.md", "services/main.go"},
			WatchConfigs: []WatchConfig{
				{
					// Doesn't match any changed file -> "no changes" placeholder.
					Paths: []string{"unrelated/"},
					Steps: []Step{{Key: "shared-key", Trigger: "step-a"}},
				},
				{
					// Matches docs/generated/api.md, but that match is skip_path-excluded
					// -> more specific placeholder, supersedes step-a's in place.
					Paths:     []string{"docs/"},
					SkipPaths: []string{"docs/generated/"},
					Steps:     []Step{{Key: "shared-key", Trigger: "step-b"}},
				},
				{
					// Real match -> supersedes step-b's placeholder in place.
					Paths: []string{"services/"},
					Steps: []Step{{Key: "shared-key", Trigger: "step-c"}},
				},
				{
					// Doesn't match -> would-be placeholder, but a real match already
					// holds this key, so it's dropped rather than overwriting step-c.
					Paths: []string{"still-unrelated/"},
					Steps: []Step{{Key: "shared-key", Trigger: "step-d"}},
				},
			},
			SkipOnNoChanges: true,
			Expected: []Step{
				{Key: "shared-key", Trigger: "step-c"},
			},
		},
		"except-path placeholder outranks a same-key no-changes placeholder (no-changes recorded first)": {
			ChangedFiles: []string{"b/config.yml"},
			WatchConfigs: []WatchConfig{
				{
					// Doesn't match -> "no changes" placeholder, recorded first.
					Paths: []string{"a/"},
					Steps: []Step{{Command: "echo a", Key: "dup"}},
				},
				{
					// Excepted -> more specific placeholder, recorded second.
					Paths:       []string{"b/"},
					ExceptPaths: []string{"b/config.yml"},
					Steps:       []Step{{Command: "echo b", Key: "dup"}},
				},
			},
			SkipOnNoChanges: true,
			Expected: []Step{
				{Command: "echo b", Key: "dup", Skip: skipExceptPathMessage},
			},
		},
		"except-path placeholder outranks a same-key no-changes placeholder (except-path recorded first)": {
			ChangedFiles: []string{"b/config.yml"},
			WatchConfigs: []WatchConfig{
				{
					// Excepted -> more specific placeholder, recorded first this time.
					Paths:       []string{"b/"},
					ExceptPaths: []string{"b/config.yml"},
					Steps:       []Step{{Command: "echo b", Key: "dup"}},
				},
				{
					// Doesn't match -> "no changes" placeholder, recorded second.
					Paths: []string{"a/"},
					Steps: []Step{{Command: "echo a", Key: "dup"}},
				},
			},
			SkipOnNoChanges: true,
			Expected: []Step{
				{Command: "echo b", Key: "dup", Skip: skipExceptPathMessage},
			},
		},
		"skip_path-excluded and except-path placeholders are equal priority - first recorded wins": {
			ChangedFiles: []string{"a/README.md", "b/config.yml"},
			WatchConfigs: []WatchConfig{
				{
					Paths:     []string{"a/"},
					SkipPaths: []string{"a/README.md"},
					Steps:     []Step{{Command: "echo a", Key: "dup"}},
				},
				{
					Paths:       []string{"b/"},
					ExceptPaths: []string{"b/config.yml"},
					Steps:       []Step{{Command: "echo b", Key: "dup"}},
				},
			},
			SkipOnNoChanges: true,
			Expected: []Step{
				{Command: "echo a", Key: "dup", Skip: skipPathExcludedMessage},
			},
		},
		"except_path with no path configured still gets a skip placeholder": {
			ChangedFiles: []string{"generated/schema.ts"},
			WatchConfigs: []WatchConfig{
				{
					ExceptPaths: []string{"generated/"},
					Steps:       []Step{{Command: "echo deploy-something"}},
				},
			},
			SkipOnNoChanges: true,
			Expected: []Step{
				{Command: "echo deploy-something", Skip: skipExceptPathMessage},
			},
		},
		"a matched watch with no steps configured does not suppress the default fallback (flag off)": {
			ChangedFiles: []string{"app/main.go"},
			WatchConfigs: []WatchConfig{
				{
					Paths: []string{"app/"},
				},
				{
					Default: true,
					Steps:   []Step{{Command: "echo default"}},
				},
			},
			SkipOnNoChanges: false,
			Expected: []Step{
				{Command: "echo default"},
			},
		},
		"a matched watch with no steps configured does not suppress the default fallback (flag on)": {
			ChangedFiles: []string{"app/main.go"},
			WatchConfigs: []WatchConfig{
				{
					Paths: []string{"app/"},
				},
				{
					Default: true,
					Steps:   []Step{{Command: "echo default"}},
				},
			},
			SkipOnNoChanges: true,
			Expected: []Step{
				{Command: "echo default"},
			},
		},
		"default step sharing a key with an unmatched watch's skip placeholder supersedes it, not a duplicate key": {
			ChangedFiles: []string{"bar/x.txt"},
			WatchConfigs: []WatchConfig{
				{
					Paths: []string{"foo/"},
					Steps: []Step{{Key: "k", Command: "run"}},
				},
				{
					Default: true,
					Steps:   []Step{{Key: "k", Command: "fallback"}},
				},
			},
			SkipOnNoChanges: true,
			Expected: []Step{
				{Key: "k", Command: "fallback"},
			},
		},
		"two keyless group containers wrapping the same nested key don't both survive when only one matches": {
			ChangedFiles: []string{"services/main.go"},
			WatchConfigs: []WatchConfig{
				{
					Paths: []string{"services/"},
					Steps: []Step{{
						Group: "Deploy",
						Steps: []Step{{Command: "echo deploy", Key: "deploy-job"}},
					}},
				},
				{
					Paths: []string{"other/"},
					Steps: []Step{{
						Group: "Deploy",
						Steps: []Step{{Command: "echo deploy", Key: "deploy-job"}},
					}},
				},
			},
			SkipOnNoChanges: true,
			Expected: []Step{
				{
					Group: "Deploy",
					Steps: []Step{{Command: "echo deploy", Key: "deploy-job"}},
				},
			},
		},
		"two keyless group containers wrapping the same nested key don't both survive (reverse watch order)": {
			ChangedFiles: []string{"services/main.go"},
			WatchConfigs: []WatchConfig{
				{
					Paths: []string{"other/"},
					Steps: []Step{{
						Group: "Deploy",
						Steps: []Step{{Command: "echo deploy", Key: "deploy-job"}},
					}},
				},
				{
					Paths: []string{"services/"},
					Steps: []Step{{
						Group: "Deploy",
						Steps: []Step{{Command: "echo deploy", Key: "deploy-job"}},
					}},
				},
			},
			SkipOnNoChanges: true,
			Expected: []Step{
				{
					Group: "Deploy",
					Steps: []Step{{Command: "echo deploy", Key: "deploy-job"}},
				},
			},
		},
		"a matched step whose keys collide with two different placeholders supersedes them all, rather than duplicating their keys": {
			ChangedFiles: []string{"c/main.go"},
			WatchConfigs: []WatchConfig{
				{
					Paths: []string{"unrelated-a/"},
					Steps: []Step{{Key: "A", Command: "echo a"}},
				},
				{
					Paths: []string{"unrelated-b/"},
					Steps: []Step{{Key: "B", Command: "echo b"}},
				},
				{
					Paths: []string{"c/"},
					Steps: []Step{{
						Group: "Multi",
						Key:   "A",
						Steps: []Step{{Command: "echo c", Key: "B"}},
					}},
				},
			},
			SkipOnNoChanges: true,
			Expected: []Step{
				// The matched group carries both "A" and "B", so it already
				// provides every depends_on target the two placeholders would
				// have. Keeping them as well would put both keys in the pipeline
				// twice and Buildkite would reject the upload.
				{
					Group: "Multi",
					Key:   "A",
					Steps: []Step{{Command: "echo c", Key: "B"}},
				},
			},
		},
		"an unmatched watch's placeholder is dropped rather than duplicating keys owned by two different matched steps": {
			ChangedFiles: []string{"a/main.go", "b/main.go"},
			WatchConfigs: []WatchConfig{
				{
					Paths: []string{"a/"},
					Steps: []Step{{Key: "A", Command: "echo a"}},
				},
				{
					Paths: []string{"b/"},
					Steps: []Step{{Key: "B", Command: "echo b"}},
				},
				{
					// Both of this watch's keys are already owned, by two different
					// matched steps. Emitting the placeholder would duplicate "A" and
					// "B", which Buildkite rejects at upload, and it adds no
					// depends_on target that the two real steps don't already provide.
					Paths: []string{"unmatched/"},
					Steps: []Step{{
						Group: "Multi",
						Key:   "A",
						Steps: []Step{{Command: "echo c", Key: "B"}},
					}},
				},
			},
			SkipOnNoChanges: true,
			Expected: []Step{
				{Key: "A", Command: "echo a"},
				{Key: "B", Command: "echo b"},
			},
		},
		"a multi-owner-colliding placeholder doesn't steal the keys it collides with, so a later same-key placeholder still resolves against the right step": {
			ChangedFiles: []string{"d/config.yml"},
			WatchConfigs: []WatchConfig{
				{
					// Unmatched -> a "no changes" placeholder owning "A".
					Paths: []string{"a/"},
					Steps: []Step{{Command: "echo a", Key: "A"}},
				},
				{
					// Unmatched -> a "no changes" placeholder owning "B".
					Paths: []string{"b/"},
					Steps: []Step{{Command: "echo b", Key: "B"}},
				},
				{
					// Unmatched, and its keys reach into both placeholders above, so
					// neither "A" nor "B" may be reassigned to it.
					Paths: []string{"c/"},
					Steps: []Step{{
						Group: "Multi",
						Key:   "A",
						Steps: []Step{{Command: "echo c", Key: "B"}},
					}},
				},
				{
					// Excepted -> a more specific placeholder for "A". It can only
					// outrank the first watch's "no changes" placeholder if "A" still
					// points there rather than at the group above.
					Paths:       []string{"d/"},
					ExceptPaths: []string{"d/config.yml"},
					Steps:       []Step{{Command: "echo d", Key: "A"}},
				},
			},
			SkipOnNoChanges: true,
			Expected: []Step{
				{Command: "echo d", Key: "A", Skip: skipExceptPathMessage},
				{Command: "echo b", Key: "B", Skip: skipNoChangesMessage},
			},
		},
		"a later placeholder sharing a fresh key with a multi-owner-colliding step doesn't produce a second copy of that key": {
			ChangedFiles: []string{"c/main.go"},
			WatchConfigs: []WatchConfig{
				{
					Paths: []string{"unrelated-a/"},
					Steps: []Step{{Key: "A", Command: "echo a"}},
				},
				{
					Paths: []string{"unrelated-b/"},
					Steps: []Step{{Key: "B", Command: "echo b"}},
				},
				{
					Paths: []string{"c/"},
					Steps: []Step{{
						Group: "Multi",
						Key:   "A",
						Steps: []Step{
							{Command: "echo b", Key: "B"},
							{Command: "echo c-fresh", Key: "C"},
						},
					}},
				},
				{
					// Doesn't match -> would-be placeholder sharing key "C" with the
					// group above. "C" was never part of the ambiguous A/B collision,
					// so it must still be tracked and this placeholder dropped, not
					// silently appended as a second, undetected "C".
					Paths: []string{"still-unrelated/"},
					Steps: []Step{{Key: "C", Command: "echo c-placeholder"}},
				},
			},
			SkipOnNoChanges: true,
			Expected: []Step{
				// "C" survives on the matched group, so a depends_on pointing at
				// it still resolves. The "A" and "B" placeholders are dropped
				// because the same group already carries those keys.
				{
					Group: "Multi",
					Key:   "A",
					Steps: []Step{
						{Command: "echo b", Key: "B"},
						{Command: "echo c-fresh", Key: "C"},
					},
				},
			},
		},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			steps, err := stepsToTrigger(tc.ChangedFiles, tc.WatchConfigs, tc.SkipOnNoChanges)
			assert.NoError(t, err)
			assert.Equal(t, tc.Expected, steps)
		})
	}
}

func TestStepKeyAliasesResolveSkipPlaceholders(t *testing.T) {
	for _, alias := range []string{"id", "identifier"} {
		t.Run(alias, func(t *testing.T) {
			plugin, err := initializePlugin(fmt.Sprintf(`[{"monorepo-diff#test": {
				"skip_on_no_changes": true,
				"watch": [
					{"path": "foo", "config": {"key": "tests", "command": "echo foo"}},
					{"path": "bar", "config": {"%s": "tests", "command": "echo bar"}}
				]
			}}]`, alias))
			require.NoError(t, err)
			steps, err := stepsToTrigger([]string{"bar"}, plugin.Watch, plugin.SkipOnNoChanges)
			require.NoError(t, err)
			assert.Equal(t, []Step{{Key: "tests", Command: "echo bar"}}, steps)
		})
	}
}

// TestSkipOnNoChangesInvariants asserts properties that must hold for every
// config, rather than for hand-picked cases. Enabling skip_on_no_changes must
// not introduce a duplicate key (Buildkite rejects the upload), must not drop a
// key that resolved with the flag off (that would break the depends_on the flag
// exists to keep resolvable), must not change which real steps run, and must
// only ever apply a known skip reason.
func TestSkipOnNoChangesInvariants(t *testing.T) {
	allKeys := func(steps []Step) []string {
		var out []string
		for _, s := range steps {
			out = append(out, stepKeys(s)...)
		}
		return out
	}
	realSteps := func(steps []Step) []string {
		var out []string
		for _, s := range steps {
			if s.Skip == nil {
				out = append(out, fmt.Sprintf("%v|%v|%v|%v|%v", s.Command, s.Commands, s.Trigger, s.Group, stepKeys(s)))
			}
		}
		sort.Strings(out)
		return out
	}

	type testCase struct {
		files []string
		watch []WatchConfig
	}
	var cases []testCase

	// single-watch combinations
	for _, paths := range [][]string{{"a/"}, {"a/", "b/"}, {"a/*.go"}, {"a/", "a/sub/"}, {}} {
		for _, steps := range [][]Step{
			{{Command: "c"}},
			{{Command: "c", Key: "k"}},
			{{Trigger: "t", Key: "k"}},
			{{Group: "g", Key: "gk", Steps: []Step{{Command: "c", Key: "nk"}}}},
			{{Group: "g", Steps: []Step{{Command: "c", Key: "nk"}}}},
			{},
		} {
			for _, files := range [][]string{{"a/main.go"}, {"b/main.go"}, {"a/sub/x.go"}, {}} {
				for _, extra := range []WatchConfig{{}, {SkipPaths: []string{"a/main.go"}}, {ExceptPaths: []string{"a/main.go"}}} {
					w := WatchConfig{Paths: paths, SkipPaths: extra.SkipPaths, ExceptPaths: extra.ExceptPaths, Steps: steps}
					cases = append(cases, testCase{files, []WatchConfig{w}})
					cases = append(cases, testCase{files, []WatchConfig{w, {Default: true, Steps: []Step{{Command: "fallback", Key: "k"}}}}})
				}
			}
		}
	}

	// multi-watch configs where one step's keys span two other steps, which is
	// the shape that cannot be resolved against a single prior owner.
	spanning := []testCase{
		{[]string{"a/x.txt", "b/y.go"}, []WatchConfig{
			{Paths: []string{"a/"}, Steps: []Step{{Command: "c1", Key: "A"}}},
			{Paths: []string{"b/"}, Steps: []Step{{Command: "c2", Key: "B"}}},
			{Paths: []string{"z/"}, Steps: []Step{{Group: "g", Key: "A", Steps: []Step{{Command: "c3", Key: "B"}}}}},
		}},
		{[]string{"a/x.txt"}, []WatchConfig{
			{Paths: []string{"p/"}, Steps: []Step{{Command: "c1", Key: "A"}}},
			{Paths: []string{"q/"}, Steps: []Step{{Command: "c2", Key: "B"}}},
			{Paths: []string{"a/"}, Steps: []Step{{Group: "g", Key: "A", Steps: []Step{{Command: "c3", Key: "B"}}}}},
		}},
		{[]string{"a/x.txt"}, []WatchConfig{
			{Paths: []string{"p/"}, Steps: []Step{{Command: "c1", Key: "A"}}},
			{Paths: []string{"q/"}, Steps: []Step{{Command: "c2", Key: "B"}}},
			{Paths: []string{"a/"}, Steps: []Step{{Group: "g", Key: "A", Steps: []Step{{Command: "c3", Key: "B"}, {Command: "c4", Key: "C"}}}}},
			{Paths: []string{"r/"}, Steps: []Step{{Command: "c5", Key: "C"}}},
		}},
		{[]string{"zz/x.go"}, []WatchConfig{
			{Paths: []string{"p/"}, Steps: []Step{{Command: "c1", Key: "A"}}},
			{Paths: []string{"q/"}, Steps: []Step{{Command: "c2", Key: "B"}}},
			{Paths: []string{"s/"}, Steps: []Step{{Group: "g", Key: "A", Steps: []Step{{Command: "c3", Key: "B"}}}}},
		}},
	}
	cases = append(cases, spanning...)

	validReasons := map[string]bool{
		skipNoChangesMessage:    true,
		skipPathExcludedMessage: true,
		skipExceptPathMessage:   true,
	}

	for i, c := range cases {
		off, errOff := stepsToTrigger(c.files, c.watch, false)
		on, errOn := stepsToTrigger(c.files, c.watch, true)
		require.Equal(t, errOff == nil, errOn == nil, "case %d: the flag must not change whether an error is returned", i)
		if errOff != nil {
			continue
		}

		onCount := map[string]int{}
		for _, k := range allKeys(on) {
			onCount[k]++
		}
		offCount := map[string]int{}
		for _, k := range allKeys(off) {
			offCount[k]++
		}

		for k, n := range onCount {
			// Two real matches sharing a key is a pre-existing misconfiguration
			// that the flag-off path emits identically, so only a *new* duplicate
			// is a defect here.
			assert.False(t, n > 1 && n > offCount[k], "case %d: flag introduced duplicate key %q (on=%d off=%d)", i, k, n, offCount[k])
		}
		for k := range offCount {
			assert.NotZero(t, onCount[k], "case %d: key %q resolved with the flag off but is missing with it on", i, k)
		}
		assert.Equal(t, realSteps(off), realSteps(on), "case %d: the flag changed which real steps run", i)

		for _, s := range on {
			if s.Skip != nil {
				reason, ok := s.Skip.(string)
				assert.True(t, ok && validReasons[reason], "case %d: unknown skip reason %v", i, s.Skip)
			}
		}
	}
}

func TestRegexPaths(t *testing.T) {
	testCases := map[string]struct {
		ChangedFiles []string
		WatchConfigs []WatchConfig
		Expected     []Step
		ExpectError  bool
	}{
		"matches path using regex with lookahead": {
			ChangedFiles: []string{
				"src/components/Button.tsx",
			},
			WatchConfigs: []WatchConfig{
				{
					Paths:      []string{`src/(?!__tests__/).*\.[tj]sx?`},
					RegexPaths: true,
					Steps:      []Step{{Trigger: "service-1"}},
				},
			},
			Expected: []Step{
				{Trigger: "service-1"},
			},
		},
		"does not match path excluded by negative lookahead": {
			ChangedFiles: []string{
				"src/__tests__/Button.test.tsx",
			},
			WatchConfigs: []WatchConfig{
				{
					Paths:      []string{`src/(?!__tests__/).*\.[tj]sx?`},
					RegexPaths: true,
					Steps:      []Step{{Trigger: "service-1"}},
				},
			},
			Expected: []Step{},
		},
		"matches customer example pattern": {
			ChangedFiles: []string{
				"src/components/Button.tsx",
			},
			WatchConfigs: []WatchConfig{
				{
					Paths:      []string{`src/(?!pulumi|ci-generators|desktop|mobile|test)(?!.*\.test\.)(?!.*\.snap$)(?!.*/__test__/)(?!.*/__mocks__/)(?!.*/__snapshots__/).*\.[tj]sx?`},
					RegexPaths: true,
					Steps:      []Step{{Trigger: "service-1"}},
				},
			},
			Expected: []Step{
				{Trigger: "service-1"},
			},
		},
		"skip_path regex excludes matched files": {
			ChangedFiles: []string{
				"src/components/Button.tsx",
				"src/components/Button.test.tsx",
			},
			WatchConfigs: []WatchConfig{
				{
					Paths:      []string{`src/.*\.[tj]sx?`},
					SkipPaths:  []string{`.*\.test\.[tj]sx?`},
					RegexPaths: true,
					Steps:      []Step{{Trigger: "service-1"}},
				},
			},
			Expected: []Step{
				{Trigger: "service-1"},
			},
		},
		"except_path regex prevents step from triggering": {
			ChangedFiles: []string{
				"src/generated/schema.ts",
			},
			WatchConfigs: []WatchConfig{
				{
					Paths:       []string{`src/.*`},
					ExceptPaths: []string{`src/generated/.*`},
					RegexPaths:  true,
					Steps:       []Step{{Trigger: "service-1"}},
				},
			},
			Expected: []Step{},
		},
		"malformed regex in a later path still errors when an earlier path already matched": {
			// Matching stops scanning files for the current path, but every path in
			// the watch is still compiled, so a typo in a later pattern surfaces on
			// every build rather than depending on path order and which files the
			// commit happened to touch.
			ChangedFiles: []string{
				"src/main.go",
			},
			WatchConfigs: []WatchConfig{
				{
					Paths:      []string{`src/.*\.go`, "src/[invalid"},
					RegexPaths: true,
					Steps:      []Step{{Trigger: "service-1"}},
				},
			},
			ExpectError: true,
		},
		"invalid regex returns error": {
			ChangedFiles: []string{
				"src/components/Button.tsx",
			},
			WatchConfigs: []WatchConfig{
				{
					Paths:      []string{`src/[invalid`},
					RegexPaths: true,
					Steps:      []Step{{Trigger: "service-1"}},
				},
			},
			Expected:    []Step{},
			ExpectError: true,
		},
		"regex_paths false uses existing glob behaviour": {
			ChangedFiles: []string{
				"src/components/Button.tsx",
			},
			WatchConfigs: []WatchConfig{
				{
					Paths:      []string{`src/**/*.tsx`},
					RegexPaths: false,
					Steps:      []Step{{Trigger: "service-1"}},
				},
			},
			Expected: []Step{
				{Trigger: "service-1"},
			},
		},
		"regex and non-regex watch blocks work independently": {
			ChangedFiles: []string{
				"src/components/Button.tsx",
				"services/api/main.go",
			},
			WatchConfigs: []WatchConfig{
				{
					Paths:      []string{`src/(?!__tests__/).*\.tsx`},
					RegexPaths: true,
					Steps:      []Step{{Trigger: "frontend"}},
				},
				{
					Paths: []string{"services/api/"},
					Steps: []Step{{Trigger: "backend"}},
				},
			},
			Expected: []Step{
				{Trigger: "frontend"},
				{Trigger: "backend"},
			},
		},
		"invalid regex in skip_path returns error": {
			ChangedFiles: []string{
				"src/main.go",
			},
			WatchConfigs: []WatchConfig{
				{
					Paths:      []string{`src/.*`},
					SkipPaths:  []string{`src/[invalid`},
					RegexPaths: true,
					Steps:      []Step{{Trigger: "service-1"}},
				},
			},
			Expected:    []Step{},
			ExpectError: true,
		},
		"regex does not match unrelated file": {
			ChangedFiles: []string{
				"docs/readme.md",
			},
			WatchConfigs: []WatchConfig{
				{
					Paths:      []string{`src/.*\.go`},
					RegexPaths: true,
					Steps:      []Step{{Trigger: "service-1"}},
				},
			},
			Expected: []Step{},
		},
		"matches path using \\Q...\\E literal quoting": {
			ChangedFiles: []string{
				"src/c++/main.cc",
			},
			WatchConfigs: []WatchConfig{
				{
					Paths:      []string{`^\Qsrc/c++/\E.*\.cc$`},
					RegexPaths: true,
					Steps:      []Step{{Trigger: "service-1"}},
				},
			},
			Expected: []Step{
				{Trigger: "service-1"},
			},
		},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			steps, err := stepsToTrigger(tc.ChangedFiles, tc.WatchConfigs, false)
			if tc.ExpectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tc.Expected, steps)
			}
		})
	}
}

func TestGeneratePipeline(t *testing.T) {
	steps := []Step{
		{
			Trigger:  "foo-service-pipeline",
			Build:    Build{Message: "build message"},
			SoftFail: true,
			Notify: []StepNotify{
				{Slack: "@adikari"},
			},
		},
		{
			Trigger: "notification-test",
			Command: "command-to-run",
			Notify: []StepNotify{
				{Basecamp: "https://basecamp-url"},
				{GithubStatus: GithubStatusNotification{Context: "my-custom-status"}},
				{Slack: "@someuser", Condition: "build.state === \"passed\""},
			},
		},
		{
			Group:   "my group",
			Trigger: "foo-service-pipeline",
			Build:   Build{Message: "build message"},
		},
	}

	plugin := Plugin{
		Wait: true,
		Notify: []PluginNotify{
			{Email: "foo@gmail.com"},
			{Email: "bar@gmail.com"},
			{Basecamp: "https://basecamp"},
			{Webhook: "https://webhook"},
			{Slack: "@adikari"},
			{GithubStatus: GithubStatusNotification{Context: "github-context"}},
		},
		Hooks: []HookConfig{
			{Command: "echo \"hello world\""},
			{Command: "cat ./file.txt"},
		},
	}

	pipeline, _, err := generatePipeline(steps, plugin)
	require.NoError(t, err)
	defer func() {
		if err = os.Remove(pipeline.Name()); err != nil {
			t.Logf("Failed to remove temporary pipeline file: %v", err)
		}
	}()

	got, err := os.ReadFile(pipeline.Name())
	require.NoError(t, err)

	want := `notify:
    - email: foo@gmail.com
    - email: bar@gmail.com
    - basecamp_campfire: https://basecamp
    - webhook: https://webhook
    - slack: '@adikari'
    - github_commit_status:
        context: github-context
steps:
    - trigger: foo-service-pipeline
      build:
        message: build message
      soft_fail: true
      notify:
        - slack: '@adikari'
    - trigger: notification-test
      command: command-to-run
      notify:
        - basecamp_campfire: https://basecamp-url
        - github_commit_status:
            context: my-custom-status
        - slack: '@someuser'
          if: build.state === "passed"
    - group: my group
      steps:
        - trigger: foo-service-pipeline
          build:
            message: build message
    - wait: null
    - command: echo "hello world"
    - command: cat ./file.txt
`

	t.Log("Generated pipeline:\n" + string(got))
	assert.Equal(t, want, string(got))

	validatePipelineWithAgent(t, pipeline.Name())
}

func TestGeneratePipelineWithNoStepsAndHooks(t *testing.T) {
	steps := []Step{}

	want := `steps:
    - wait: null
    - command: echo "hello world"
    - command: cat ./file.txt
`

	plugin := Plugin{
		Wait: true,
		Hooks: []HookConfig{
			{Command: "echo \"hello world\""},
			{Command: "cat ./file.txt"},
		},
	}

	pipeline, _, err := generatePipeline(steps, plugin)
	require.NoError(t, err)
	defer func() {
		if err = os.Remove(pipeline.Name()); err != nil {
			t.Logf("failed to remove temporary file: %v", err)
		}
	}()

	got, err := os.ReadFile(pipeline.Name())
	require.NoError(t, err)
	t.Log("Generated pipeline:\n" + string(got))
	assert.Equal(t, want, string(got))

	validatePipelineWithAgent(t, pipeline.Name())
}

func TestGeneratePipelineWithNoStepsAndNoHooks(t *testing.T) {
	steps := []Step{}

	want := `steps: []
`

	plugin := Plugin{}

	pipeline, _, err := generatePipeline(steps, plugin)
	require.NoError(t, err)
	defer func() {
		if err = os.Remove(pipeline.Name()); err != nil {
			t.Logf("Failed to remove temporary pipeline file: %v", err)
		}
	}()

	got, err := os.ReadFile(pipeline.Name())
	require.NoError(t, err)
	t.Log("Generated pipeline:\n" + string(got))
	assert.Equal(t, want, string(got))

	validatePipelineWithAgent(t, pipeline.Name())
}

func TestGeneratePipelineWithCondition(t *testing.T) {
	steps := []Step{
		{
			Command:   "echo deploy to production",
			Label:     "Deploy",
			Condition: "build.branch == 'main' && build.pull_request.id == null",
		},
		{
			Trigger:   "test-pipeline",
			Condition: "build.message =~ /\\[deploy\\]/",
		},
	}

	want := `steps:
    - label: Deploy
      if: build.branch == 'main' && build.pull_request.id == null
      command: echo deploy to production
    - trigger: test-pipeline
      if: build.message =~ /\[deploy\]/
`

	plugin := Plugin{Wait: false}

	pipeline, _, err := generatePipeline(steps, plugin)
	require.NoError(t, err)
	defer func() {
		if err = os.Remove(pipeline.Name()); err != nil {
			t.Logf("Failed to remove temporary pipeline file: %v", err)
		}
	}()

	got, err := os.ReadFile(pipeline.Name())
	require.NoError(t, err)
	t.Log("Generated pipeline:\n" + string(got))
	assert.Equal(t, want, string(got))

	validatePipelineWithAgent(t, pipeline.Name())
}

func TestGeneratePipelineWithDependsOn(t *testing.T) {
	steps := []Step{
		{
			Command: "echo build",
			Label:   "Build",
		},
		{
			Command:   "echo test",
			Label:     "Test",
			DependsOn: "build-step",
		},
		{
			Trigger:   "deploy-pipeline",
			DependsOn: []interface{}{"build-step", "test-step"},
		},
	}

	want := `steps:
    - label: Build
      command: echo build
    - label: Test
      command: echo test
      depends_on: build-step
    - trigger: deploy-pipeline
      depends_on:
        - build-step
        - test-step
`

	plugin := Plugin{Wait: false}

	pipeline, _, err := generatePipeline(steps, plugin)
	require.NoError(t, err)
	defer func() {
		if err = os.Remove(pipeline.Name()); err != nil {
			t.Logf("Failed to remove temporary pipeline file: %v", err)
		}
	}()

	got, err := os.ReadFile(pipeline.Name())
	require.NoError(t, err)
	t.Log("Generated pipeline:\n" + string(got))
	assert.Equal(t, want, string(got))

	validatePipelineWithAgent(t, pipeline.Name())
}

func TestGeneratePipelineWithStepKey(t *testing.T) {
	steps := []Step{
		{
			Command: "echo build",
			Label:   "Build",
			Key:     "build-step",
		},
		{
			Command:   "echo test",
			Label:     "Test",
			Key:       "test-step",
			DependsOn: "build-step",
		},
		{
			Trigger:   "deploy-pipeline",
			DependsOn: []interface{}{"build-step", "test-step"},
		},
	}

	want := `steps:
    - label: Build
      command: echo build
      key: build-step
    - label: Test
      command: echo test
      depends_on: build-step
      key: test-step
    - trigger: deploy-pipeline
      depends_on:
        - build-step
        - test-step
`

	plugin := Plugin{Wait: false}

	pipeline, _, err := generatePipeline(steps, plugin)
	require.NoError(t, err)
	defer func() {
		if err = os.Remove(pipeline.Name()); err != nil {
			t.Logf("Failed to remove temporary pipeline file: %v", err)
		}
	}()

	got, err := os.ReadFile(pipeline.Name())
	require.NoError(t, err)

	t.Log("Generated pipeline:\n" + string(got))
	assert.Equal(t, want, string(got))

	validatePipelineWithAgent(t, pipeline.Name())
}

func TestGeneratePipelineWithSecretsAsMap(t *testing.T) {
	steps := []Step{
		{
			Command: "echo deploy",
			Label:   "Deploy",
			Secrets: map[string]interface{}{
				"DATABRICKS_HOST":  "databricks_host_secret",
				"DATABRICKS_TOKEN": "databricks_token_secret",
			},
		},
	}

	plugin := Plugin{Wait: false}

	pipeline, _, err := generatePipeline(steps, plugin)
	require.NoError(t, err)
	defer func() {
		if err = os.Remove(pipeline.Name()); err != nil {
			t.Logf("Failed to remove temporary pipeline file: %v", err)
		}
	}()

	got, err := os.ReadFile(pipeline.Name())
	require.NoError(t, err)

	// Check that the output contains the expected secrets (order may vary in maps)
	assert.Contains(t, string(got), "label: Deploy")
	assert.Contains(t, string(got), "command: echo deploy")
	assert.Contains(t, string(got), "secrets:")
	assert.Contains(t, string(got), "DATABRICKS_HOST: databricks_host_secret")
	assert.Contains(t, string(got), "DATABRICKS_TOKEN: databricks_token_secret")

	validatePipelineWithAgent(t, pipeline.Name())
}

func TestGeneratePipelineWithSecretsAsArray(t *testing.T) {
	steps := []Step{
		{
			Command: "echo deploy",
			Label:   "Deploy",
			Secrets: []interface{}{"API_ACCESS_TOKEN", "DATABASE_PASSWORD"},
		},
	}

	want := `steps:
    - label: Deploy
      command: echo deploy
      secrets:
        - API_ACCESS_TOKEN
        - DATABASE_PASSWORD
`

	plugin := Plugin{Wait: false}

	pipeline, _, err := generatePipeline(steps, plugin)
	require.NoError(t, err)
	defer func() {
		if err = os.Remove(pipeline.Name()); err != nil {
			t.Logf("Failed to remove temporary pipeline file: %v", err)
		}
	}()

	got, err := os.ReadFile(pipeline.Name())
	require.NoError(t, err)

	t.Log("Generated pipeline:\n" + string(got))
	assert.Equal(t, want, string(got))

	validatePipelineWithAgent(t, pipeline.Name())
}

func TestGeneratePipelineWithSecretsInGroup(t *testing.T) {
	steps := []Step{
		{
			Group: "deploy group",
			Steps: []Step{
				{
					Command: "echo deploy uat",
					Label:   "Deploy UAT",
					Secrets: map[string]interface{}{
						"DB_HOST": "uat_db_host",
					},
				},
				{
					Command: "echo deploy prod",
					Label:   "Deploy Prod",
					Secrets: []interface{}{"PROD_DB_HOST", "PROD_DB_PASS"},
				},
			},
		},
	}

	plugin := Plugin{Wait: false}

	pipeline, _, err := generatePipeline(steps, plugin)
	require.NoError(t, err)
	defer func() {
		if err = os.Remove(pipeline.Name()); err != nil {
			t.Logf("Failed to remove temporary pipeline file: %v", err)
		}
	}()

	got, err := os.ReadFile(pipeline.Name())
	require.NoError(t, err)

	// Check structure and content (map order may vary)
	assert.Contains(t, string(got), "group: deploy group")
	assert.Contains(t, string(got), "label: Deploy UAT")
	assert.Contains(t, string(got), "command: echo deploy uat")
	assert.Contains(t, string(got), "DB_HOST: uat_db_host")
	assert.Contains(t, string(got), "label: Deploy Prod")
	assert.Contains(t, string(got), "command: echo deploy prod")
	assert.Contains(t, string(got), "- PROD_DB_HOST")
	assert.Contains(t, string(got), "- PROD_DB_PASS")

	validatePipelineWithAgent(t, pipeline.Name())
}

func TestGeneratePipelineWithNotifyInGroup(t *testing.T) {
	steps := []Step{{
		Group: "Test Group",
		Steps: []Step{{
			Label:   "Run Tests",
			Command: "echo 'test'",
			Notify: []StepNotify{{
				GithubStatus: GithubStatusNotification{
					Context: "buildkite/test/status",
				},
			}},
		}},
	}}

	plugin := Plugin{}

	tmp, hasPipeline, err := generatePipeline(steps, plugin)
	assert.NoError(t, err)
	assert.True(t, hasPipeline)
	defer os.Remove(tmp.Name())

	content, err := os.ReadFile(tmp.Name())
	assert.NoError(t, err)

	output := string(content)

	// Verify correct notify syntax (not rawnotify)
	assert.Contains(t, output, "notify:")
	assert.NotContains(t, output, "rawnotify")
	assert.Contains(t, output, "github_commit_status:")
	assert.Contains(t, output, "context: buildkite/test/status")

	validatePipelineWithAgent(t, tmp.Name())
}

func TestGeneratePipelineWithKeyInGroup(t *testing.T) {
	steps := []Step{{
		Group: "Test Group",
		Key:   "test-group",
		Steps: []Step{{
			Label:   "Run Tests",
			Command: "echo 'test'",
		}},
	}}

	plugin := Plugin{}

	tmp, hasPipeline, err := generatePipeline(steps, plugin)
	assert.NoError(t, err)
	assert.True(t, hasPipeline)
	defer os.Remove(tmp.Name())

	content, err := os.ReadFile(tmp.Name())
	assert.NoError(t, err)

	output := string(content)
	assert.Contains(t, output, "group: Test Group")
	assert.Contains(t, output, "key: test-group")
	assert.Contains(t, output, "label: Run Tests")

	validatePipelineWithAgent(t, tmp.Name())
}

func TestGeneratePipelineWithDependsOnInGroup(t *testing.T) {
	steps := []Step{{
		Group:     "Deploy Group",
		DependsOn: "build",
		Steps: []Step{{
			Label:   "Deploy",
			Command: "echo deploy",
		}},
	}}

	tmp, hasPipeline, err := generatePipeline(steps, Plugin{})
	assert.NoError(t, err)
	assert.True(t, hasPipeline)
	defer os.Remove(tmp.Name())

	content, err := os.ReadFile(tmp.Name())
	assert.NoError(t, err)
	output := string(content)

	assert.Contains(t, output, "group: Deploy Group")
	assert.Contains(t, output, "depends_on: build", "depends_on should be propagated to group step")
	validatePipelineWithAgent(t, tmp.Name())
}

func TestGeneratePipelineWithSkipInGroup(t *testing.T) {
	steps := []Step{{
		Group: "CI/CD Infrastructure",
		Key:   "group:cicd",
		Skip:  "No changes detected",
		Steps: []Step{{
			Command: "echo deploy",
		}},
	}}

	tmp, hasPipeline, err := generatePipeline(steps, Plugin{})
	assert.NoError(t, err)
	assert.True(t, hasPipeline)
	defer os.Remove(tmp.Name())

	content, err := os.ReadFile(tmp.Name())
	assert.NoError(t, err)
	output := string(content)

	assert.Contains(t, output, "group: CI/CD Infrastructure")
	assert.Contains(t, output, `skip: No changes detected`, "skip should be propagated to group step")
	validatePipelineWithAgent(t, tmp.Name())
}

func TestGeneratePipelineWithSkipOnPlainStep(t *testing.T) {
	steps := []Step{{
		Command: "echo deploy",
		Skip:    "No changes detected",
	}}

	tmp, hasPipeline, err := generatePipeline(steps, Plugin{})
	assert.NoError(t, err)
	assert.True(t, hasPipeline)
	defer os.Remove(tmp.Name())

	content, err := os.ReadFile(tmp.Name())
	assert.NoError(t, err)
	output := string(content)

	assert.Contains(t, output, "command: echo deploy")
	assert.Contains(t, output, `skip: No changes detected`, "skip should be propagated to a plain (non-group) step")
	validatePipelineWithAgent(t, tmp.Name())
}

func TestGeneratePipelineWithConditionInGroup(t *testing.T) {
	steps := []Step{{
		Group:     "Conditional Group",
		Condition: "build.branch == 'main'",
		Steps: []Step{{
			Label:   "Run",
			Command: "echo run",
		}},
	}}

	tmp, hasPipeline, err := generatePipeline(steps, Plugin{})
	assert.NoError(t, err)
	assert.True(t, hasPipeline)
	defer os.Remove(tmp.Name())

	content, err := os.ReadFile(tmp.Name())
	assert.NoError(t, err)
	output := string(content)

	assert.Contains(t, output, "group: Conditional Group")
	assert.Contains(t, output, "if: build.branch == 'main'", "if condition value should be propagated to group step")
	validatePipelineWithAgent(t, tmp.Name())
}

func TestGeneratePipelineWithNotifyOnGroup(t *testing.T) {
	steps := []Step{{
		Group: "Notify Group",
		Notify: []StepNotify{{
			Slack: "#deployments",
		}},
		Steps: []Step{{
			Label:   "Deploy",
			Command: "echo deploy",
		}},
	}}

	tmp, hasPipeline, err := generatePipeline(steps, Plugin{})
	assert.NoError(t, err)
	assert.True(t, hasPipeline)
	defer os.Remove(tmp.Name())

	content, err := os.ReadFile(tmp.Name())
	assert.NoError(t, err)
	output := string(content)

	assert.Contains(t, output, "group: Notify Group")
	assert.Contains(t, output, "notify:", "notify should be propagated to group step")
	assert.Contains(t, output, "slack: '#deployments'", "slack notify value should appear in group step")
	validatePipelineWithAgent(t, tmp.Name())
}

func TestGeneratePipelineWithAllowDependencyFailureInGroup(t *testing.T) {
	steps := []Step{{
		Group:                  "Flaky Group",
		DependsOn:              "setup",
		AllowDependencyFailure: true,
		Steps: []Step{{
			Label:   "Flaky Test",
			Command: "echo test",
		}},
	}}

	tmp, hasPipeline, err := generatePipeline(steps, Plugin{})
	assert.NoError(t, err)
	assert.True(t, hasPipeline)
	defer os.Remove(tmp.Name())

	content, err := os.ReadFile(tmp.Name())
	assert.NoError(t, err)
	output := string(content)

	assert.Contains(t, output, "group: Flaky Group")
	assert.Contains(t, output, "allow_dependency_failure: true", "allow_dependency_failure should be propagated to group step")
	validatePipelineWithAgent(t, tmp.Name())
}

func TestGeneratePipelineWithDependsOnListInGroup(t *testing.T) {
	steps := []Step{{
		Group:     "Multi-dep Group",
		DependsOn: []string{"build-a", "build-b"},
		Steps: []Step{{
			Label:   "Deploy",
			Command: "echo deploy",
		}},
	}}

	tmp, hasPipeline, err := generatePipeline(steps, Plugin{})
	assert.NoError(t, err)
	assert.True(t, hasPipeline)
	defer os.Remove(tmp.Name())

	content, err := os.ReadFile(tmp.Name())
	assert.NoError(t, err)
	output := string(content)

	assert.Contains(t, output, "group: Multi-dep Group")
	assert.Contains(t, output, "- build-a", "list-valued depends_on should be propagated to group step")
	assert.Contains(t, output, "- build-b", "list-valued depends_on should be propagated to group step")
	validatePipelineWithAgent(t, tmp.Name())
}

func TestGeneratePipelineWithDependsOnGroupAndNestedStep(t *testing.T) {
	steps := []Step{{
		Group:     "Deploy Group",
		DependsOn: "setup",
		Steps: []Step{{
			Label:     "Deploy",
			Command:   "echo deploy",
			DependsOn: "build",
		}},
	}}

	tmp, hasPipeline, err := generatePipeline(steps, Plugin{})
	assert.NoError(t, err)
	assert.True(t, hasPipeline)
	defer os.Remove(tmp.Name())

	content, err := os.ReadFile(tmp.Name())
	assert.NoError(t, err)
	output := string(content)

	assert.Contains(t, output, "group: Deploy Group")
	assert.Equal(t, 2, strings.Count(output, "depends_on:"), "depends_on should appear on both the group and the nested step independently")
	validatePipelineWithAgent(t, tmp.Name())
}

func TestGeneratePipelineAllowDependencyFailureFalseOmitted(t *testing.T) {
	// allow_dependency_failure uses omitempty — an explicit false must not appear in output,
	// matching the same behaviour as other bool fields like async.
	steps := []Step{{
		Group:                  "Normal Group",
		DependsOn:              "build",
		AllowDependencyFailure: false,
		Steps: []Step{{
			Label:   "Deploy",
			Command: "echo deploy",
		}},
	}}

	tmp, hasPipeline, err := generatePipeline(steps, Plugin{})
	assert.NoError(t, err)
	assert.True(t, hasPipeline)
	defer os.Remove(tmp.Name())

	content, err := os.ReadFile(tmp.Name())
	assert.NoError(t, err)
	output := string(content)

	assert.NotContains(t, output, "allow_dependency_failure", "allow_dependency_failure: false should be omitted from output")
}

func TestGeneratePipelineWithAdditionalGroupAttributes(t *testing.T) {
	var steps []Step
	err := json.Unmarshal([]byte(`[
		{"group": "Checks", "name": "Unit", "steps": [
			{"command": "test", "timeout_in_minutes": 10}
		]},
		{"group": "Checks", "name": "Integration", "steps": [
			{"command": "test", "timeout_in_minutes": 10}
		]},
		{"group": "Deploy", "command": "deploy", "cancel_on_build_failing": true}
	]`), &steps)
	require.NoError(t, err)

	tmp, hasPipeline, err := generatePipeline(dedupSteps(steps), Plugin{})
	require.NoError(t, err)
	require.True(t, hasPipeline)
	defer os.Remove(tmp.Name())

	content, err := os.ReadFile(tmp.Name())
	require.NoError(t, err)
	assert.YAMLEq(t, `steps:
  - group: Checks
    name: Unit
    steps:
      - command: test
        timeout_in_minutes: 10
  - group: Checks
    name: Integration
    steps:
      - command: test
        timeout_in_minutes: 10
  - group: Deploy
    steps:
      - command: deploy
        cancel_on_build_failing: true`, string(content))

	validatePipelineWithAgent(t, tmp.Name())
}

func TestGeneratePipelineGroupAttributesNotDuplicatedOnNestedStep(t *testing.T) {
	// When Steps is nil, the step itself becomes the single nested step.
	// Group-level attributes must not also appear on that nested step.
	steps := []Step{{
		Group:                  "Deploy Group",
		Command:                "echo deploy",
		DependsOn:              "build",
		Condition:              "build.branch == 'main'",
		AllowDependencyFailure: true,
		Notify: []StepNotify{{
			Slack: "#deployments",
		}},
	}}

	tmp, hasPipeline, err := generatePipeline(steps, Plugin{})
	assert.NoError(t, err)
	assert.True(t, hasPipeline)
	defer os.Remove(tmp.Name())

	content, err := os.ReadFile(tmp.Name())
	assert.NoError(t, err)
	output := string(content)

	// Group-level attributes must appear exactly once
	assert.Equal(t, 1, strings.Count(output, "depends_on:"), "depends_on should appear once (on the group, not also on the nested step)")
	assert.Equal(t, 1, strings.Count(output, "if:"), "if should appear once (on the group, not also on the nested step)")
	assert.Equal(t, 1, strings.Count(output, "notify:"), "notify should appear once (on the group, not also on the nested step)")
	assert.Equal(t, 1, strings.Count(output, "allow_dependency_failure:"), "allow_dependency_failure should appear once (on the group, not also on the nested step)")
}

func TestGeneratePipelineWithPlugins(t *testing.T) {
	steps := []Step{
		{
			Command: "echo deploy",
			Label:   "Deploy",
			Plugins: []map[string]interface{}{
				{"docker#v5.13.0": map[string]interface{}{
					"image":   "node:20",
					"workdir": "/app",
				}},
			},
		},
		{
			Trigger: "downstream-pipeline",
			Label:   "Trigger downstream",
			Plugins: []map[string]interface{}{
				{"some-plugin#v1.0.0": map[string]interface{}{
					"setting": "value",
				}},
			},
		},
	}

	want := `steps:
    - label: Deploy
      command: echo deploy
      plugins:
        - docker#v5.13.0:
            image: node:20
            workdir: /app
    - trigger: downstream-pipeline
      label: Trigger downstream
      plugins:
        - some-plugin#v1.0.0:
            setting: value
`

	plugin := Plugin{}

	pipeline, _, err := generatePipeline(steps, plugin)
	require.NoError(t, err)
	defer func() {
		if err = os.Remove(pipeline.Name()); err != nil {
			t.Logf("Failed to remove temporary pipeline file: %v", err)
		}
	}()

	got, err := os.ReadFile(pipeline.Name())
	require.NoError(t, err)
	t.Log("Generated pipeline:\n" + string(got))
	assert.Equal(t, want, string(got))

	validatePipelineWithAgent(t, pipeline.Name())
}

func TestFilterValidSteps_AllValid(t *testing.T) {
	steps := []Step{
		{Command: "echo valid 1"},
		{Trigger: "valid-trigger"},
		{Commands: []string{"echo valid 2"}},
	}

	valid, invalid := filterValidSteps(steps)

	assert.Len(t, valid, 3)
	assert.Len(t, invalid, 0)
}

func TestFilterValidSteps_AllInvalid(t *testing.T) {
	steps := []Step{
		{},
		{Label: "no command"},
		{Env: map[string]string{"KEY": "value"}},
	}

	valid, invalid := filterValidSteps(steps)

	assert.Len(t, valid, 0)
	assert.Len(t, invalid, 3)
}

func TestFilterValidSteps_MixedValidInvalid(t *testing.T) {
	steps := []Step{
		{Command: "echo valid"},
		{},
		{Trigger: "valid-trigger"},
		{Label: "invalid - no command/trigger"},
		{Commands: []string{"echo also valid"}},
	}

	valid, invalid := filterValidSteps(steps)

	assert.Len(t, valid, 3)
	assert.Len(t, invalid, 2)
	assert.Equal(t, "echo valid", valid[0].Command)
	assert.Equal(t, "valid-trigger", valid[1].Trigger)
	assert.NotNil(t, valid[2].Commands)
}

func TestFilterValidSteps_GroupSteps(t *testing.T) {
	steps := []Step{
		{
			Group: "valid-group",
			Steps: []Step{
				{Command: "echo test"},
			},
		},
		{
			Group: "empty-group",
			Steps: []Step{},
		},
		{
			Group: "invalid-nested-group",
			Steps: []Step{
				{Label: "no command"},
			},
		},
	}

	valid, invalid := filterValidSteps(steps)

	assert.Len(t, valid, 1)
	assert.Len(t, invalid, 2)
	assert.Equal(t, "valid-group", valid[0].Group)
}

func TestStepsToTrigger_Issue83(t *testing.T) {
	// Integration test for issue #83 - empty step configuration
	watch := []WatchConfig{
		{
			Paths: []string{"some-path/**"},
			Steps: []Step{{}}, // Empty step - should be filtered
		},
		{
			Paths: []string{"other-path/**"},
			Steps: []Step{{Command: "echo valid"}},
		},
	}

	changedFiles := []string{
		"some-path/file.txt",
		"other-path/file.txt",
	}

	steps, err := stepsToTrigger(changedFiles, watch, false)

	assert.NoError(t, err)
	assert.Len(t, steps, 1)
	assert.Equal(t, "echo valid", steps[0].Command)
}

func TestStepsToTrigger_DefaultWithEmptyStep(t *testing.T) {
	// Test that empty default step is filtered
	watch := []WatchConfig{
		{
			Paths: []string{"app/"},
			Steps: []Step{{Command: "echo app"}},
		},
		{
			Default: struct{}{},
			Steps:   []Step{{}}, // Empty default - should be filtered
		},
	}

	changedFiles := []string{"unmatched/file.txt"}

	steps, err := stepsToTrigger(changedFiles, watch, false)

	assert.NoError(t, err)
	assert.Len(t, steps, 0)
}

func TestStepsToTrigger_AllStepsInvalid(t *testing.T) {
	// Test that when all matched steps are invalid, empty array is returned
	watch := []WatchConfig{
		{
			Paths: []string{"path1/"},
			Steps: []Step{{}},
		},
		{
			Paths: []string{"path2/"},
			Steps: []Step{{Label: "no command"}},
		},
	}

	changedFiles := []string{"path1/file.txt", "path2/file.txt"}

	steps, err := stepsToTrigger(changedFiles, watch, false)

	assert.NoError(t, err)
	assert.Len(t, steps, 0)
}

func TestStepsToTrigger_EmptyGroupInConfig(t *testing.T) {
	// Test that empty group steps are filtered
	watch := []WatchConfig{
		{
			Paths: []string{"services/"},
			Steps: []Step{{
				Group: "deploy",
				Steps: []Step{}, // Empty group
			}},
		},
	}

	changedFiles := []string{"services/main.go"}

	steps, err := stepsToTrigger(changedFiles, watch, false)

	assert.NoError(t, err)
	assert.Len(t, steps, 0)
}

func TestStepsToTrigger_ValidAndInvalidStepsMixed(t *testing.T) {
	// Test that valid steps are kept while invalid are filtered
	watch := []WatchConfig{
		{
			Paths: []string{"app/"},
			Steps: []Step{{Command: "echo valid app"}},
		},
		{
			Paths: []string{"tests/"},
			Steps: []Step{{}}, // Invalid
		},
		{
			Paths: []string{"deploy/"},
			Steps: []Step{{Trigger: "deploy-pipeline"}},
		},
	}

	changedFiles := []string{
		"app/main.go",
		"tests/test.go",
		"deploy/script.sh",
	}

	steps, err := stepsToTrigger(changedFiles, watch, false)

	assert.NoError(t, err)
	assert.Len(t, steps, 2)

	// Verify we got the valid steps
	hasAppStep := false
	hasDeployStep := false
	for _, step := range steps {
		if step.Command == "echo valid app" {
			hasAppStep = true
		}
		if step.Trigger == "deploy-pipeline" {
			hasDeployStep = true
		}
	}
	assert.True(t, hasAppStep)
	assert.True(t, hasDeployStep)
}

func TestGeneratePipelineWithRetry(t *testing.T) {
	steps := []Step{
		{
			Command: "echo deploy",
			Label:   "Deploy",
			Retry: map[string]interface{}{
				"automatic": []interface{}{
					map[string]interface{}{"exit_status": -1, "limit": 2},
					map[string]interface{}{"exit_status": 143, "limit": 2, "signal_reason": "agent_stop"},
				},
				"manual": map[string]interface{}{
					"allowed":          true,
					"reason":           "Retry after investigating",
					"permit_on_passed": false,
				},
			},
		},
	}

	plugin := Plugin{Wait: false}

	pipeline, _, err := generatePipeline(steps, plugin)
	require.NoError(t, err)
	defer func() {
		if err = os.Remove(pipeline.Name()); err != nil {
			t.Logf("Failed to remove temporary pipeline file: %v", err)
		}
	}()

	got, err := os.ReadFile(pipeline.Name())
	require.NoError(t, err)

	t.Log("Generated pipeline:\n" + string(got))

	// Verify key elements are present (map ordering may vary)
	assert.Contains(t, string(got), "label: Deploy")
	assert.Contains(t, string(got), "command: echo deploy")
	assert.Contains(t, string(got), "retry:")
	assert.Contains(t, string(got), "automatic:")
	assert.Contains(t, string(got), "exit_status: -1")
	assert.Contains(t, string(got), "limit: 2")
	assert.Contains(t, string(got), "exit_status: 143")
	assert.Contains(t, string(got), "signal_reason: agent_stop")
	assert.Contains(t, string(got), "manual:")
	assert.Contains(t, string(got), "allowed: true")
	assert.Contains(t, string(got), "reason: Retry after investigating")
	assert.Contains(t, string(got), "permit_on_passed: false")

	validatePipelineWithAgent(t, pipeline.Name())
}

func TestGeneratePipelineWithAgentsFormats(t *testing.T) {
	// The "agents" step attribute is a pure pass-through: both the array form
	// and the map form (including non-string values) must survive config
	// parsing and be emitted unchanged, including on steps nested in a group.
	// Large numbers must keep their literal form rather than an exponent.
	param := `[{
		"github.com/buildkite-plugins/monorepo-diff-buildkite-plugin#commit": {
			"watch": [{
				"path": "src/foo",
				"config": {
					"group": "Foo",
					"steps": [
						{ "command": "echo array", "agents": ["queue=k8s", "os=linux"] },
						{ "command": "echo map", "agents": { "queue": "k8s", "docker": true, "account": 123456789012 } }
					]
				}
			}]
		}
	}]`

	plugin, err := initializePlugin(param)
	require.NoError(t, err)
	require.Len(t, plugin.Watch[0].Steps, 1)
	nested := plugin.Watch[0].Steps[0].Steps
	require.Len(t, nested, 2)
	assert.Equal(t, []interface{}{"queue=k8s", "os=linux"}, nested[0].Agents)
	assert.Equal(t, map[string]interface{}{"queue": "k8s", "docker": true, "account": json.Number("123456789012")}, nested[1].Agents)

	pipeline, _, err := generatePipeline(plugin.Watch[0].Steps, Plugin{})
	require.NoError(t, err)
	defer func() {
		if err = os.Remove(pipeline.Name()); err != nil {
			t.Logf("Failed to remove temporary pipeline file: %v", err)
		}
	}()

	got, err := os.ReadFile(pipeline.Name())
	require.NoError(t, err)

	t.Log("Generated pipeline:\n" + string(got))

	assert.Contains(t, string(got), "- queue=k8s")
	assert.Contains(t, string(got), "- os=linux")
	assert.Contains(t, string(got), "queue: k8s")
	assert.Contains(t, string(got), "docker: true")
	assert.Contains(t, string(got), `account: "123456789012"`)

	validatePipelineWithAgent(t, pipeline.Name())
}

func TestGeneratePipelineWithAdditionalStepAttributes(t *testing.T) {
	plugin, err := initializePlugin(`[{
		"monorepo-diff#test": {
			"watch": [
				{"path": "src/**", "config": [
					{"command": "echo test", "cancel_on_build_failing": true, "timeout_in_minutes": 30},
					{"command": "echo test", "cancel_on_build_failing": false, "timeout_in_minutes": 30},
					{"command": "echo test", "cancel_on_build_failing": true, "timeout_in_minutes": 30}
				]},
				{"default": {"trigger": "downstream", "parallelism": 2,
					"build": {"branch": "main", "commit": "HEAD", "message": "test"}}}
			]
		}
	}]`)
	require.NoError(t, err)

	for _, tc := range []struct {
		file string
		want string
	}{
		{"src/main.go", `steps:
  - command: echo test
    cancel_on_build_failing: true
    timeout_in_minutes: 30
  - command: echo test
    cancel_on_build_failing: false
    timeout_in_minutes: 30`},
		{"docs/setup.md", `steps:
  - trigger: downstream
    build: {branch: main, commit: HEAD, message: test}
    parallelism: 2`},
	} {
		t.Run(tc.file, func(t *testing.T) {
			steps, err := stepsToTrigger([]string{tc.file}, plugin.Watch, false)
			require.NoError(t, err)
			pipeline, _, err := generatePipeline(steps, plugin)
			require.NoError(t, err)
			defer os.Remove(pipeline.Name())
			got, err := os.ReadFile(pipeline.Name())
			require.NoError(t, err)
			assert.YAMLEq(t, tc.want, string(got))
			validatePipelineWithAgent(t, pipeline.Name())
		})
	}
}
