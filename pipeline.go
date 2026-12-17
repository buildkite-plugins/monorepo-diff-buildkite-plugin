package main

import (
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/bmatcuk/doublestar/v4"
	"github.com/dlclark/regexp2/v2"
	log "github.com/sirupsen/logrus"
	"gopkg.in/yaml.v3"
)

// skipNoChangesMessage is the skip reason applied to watch steps whose path
// didn't match any changed file when skip_on_no_changes is enabled.
const skipNoChangesMessage = "No changes detected"

// skipPathExcludedMessage is used instead of skipNoChangesMessage when the
// watch path did match a changed file, but every match was excluded via skip_path.
const skipPathExcludedMessage = "Matched changes were excluded by skip_path"

// skipExceptPathMessage is used instead of skipNoChangesMessage when the
// watch was excluded entirely via except_path.
const skipExceptPathMessage = "Excluded by except_path"

// skipReasonPriority ranks skip placeholder reasons by how specifically they
// explain why a step didn't run for real. When two watches sharing a Key
// both produce placeholders, the more specific reason supersedes the less
// specific one; reasons of equal priority keep whichever was recorded first.
var skipReasonPriority = map[string]int{
	skipNoChangesMessage:    0,
	skipPathExcludedMessage: 1,
	skipExceptPathMessage:   1,
}

// WaitStep represents a Buildkite Wait Step
// https://buildkite.com/docs/pipelines/wait-step
// We can't use Step here since the value for Wait is always nil
// regardless of whether or not we want to include the key.
type WaitStep struct{}

func (WaitStep) MarshalYAML() (interface{}, error) {
	return map[string]interface{}{
		"wait": nil,
	}, nil
}

func (s Step) MarshalYAML() (interface{}, error) {
	if s.Group == "" {
		type Alias Step
		return (Alias)(s), nil
	}

	label := s.Group
	key := s.Key
	dependsOn := s.DependsOn
	condition := s.Condition
	notify := s.Notify
	allowDependencyFailure := s.AllowDependencyFailure
	skip := s.Skip

	s.Group = ""
	s.Key = ""
	s.DependsOn = nil
	s.Condition = ""
	s.Notify = nil
	s.AllowDependencyFailure = false
	s.Skip = nil

	// With explicit steps, additional attributes describe the group. In the
	// shorthand form they stay on the action wrapped by the group.
	var groupAttributes map[string]yaml.Node
	stps := []Step{s}
	if s.Steps != nil {
		stps = s.Steps
		groupAttributes = s.AdditionalAttributes
	}
	return Group{
		Label:                  label,
		Key:                    key,
		Steps:                  stps,
		DependsOn:              dependsOn,
		Condition:              condition,
		Notify:                 notify,
		AllowDependencyFailure: allowDependencyFailure,
		Skip:                   skip,
		AdditionalAttributes:   groupAttributes,
	}, nil
}

func (n PluginNotify) MarshalYAML() (interface{}, error) {
	type Alias PluginNotify
	return (Alias)(n), nil
}

// PipelineGenerator generates pipeline file
type PipelineGenerator func(steps []Step, plugin Plugin) (*os.File, bool, error)

func uploadPipeline(plugin Plugin, generatePipeline PipelineGenerator) (string, []string, error) {
	diffOutput, err := diff(plugin.Diff)
	if err != nil {
		log.Fatal(err)
		return "", []string{}, err
	}

	if len(diffOutput) < 1 {
		log.Info("No changes detected. Skipping pipeline upload.")
		return "", []string{}, nil
	}

	log.Debug("Output from diff: \n" + strings.Join(diffOutput, "\n"))

	steps, err := stepsToTrigger(diffOutput, plugin.Watch, plugin.SkipOnNoChanges)
	if err != nil {
		return "", []string{}, err
	}

	pipeline, hasSteps, err := generatePipeline(steps, plugin)
	if err != nil {
		return "", []string{}, err
	}
	defer func() {
		if removeErr := os.Remove(pipeline.Name()); removeErr != nil {
			log.Errorf("Failed to remove temporary pipeline file: %v", removeErr)
		}
	}()

	if !hasSteps {
		log.Info("No steps generated. Skipping pipeline upload.")
		return "", []string{}, nil
	}

	cmd := "buildkite-agent"
	args := []string{"pipeline", "upload", pipeline.Name()}

	if !plugin.Interpolation {
		args = append(args, "--no-interpolation")
	}

	_, err = executeCommand("buildkite-agent", args)

	return cmd, args, err
}

func diff(command string) ([]string, error) {
	log.Infof("Running diff command: %s", command)

	output, err := executeCommand(
		env("SHELL", "bash"),
		[]string{"-c", strings.ReplaceAll(command, "\n", " ")},
	)
	if err != nil {
		return nil, fmt.Errorf("diff command failed: %v", err)
	}

	hasNewlines := strings.ContainsRune(output, '\n')
	output = strings.TrimRight(output, "\n")
	if output == "" {
		return []string{}, nil
	}

	var fields []string
	if hasNewlines {
		for _, line := range strings.Split(output, "\n") {
			line = strings.TrimSpace(line)
			if line != "" {
				fields = append(fields, line)
			}
		}
	} else {
		// Single line without newline — legacy compat for custom diff commands
		fields = strings.Fields(output)
	}

	paths := make([]string, 0, len(fields))

	for _, field := range fields {
		// Git quotes paths with special characters using C-style quoting
		if strings.HasPrefix(field, "\"") && strings.HasSuffix(field, "\"") {
			// Unquote to decode escape sequences (e.g., \360\237\252\201 -> 🪁)
			if unquoted, err := strconv.Unquote(field); err == nil {
				paths = append(paths, unquoted)
			} else {
				// If unquoting fails, fall back to removing quotes
				paths = append(paths, strings.Trim(field, "\""))
			}
		} else {
			paths = append(paths, field)
		}
	}

	return paths, nil
}

// filterValidSteps splits steps into valid and invalid
func filterValidSteps(steps []Step) (valid []Step, invalid []Step) {
	valid = []Step{}
	invalid = []Step{}

	for _, step := range steps {
		if step.isValid() {
			valid = append(valid, step)
		} else {
			invalid = append(invalid, step)
		}
	}
	return valid, invalid
}

// logInvalidStep logs why a step is invalid
func logInvalidStep(step Step) {
	context := "empty step configuration"

	if step.Group != "" {
		if len(step.Steps) == 0 {
			context = fmt.Sprintf("group '%s' has no valid nested steps", step.Group)
		} else {
			context = fmt.Sprintf("group '%s' has invalid nested steps", step.Group)
		}
	} else if step.Label != "" {
		context = fmt.Sprintf("step with label '%s' has no command, trigger, plugins, or group", step.Label)
	}

	log.Warnf("Skipping invalid step: %s. Steps must have at least one of: command, commands, trigger, plugins, or group with nested steps.", context)
}

// stepKeys returns every non-empty Key found in s, including keys on steps
// nested inside a group. Key-collision detection needs the full set, not
// just the top-level Key, since a keyless group container can still wrap a
// nested step whose Key collides with another watch's output.
func stepKeys(s Step) []string {
	var keys []string
	if s.Key != "" {
		keys = append(keys, s.Key)
	}
	for _, nested := range s.Steps {
		keys = append(keys, stepKeys(nested)...)
	}
	return keys
}

func stepsToTrigger(files []string, watch []WatchConfig, skipOnNoChanges bool) ([]Step, error) {
	steps := []Step{}
	var defaultSteps []Step
	anyMatched := false
	// Tracks the index of the most recently appended step for each non-empty
	// Key, so that a watch's real match and its own skip placeholder (or two
	// watches sharing a key that both go unmatched) never both land in the
	// output as conflicting duplicate keys.
	keyIndex := map[string]int{}

	// registerKeys unconditionally points every key in s at index idx,
	// overwriting any prior owner. Safe when every key in s either has no
	// prior owner or the one prior owner it does have is exactly the entry
	// being resolved.
	registerKeys := func(s Step, idx int) {
		for _, k := range stepKeys(s) {
			keyIndex[k] = idx
		}
	}

	// registerNewKeys points only s's not-yet-owned keys at index idx,
	// leaving any already-owned key's mapping untouched. Used when s's keys
	// span more than one distinct existing owner, so we can't safely decide
	// which owner a shared key should now point to.
	registerNewKeys := func(s Step, idx int) {
		for _, k := range stepKeys(s) {
			if _, owned := keyIndex[k]; !owned {
				keyIndex[k] = idx
			}
		}
	}

	replaceStep := func(i int, s Step) {
		for _, k := range stepKeys(steps[i]) {
			delete(keyIndex, k)
		}
		steps[i] = s
		registerKeys(s, i)
	}

	appendStep := func(s Step) {
		keys := stepKeys(s)

		// A step can only cleanly resolve a collision against a single prior
		// owner. Find every distinct existing index any of s's keys already
		// point to — s.Key and a nested step's Key can collide with two
		// different watches' output, not just one.
		collidingIndices := map[int]bool{}
		for _, k := range keys {
			if i, ok := keyIndex[k]; ok {
				collidingIndices[i] = true
			}
		}

		if len(collidingIndices) == 1 {
			var i int
			for idx := range collidingIndices {
				i = idx
			}
			existing := steps[i]
			switch {
			case existing.Skip != nil && s.Skip == nil:
				// A real match supersedes an earlier skip placeholder sharing a key.
				replaceStep(i, s)
				return
			case existing.Skip == nil && s.Skip != nil:
				// This key already has a real match; drop the redundant placeholder.
				return
			case existing.Skip != nil && s.Skip != nil:
				// Both are placeholders; the more specific reason wins.
				existingReason, _ := existing.Skip.(string)
				newReason, _ := s.Skip.(string)
				if skipReasonPriority[newReason] > skipReasonPriority[existingReason] {
					replaceStep(i, s)
				}
				return
			}
			// Both are real matches with different content sharing a key — a
			// genuine misconfiguration; keep both and let Buildkite's own
			// pipeline-upload validation surface the duplicate key, same as
			// it always has for any other duplicate-key mistake.
			steps = append(steps, s)
			registerKeys(s, len(steps)-1)
			return
		}

		// Either s has no colliding key at all, or its keys reach into more than
		// one distinct existing step. In the second case picking which prior
		// owner to reassign is inherently ambiguous, and doing so would silently
		// steal a key from an unrelated step still sitting in steps untouched, so
		// every already-owned key keeps its existing mapping and only s's
		// genuinely new keys are registered. Any placeholder left redundant by
		// that is cleaned up by dropRedundantPlaceholders once the whole output
		// is known.
		steps = append(steps, s)
		registerNewKeys(s, len(steps)-1)
	}

	appendSkipPlaceholder := func(step Step, reason string) {
		skipped := step
		skipped.Skip = reason
		appendStep(skipped)
	}

	for _, w := range watch {
		if w.Default != nil {
			defaultSteps = w.Steps
			continue
		}
		except := false

		for _, ex := range w.ExceptPaths {
			if except {
				break
			}

			for _, f := range files {
				exceptMatch, errExcept := matchPath(ex, f, w.RegexPaths)
				if errExcept != nil {
					return nil, errExcept
				}
				if exceptMatch {
					log.Printf("excepted: %s\n", f)
					except = true
					break
				}
			}
		}

		if except {
			if skipOnNoChanges {
				for _, s := range w.Steps {
					appendSkipPlaceholder(s, skipExceptPathMessage)
				}
			}
			continue
		}

		matched := false
		excludedBySkipPath := false

		for _, p := range w.Paths {
			for _, f := range files {
				match, err := matchPath(p, f, w.RegexPaths)

				skip := false
				for _, sp := range w.SkipPaths {
					skipMatch, errSkip := matchPath(sp, f, w.RegexPaths)

					if errSkip != nil {
						return nil, errSkip
					}

					if skipMatch {
						skip = true
					}
				}

				if err != nil {
					return nil, err
				}

				if match && !skip {
					for _, s := range w.Steps {
						appendStep(s)
					}
					matched = true
					break
				}

				if match && skip {
					excludedBySkipPath = true
				}
			}
		}

		if matched && len(w.Steps) > 0 {
			anyMatched = true
		} else if skipOnNoChanges && len(w.Paths) > 0 {
			reason := skipNoChangesMessage
			if excludedBySkipPath {
				reason = skipPathExcludedMessage
			}
			for _, s := range w.Steps {
				appendSkipPlaceholder(s, reason)
			}
		}
	}

	if !anyMatched && defaultSteps != nil {
		for _, s := range defaultSteps {
			appendStep(s)
		}
	}

	steps = dropRedundantPlaceholders(steps)

	deduped := dedupSteps(steps)
	valid, invalid := filterValidSteps(deduped)

	// Log all invalid steps with helpful context
	for _, step := range invalid {
		logInvalidStep(step)
	}

	return valid, nil
}

// matchPath checks if the file f matches the path p.
// If useRegex is true, p is treated as a regexp2 regular expression.
func matchPath(p string, f string, useRegex bool) (bool, error) {
	if useRegex {
		re, err := regexp2.Compile(p)
		if err != nil {
			if strings.Contains(p, "*") {
				return false, fmt.Errorf("regex path matching failed for %q: %v (glob syntax is not supported when regex_paths is true)", p, err)
			}
			return false, fmt.Errorf("regex path matching failed for %q: %v", p, err)
		}
		re.MatchTimeout = 5 * time.Second
		match, err := re.MatchString(f)
		if err != nil {
			return false, fmt.Errorf("regex path matching failed for %q on file %q: %v", p, f, err)
		}
		return match, nil
	}
	// If the path contains a glob, the `doublestar.Match`
	// method is used to determine the match,
	// otherwise `strings.HasPrefix` is used.
	if strings.Contains(p, "*") {
		match, err := doublestar.Match(p, f)
		if err != nil {
			return false, fmt.Errorf("path matching failed: %v", err)
		}
		if match {
			return true, nil
		}
	}
	if strings.HasPrefix(f, p) {
		return true, nil
	}
	return false, nil
}

// dropRedundantPlaceholders removes any keyed skip placeholder that shares a
// key with another step in the output. A placeholder exists only to keep a
// depends_on reference resolvable, so once another step already carries that
// key the placeholder contributes no new target — and emitting it would put the
// same key in the pipeline twice, which Buildkite rejects at upload, failing the
// build before it starts.
//
// appendStep resolves a collision against a single prior owner as it builds the
// output, and drops the placeholder there for exactly this reason. A step whose
// keys reach into two different prior owners can't be resolved that way without
// stealing a key from an unrelated step, so those are cleaned up here instead,
// once the whole output is known.
//
// Real steps are always kept. Two real matches sharing a key is a genuine
// misconfiguration rather than something this flag introduced, and Buildkite's
// own duplicate-key validation surfaces it, same as it always has.
//
// A dropped placeholder takes any nested key it carried with it, even one no
// other step owns. That matches what appendStep already does when a placeholder
// collides with a single prior owner, and the alternative — stripping just the
// colliding keys off a copy of the step — would rewrite config the user wrote
// to mean something else.
func dropRedundantPlaceholders(steps []Step) []Step {
	claimed := map[string]bool{}
	for _, s := range steps {
		if s.Skip == nil {
			for _, k := range stepKeys(s) {
				claimed[k] = true
			}
		}
	}

	kept := make([]Step, 0, len(steps))
	for _, s := range steps {
		if s.Skip != nil {
			keys := stepKeys(s)

			// A keyless placeholder can't duplicate anything, so it always stays.
			redundant := false
			for _, k := range keys {
				if claimed[k] {
					redundant = true
					break
				}
			}
			if redundant {
				continue
			}

			for _, k := range keys {
				claimed[k] = true
			}
		}
		kept = append(kept, s)
	}

	return kept
}

func dedupSteps(steps []Step) []Step {
	unique := []Step{}
	for _, p := range steps {
		duplicate := false
		for _, t := range unique {
			if reflect.DeepEqual(p, t) {
				duplicate = true
				break
			}
		}

		if !duplicate {
			unique = append(unique, p)
		}
	}

	return unique
}

func generatePipeline(steps []Step, plugin Plugin) (*os.File, bool, error) {
	tmp, err := os.CreateTemp(os.TempDir(), "bmrd-")
	if err != nil {
		return nil, false, fmt.Errorf("could not create temporary pipeline file: %v", err)
	}

	yamlSteps := make([]yaml.Marshaler, len(steps))

	for i, step := range steps {
		yamlSteps[i] = step
	}

	if plugin.Wait {
		yamlSteps = append(yamlSteps, WaitStep{})
	}

	for _, cmd := range plugin.Hooks {
		yamlSteps = append(yamlSteps, Step{Command: cmd.Command})
	}

	yamlNotify := make([]yaml.Marshaler, len(plugin.Notify))
	for i, n := range plugin.Notify {
		yamlNotify[i] = n
	}

	pipeline := map[string][]yaml.Marshaler{
		"steps": yamlSteps,
	}

	if len(yamlNotify) > 0 {
		pipeline["notify"] = yamlNotify
	}

	data, err := yaml.Marshal(&pipeline)
	if err != nil {
		return nil, false, fmt.Errorf("could not serialize the pipeline: %v", err)
	}

	// Disable logging in context of go tests.
	if env("TEST_MODE", "") != "true" {
		fmt.Printf("Generated Pipeline:\n%s\n", string(data))
	}

	if err = os.WriteFile(tmp.Name(), data, 0o644); err != nil {
		return nil, false, fmt.Errorf("could not write step to temporary file: %v", err)
	}

	// Returns the temporary file and a boolean indicating whether or not the pipeline has steps
	if len(yamlSteps) == 0 {
		return tmp, false, nil
	} else {
		return tmp, true, nil
	}
}
