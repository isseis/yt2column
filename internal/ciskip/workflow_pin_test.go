//go:build test

package ciskip

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const (
	workflowRelPath   = "../../.github/workflows/ci.yml"
	cmdMainRelPath    = "../../cmd/ciskip/main.go"
	jobIndent         = 2
	jobFieldIndent    = 4
	stepItemIndent    = 6
	stepFieldIndent   = 8
	nestedFieldIndent = 6
	envEntryIndent    = 10
	checkJobTimeout   = "10"
	fakeMktempExit    = "3"
)

type ciStep struct {
	name    string
	id      string
	env     map[string]string
	runBody string
	hasRun  bool
}

type ciJob struct {
	id             string
	name           string
	timeoutMinutes string
	needs          []string
	ifCond         string
	hasIf          bool
	hasNeeds       bool
	hasPermissions bool
	permissions    map[string]string
	permScalar     string
	outputs        map[string]string
	steps          []ciStep
}

type ciWorkflow struct {
	rawLines      []string
	hasTopPerms   bool
	topPerms      map[string]string
	topPermScalar string
	jobs          map[string]*ciJob
	jobOrder      []string
}

func readWorkflow(t *testing.T) *ciWorkflow {
	t.Helper()
	data, err := os.ReadFile(workflowRelPath)
	if err != nil {
		t.Fatalf("read %s: %v", workflowRelPath, err)
	}
	return parseWorkflow(t, string(data))
}

func parseWorkflow(t *testing.T, content string) *ciWorkflow {
	t.Helper()
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	wf := &ciWorkflow{
		rawLines: lines,
		topPerms: make(map[string]string),
		jobs:     make(map[string]*ciJob),
	}

	inJobs := false
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		indent := leadingSpaces(line)
		if indent == 0 {
			inJobs = false
			if line == "jobs:" {
				inJobs = true
				continue
			}
			if strings.HasPrefix(line, "permissions:") {
				wf.hasTopPerms = true
				rest := strings.TrimSpace(strings.TrimPrefix(line, "permissions:"))
				if rest != "" {
					wf.topPermScalar = rest
				} else {
					i = parseKeyValueMap(lines, i, jobIndent, wf.topPerms)
				}
			}
			continue
		}
		header := strings.TrimSpace(stripYAMLComment(line))
		if inJobs && indent == jobIndent && strings.HasSuffix(header, ":") {
			jobID := strings.TrimSuffix(header, ":")
			end := i + 1
			for end < len(lines) {
				next := lines[end]
				nt := strings.TrimSpace(next)
				if nt != "" && !strings.HasPrefix(nt, "#") && leadingSpaces(next) <= jobIndent {
					break
				}
				end++
			}
			job := parseJob(t, jobID, lines[i:end])
			wf.jobs[jobID] = job
			wf.jobOrder = append(wf.jobOrder, jobID)
			i = end - 1
		}
	}
	return wf
}

func parseJob(t *testing.T, id string, lines []string) *ciJob {
	t.Helper()
	job := &ciJob{
		id:          id,
		permissions: make(map[string]string),
		outputs:     make(map[string]string),
	}
	for i := 1; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if leadingSpaces(line) != jobFieldIndent {
			continue
		}
		key, val, ok := strings.Cut(trimmed, ":")
		if !ok {
			continue
		}
		val = strings.TrimSpace(val)
		switch key {
		case "name":
			job.name = val
		case "timeout-minutes":
			job.timeoutMinutes = val
		case "if":
			job.hasIf = true
			job.ifCond = val
		case "needs":
			job.hasNeeds = true
			if val != "" {
				job.needs = parseInlineList(val)
			} else {
				i = parseBlockList(lines, i, nestedFieldIndent, &job.needs)
			}
		case "permissions":
			job.hasPermissions = true
			if val != "" {
				job.permScalar = val
			} else {
				i = parseKeyValueMap(lines, i, nestedFieldIndent, job.permissions)
			}
		case "outputs":
			i = parseKeyValueMap(lines, i, nestedFieldIndent, job.outputs)
		case "steps":
			steps, nextIdx := parseSteps(t, lines, i)
			job.steps = steps
			i = nextIdx
		}
	}
	return job
}

func parseSteps(t *testing.T, lines []string, start int) ([]ciStep, int) {
	t.Helper()
	var steps []ciStep
	i := start + 1
	for i < len(lines) {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			i++
			continue
		}
		indent := leadingSpaces(line)
		if indent < stepItemIndent {
			break
		}
		if indent == stepItemIndent && strings.HasPrefix(trimmed, "- ") {
			end := i + 1
			for end < len(lines) {
				next := lines[end]
				nt := strings.TrimSpace(next)
				if nt != "" && !strings.HasPrefix(nt, "#") && leadingSpaces(next) <= stepItemIndent {
					break
				}
				end++
			}
			steps = append(steps, parseOneStep(t, lines[i:end]))
			i = end
			continue
		}
		i++
	}
	return steps, i - 1
}

func parseOneStep(t *testing.T, lines []string) ciStep {
	t.Helper()
	step := ciStep{env: make(map[string]string)}
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		indent := leadingSpaces(line)
		field := ""
		switch {
		case i == 0 && indent == stepItemIndent && strings.HasPrefix(trimmed, "- "):
			field = strings.TrimPrefix(trimmed, "- ")
		case indent == stepFieldIndent:
			field = trimmed
		default:
			continue
		}
		key, val, ok := strings.Cut(field, ":")
		if !ok {
			continue
		}
		val = strings.TrimSpace(val)
		switch key {
		case "name":
			step.name = val
		case "id":
			step.id = val
		case "env":
			i = parseKeyValueMap(lines, i, envEntryIndent, step.env)
		case "run":
			step.hasRun = true
			switch val {
			case "|", "|-":
				body, nextIdx := parseBlockScalar(lines, i, stepFieldIndent)
				step.runBody = body
				i = nextIdx
			case "|+", ">", ">-", ">+":
				t.Fatalf("unsupported YAML block scalar %q in step %q; update parseOneStep", val, step.name)
			default:
				step.runBody = val
			}
		}
	}
	return step
}

func parseBlockScalar(lines []string, headerIdx, parentIndent int) (string, int) {
	var raw []string
	minIndent := -1
	i := headerIdx + 1
	for i < len(lines) {
		line := lines[i]
		if strings.TrimSpace(line) == "" {
			raw = append(raw, "")
			i++
			continue
		}
		indent := leadingSpaces(line)
		if indent <= parentIndent {
			break
		}
		if minIndent < 0 || indent < minIndent {
			minIndent = indent
		}
		raw = append(raw, line)
		i++
	}
	for len(raw) > 0 && raw[len(raw)-1] == "" {
		raw = raw[:len(raw)-1]
	}
	if minIndent < 0 {
		return "", i - 1
	}
	dedented := make([]string, len(raw))
	for idx, l := range raw {
		if l == "" {
			dedented[idx] = ""
		} else {
			dedented[idx] = l[minIndent:]
		}
	}
	return strings.Join(dedented, "\n") + "\n", i - 1
}

func parseKeyValueMap(lines []string, headerIdx, entryIndent int, dst map[string]string) int {
	i := headerIdx + 1
	for i < len(lines) {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			i++
			continue
		}
		if leadingSpaces(line) != entryIndent {
			break
		}
		k, v, ok := strings.Cut(trimmed, ":")
		if ok {
			dst[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
		i++
	}
	return i - 1
}

func parseBlockList(lines []string, headerIdx, itemIndent int, dst *[]string) int {
	i := headerIdx + 1
	for i < len(lines) {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			i++
			continue
		}
		if leadingSpaces(line) != itemIndent || !strings.HasPrefix(trimmed, "- ") {
			break
		}
		*dst = append(*dst, strings.TrimSpace(strings.TrimPrefix(trimmed, "- ")))
		i++
	}
	return i - 1
}

func parseInlineList(val string) []string {
	if strings.HasPrefix(val, "[") && strings.HasSuffix(val, "]") {
		inner := strings.TrimSpace(val[1 : len(val)-1])
		if inner == "" {
			return nil
		}
		parts := strings.Split(inner, ",")
		out := make([]string, 0, len(parts))
		for _, p := range parts {
			out = append(out, strings.TrimSpace(p))
		}
		return out
	}
	return []string{val}
}

func leadingSpaces(s string) int {
	n := 0
	for n < len(s) && s[n] == ' ' {
		n++
	}
	return n
}

func findStepByID(t *testing.T, job *ciJob, id string) ciStep {
	t.Helper()
	var found []ciStep
	for _, s := range job.steps {
		if s.id == id {
			found = append(found, s)
		}
	}
	if len(found) != 1 {
		t.Fatalf("job %q has %d steps with id %q, want 1", job.id, len(found), id)
	}
	return found[0]
}

// extractCLIFlagsFromMain parses cmd/ciskip/main.go and returns all flag names
// registered on the FlagSet in parseArgs.
func extractCLIFlagsFromMain(t *testing.T) []string {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, cmdMainRelPath, nil, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", cmdMainRelPath, err)
	}
	var names []string
	ast.Inspect(file, func(n ast.Node) bool {
		fn, ok := n.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "parseArgs" {
			return true
		}
		ast.Inspect(fn.Body, func(inner ast.Node) bool {
			call, ok := inner.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			recv, ok := sel.X.(*ast.Ident)
			if !ok || recv.Name != "flags" {
				return true
			}
			var argIdx int
			switch sel.Sel.Name {
			case "StringVar", "BoolVar", "IntVar", "Int64Var", "UintVar", "Uint64Var", "Float64Var", "DurationVar", "TextVar", "Var":
				argIdx = 1
			case "String", "Bool", "Int", "Int64", "Uint", "Uint64", "Float64", "Duration", "Func", "BoolFunc":
				argIdx = 0
			case "SetOutput", "Parse", "NArg":
				return true
			default:
				t.Fatalf("unexpected flags.%s call in %s parseArgs; update extractCLIFlagsFromMain", sel.Sel.Name, cmdMainRelPath)
				return false
			}
			if len(call.Args) <= argIdx {
				t.Fatalf("flags.%s call has %d args, need index %d", sel.Sel.Name, len(call.Args), argIdx)
			}
			lit, ok := call.Args[argIdx].(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				t.Fatalf("flags.%s flag name argument must be a string literal", sel.Sel.Name)
			}
			unquoted, err := strconv.Unquote(lit.Value)
			if err != nil {
				t.Fatalf("unquote flag name %s: %v", lit.Value, err)
			}
			names = append(names, unquoted)
			return true
		})
		return false
	})
	if len(names) == 0 {
		t.Fatalf("no flags found in %s parseArgs", cmdMainRelPath)
	}
	slices.Sort(names)
	return names
}

// extractWorkflowCLIFlags extracts all --<name>= flags passed to `go run ./cmd/ciskip`
// in the check step's run body, failing if the invocation is missing or any flag repeats.
func extractWorkflowCLIFlags(t *testing.T, runBody string) []string {
	t.Helper()
	lines := strings.Split(runBody, "\n")
	var commands []string
	for i := 0; i < len(lines); i++ {
		if !strings.Contains(lines[i], "go run ./cmd/ciskip") {
			continue
		}
		var b strings.Builder
		for {
			b.WriteString(lines[i])
			b.WriteByte('\n')
			if !strings.HasSuffix(strings.TrimRight(lines[i], " \t"), `\`) || i+1 >= len(lines) {
				break
			}
			i++
		}
		commands = append(commands, b.String())
	}
	if len(commands) != 1 {
		t.Fatalf("found %d `go run ./cmd/ciskip` invocations in check step, want 1", len(commands))
	}
	flagRe := regexp.MustCompile(`--([a-z0-9-]+)=`)
	submatches := flagRe.FindAllStringSubmatch(commands[0], -1)
	seen := make(map[string]struct{}, len(submatches))
	var names []string
	for _, m := range submatches {
		name := m[1]
		if _, dup := seen[name]; dup {
			t.Fatalf("duplicate CLI flag --%s in ci.yml check step", name)
		}
		seen[name] = struct{}{}
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

func TestCIWorkflowCheckChangesPin(t *testing.T) {
	wf := readWorkflow(t)
	checkJob := wf.jobs["check-changes"]
	if checkJob == nil {
		t.Fatal("ci.yml has no check-changes job")
	}

	t.Run("required_job_names_match_ci_workflow", func(t *testing.T) {
		var workflowNames []string
		seen := make(map[string]struct{})
		for _, id := range wf.jobOrder {
			job := wf.jobs[id]
			if id != "check-changes" && !slices.Contains(job.needs, "check-changes") {
				continue
			}
			if job.name == "" {
				t.Fatalf("job %q has empty name", id)
			}
			if _, dup := seen[job.name]; dup {
				t.Fatalf("duplicate job display name %q in ci.yml", job.name)
			}
			seen[job.name] = struct{}{}
			workflowNames = append(workflowNames, job.name)
		}
		slices.Sort(workflowNames)
		want := slices.Clone(requiredJobNames)
		slices.Sort(want)
		if !slices.Equal(workflowNames, want) {
			t.Errorf("ci.yml check-changes + dependents = %v, internal/ciskip requiredJobNames = %v", workflowNames, want)
		}
	})

	// Intentionally mirrors secret-scan independence and extension's needs/if from
	// extension/test/repository.test.ts so Go-only `make test` checks the full
	// heavy vs always-run job partition without requiring Node.js.
	t.Run("always_run_and_heavy_job_conditions", func(t *testing.T) {
		for _, alwaysID := range []string{"doc-guard", "secret-scan"} {
			job := wf.jobs[alwaysID]
			if job == nil {
				t.Fatalf("ci.yml is missing always-run job %q", alwaysID)
			}
			if job.hasNeeds {
				t.Errorf("always-run job %q must not declare needs (got %v)", alwaysID, job.needs)
			}
			if job.hasIf {
				t.Errorf("always-run job %q must not declare if (got %q)", alwaysID, job.ifCond)
			}
		}

		heavyWant := map[string]string{
			"test-product": "needs.check-changes.outputs.has-product-changes == 'true'",
			"test-dev":     "needs.check-changes.outputs.has-dev-changes == 'true'",
			"lint":         "needs.check-changes.outputs.has-product-changes == 'true' || needs.check-changes.outputs.has-dev-changes == 'true'",
			"extension":    "needs.check-changes.outputs.has-extension-changes == 'true'",
		}
		for id, wantIf := range heavyWant {
			job := wf.jobs[id]
			if job == nil {
				t.Fatalf("ci.yml is missing heavy job %q", id)
			}
			if !slices.Equal(job.needs, []string{"check-changes"}) {
				t.Errorf("job %q needs = %v, want [check-changes]", id, job.needs)
			}
			if !job.hasIf || job.ifCond != wantIf {
				t.Errorf("job %q if = %q, want %q", id, job.ifCond, wantIf)
			}
		}

		wantOutputs := map[string]string{
			"has-product-changes":   "${{ steps.check.outputs.has-product-changes }}",
			"has-dev-changes":       "${{ steps.check.outputs.has-dev-changes }}",
			"has-extension-changes": "${{ steps.check.outputs.has-extension-changes }}",
		}
		if !maps.Equal(checkJob.outputs, wantOutputs) {
			t.Errorf("check-changes outputs = %v, want %v", checkJob.outputs, wantOutputs)
		}
	})

	t.Run("check_changes_wiring_and_cli_flags", func(t *testing.T) {
		if checkJob.timeoutMinutes != checkJobTimeout {
			t.Errorf("check-changes timeout-minutes = %q, want %q", checkJob.timeoutMinutes, checkJobTimeout)
		}

		for _, step := range checkJob.steps {
			if step.hasRun && strings.Contains(step.runBody, "${{") {
				t.Errorf("check-changes step %q embeds ${{ directly in run body", step.name)
			}
			if step.id != "check" {
				for k, v := range step.env {
					if k == "GH_TOKEN" || k == "GITHUB_TOKEN" || strings.Contains(v, "secrets.") {
						t.Errorf("non-check step %q must not receive token/secret env %s=%q", step.name, k, v)
					}
				}
			}
		}

		check := findStepByID(t, checkJob, "check")
		wantEnv := map[string]string{
			"GH_TOKEN":                "${{ secrets.GITHUB_TOKEN }}",
			"GOTOOLCHAIN":             "local",
			"CISKIP_NORMAL_PRODUCT":   "${{ steps.normal.outputs.has-product-changes }}",
			"CISKIP_NORMAL_DEV":       "${{ steps.normal.outputs.has-dev-changes }}",
			"CISKIP_NORMAL_EXT":       "${{ steps.normal.outputs.has-extension-changes }}",
			"CISKIP_WASM_DEP_DIRS_OK": "${{ steps.normal.outputs.wasm-dep-dirs-ok }}",
			"CISKIP_PKG_DIRS_OK":      "${{ steps.normal.outputs.pkg-dirs-ok }}",
			"CISKIP_REPO":             "${{ github.repository }}",
			"CISKIP_HEAD_REPO":        "${{ github.event.pull_request.head.repo.full_name }}",
			"CISKIP_BASE_REPO":        "${{ github.event.pull_request.base.repo.full_name }}",
			"CISKIP_BASE_REF":         "${{ github.event.pull_request.base.ref }}",
			"CISKIP_PR_NUMBER":        "${{ github.event.pull_request.number }}",
			"CISKIP_HEAD_SHA":         "${{ github.event.pull_request.head.sha }}",
			"CISKIP_RUN_ATTEMPT":      "${{ github.run_attempt }}",
		}
		if !maps.Equal(check.env, wantEnv) {
			t.Errorf("check step env = %v, want %v", check.env, wantEnv)
		}

		// go run ./cmd/testsplit must not fetch a toolchain over the network.
		normal := findStepByID(t, checkJob, "normal")
		if want := map[string]string{"GOTOOLCHAIN": "local"}; !maps.Equal(normal.env, want) {
			t.Errorf("normal step env = %v, want %v", normal.env, want)
		}

		wfFlags := extractWorkflowCLIFlags(t, check.runBody)
		cliFlags := extractCLIFlagsFromMain(t)
		if !slices.Equal(wfFlags, cliFlags) {
			t.Errorf("ci.yml check step flags = %v, cmd/ciskip flags = %v", wfFlags, cliFlags)
		}
	})

	t.Run("normal_step_wasm_dep_dirs_ok_behavior", func(t *testing.T) {
		normal := findStepByID(t, checkJob, "normal")
		cases := []struct {
			name        string
			wasmScript  string
			wantExt     string
			wantWasmOK  string
			wantDepDirs string
		}{
			{
				name:        "wasm_dep_dirs_succeeds",
				wasmScript:  "#!/usr/bin/env bash\nprintf 'internal/writer/\\n'\n",
				wantExt:     "false",
				wantWasmOK:  "true",
				wantDepDirs: "internal/writer/\n",
			},
			{
				name:       "wasm_dep_dirs_fails",
				wasmScript: "#!/usr/bin/env bash\nexit 1\n",
				wantExt:    "true",
				wantWasmOK: "false",
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				res := runClassifyStep(t, normal.runBody, classifyStepSetup{
					wasmScript:  tc.wasmScript,
					splitResult: "product=false\ndev=false\nreason=none\n",
					changedPath: "docs/a.md",
				})
				want := map[string]string{
					"has-product-changes":   "false",
					"has-dev-changes":       "false",
					"pkg-dirs-ok":           "true",
					"has-extension-changes": tc.wantExt,
					"wasm-dep-dirs-ok":      tc.wantWasmOK,
				}
				if !maps.Equal(res.outputs, want) {
					t.Errorf("normal step GITHUB_OUTPUT = %v, want %v", res.outputs, want)
				}
				if tc.wantDepDirs != "" {
					gotDep, err := os.ReadFile(filepath.Join(res.runnerTemp, "wasm-dep-dirs"))
					if err != nil {
						t.Fatalf("read RUNNER_TEMP/wasm-dep-dirs: %v", err)
					}
					if string(gotDep) != tc.wantDepDirs {
						t.Errorf("RUNNER_TEMP/wasm-dep-dirs = %q, want %q", string(gotDep), tc.wantDepDirs)
					}
				}
			})
		}
	})

	// The classification of the Go test jobs: testsplit's result is taken only
	// in its exact accepted shape, and every other outcome runs both jobs and
	// leaves the package directory lists untrusted (pkg-dirs-ok=false).
	t.Run("normal_step_testsplit_classification", func(t *testing.T) {
		normal := findStepByID(t, checkJob, "normal")
		const none = "reason=none\n"
		cases := []classifyStepCase{
			{
				name:        "product_only",
				setup:       classifyStepSetup{splitResult: "product=true\ndev=false\n" + none, changedPath: "docs/a.md"},
				wantProduct: "true", wantDev: "false", wantPkgOK: "true",
			},
			{
				name:        "dev_only",
				setup:       classifyStepSetup{splitResult: "product=false\ndev=true\n" + none, changedPath: "docs/a.md"},
				wantProduct: "false", wantDev: "true", wantPkgOK: "true",
			},
			{
				name:        "go_run_fails",
				setup:       classifyStepSetup{splitExit: 1, splitResult: "product=false\ndev=false\n" + none, changedPath: "docs/a.md"},
				wantProduct: "true", wantDev: "true", wantPkgOK: "false",
				wantLog: "testsplit: fallback to both sides (go run failed, status=1)",
			},
			{
				// Written before a nonzero exit, to show the exit code gates the file.
				name:        "go_run_exit_2",
				setup:       classifyStepSetup{splitExit: 2, splitResult: "product=false\ndev=false\n" + none, changedPath: "docs/a.md"},
				wantProduct: "true", wantDev: "true", wantPkgOK: "false",
				wantLog: "testsplit: fallback to both sides (go run failed, status=2)",
			},
			{
				name:        "result_file_missing",
				setup:       classifyStepSetup{noResult: true, changedPath: "docs/a.md"},
				wantProduct: "true", wantDev: "true", wantPkgOK: "false",
				wantLog: "testsplit: fallback to both sides (unexpected result file)",
			},
			{
				name:        "result_file_empty",
				setup:       classifyStepSetup{splitResult: "", changedPath: "docs/a.md"},
				wantProduct: "true", wantDev: "true", wantPkgOK: "false",
				wantLog: "testsplit: fallback to both sides (unexpected result file)",
			},
			{
				name:        "result_file_two_lines",
				setup:       classifyStepSetup{splitResult: "product=false\ndev=false\n", changedPath: "docs/a.md"},
				wantProduct: "true", wantDev: "true", wantPkgOK: "false",
				wantLog: "testsplit: fallback to both sides (unexpected result file)",
			},
			{
				name:        "result_file_extra_line",
				setup:       classifyStepSetup{splitResult: "product=false\ndev=false\n" + none + "extra=1\n", changedPath: "docs/a.md"},
				wantProduct: "true", wantDev: "true", wantPkgOK: "false",
				wantLog: "testsplit: fallback to both sides (unexpected result file)",
			},
			{
				name:        "result_file_no_final_newline",
				setup:       classifyStepSetup{splitResult: "product=false\ndev=false\nreason=none", changedPath: "docs/a.md"},
				wantProduct: "true", wantDev: "true", wantPkgOK: "false",
				wantLog: "testsplit: fallback to both sides (unexpected result file)",
			},
			{
				name:        "result_file_bad_value",
				setup:       classifyStepSetup{splitResult: "product=maybe\ndev=false\n" + none, changedPath: "docs/a.md"},
				wantProduct: "true", wantDev: "true", wantPkgOK: "false",
				wantLog: "testsplit: fallback to both sides (unexpected result file)",
			},
			{
				// A reason other than none: testsplit already wrote true for
				// both; the step must not trust a false pair that comes with one.
				name:        "reason_not_none_with_false_pair",
				setup:       classifyStepSetup{splitResult: "product=false\ndev=false\nreason=go_list_failed\n", changedPath: "docs/a.md"},
				wantProduct: "true", wantDev: "true", wantPkgOK: "false",
				wantLog: "testsplit: fallback to both sides (unexpected result file)",
			},
			{
				name:        "reason_not_none_both_true",
				setup:       classifyStepSetup{splitResult: "product=true\ndev=true\nreason=git_failed\n", changedPath: "docs/a.md"},
				wantProduct: "true", wantDev: "true", wantPkgOK: "false",
				wantLog: "testsplit: fallback to both sides (unexpected result file)",
			},
			{
				// The step's own git diff fails: testsplit's answer is not
				// cross-checked, so both jobs run and the lists are untrusted.
				name:        "step_git_diff_fails",
				setup:       classifyStepSetup{splitResult: "product=false\ndev=false\n" + none, changedPath: "docs/a.md", r1DiffFails: true},
				wantProduct: "true", wantDev: "true", wantPkgOK: "false",
				wantLog: "testsplit: fallback to both sides (git diff failed)",
			},
		}
		// Each path of the fixed list of rule R1 runs both jobs although
		// testsplit said neither is needed; the near misses do not.
		for _, path := range []string{
			"go.mod", "go.sum", "Makefile", ".golangci.yml", ".pre-commit-config.yaml",
			"extension/scripts/wasm-dep-dirs.sh", "extension/scripts/has-extension-changes.sh",
			".github/workflows/ci.yml", ".github/workflows/release.yml",
			"cmd/ciskip/main.go", "cmd/testsplit/main.go",
			"internal/ciskip/ciskip.go", "internal/cmdrunner/cmdrunner.go", "internal/signalrun/run.go",
			"internal/strictjson/strictjson.go", "internal/testsplit/rule.go",
			"internal/testsplit/testdata/a\tb.txt",
		} {
			cases = append(cases, classifyStepCase{
				name:        "r1_" + path,
				setup:       classifyStepSetup{splitResult: "product=false\ndev=false\n" + none, changedPath: path},
				wantProduct: "true", wantDev: "true", wantPkgOK: "true",
			})
		}
		for _, path := range []string{
			"sub/go.mod", "go.mod.bak", "Makefile.local", ".github/CODEOWNERS", "extension/scripts/other.sh",
			"cmd/ciskipx/main.go", "internal/testsplitx/a.go", "internal/ciskip", "docs/a.md",
		} {
			cases = append(cases, classifyStepCase{
				name:        "not_r1_" + path,
				setup:       classifyStepSetup{splitResult: "product=false\ndev=false\n" + none, changedPath: path},
				wantProduct: "false", wantDev: "false", wantPkgOK: "true",
			})
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				res := runClassifyStep(t, normal.runBody, tc.setup)
				if got := res.outputs["has-product-changes"]; got != tc.wantProduct {
					t.Errorf("has-product-changes = %q, want %q", got, tc.wantProduct)
				}
				if got := res.outputs["has-dev-changes"]; got != tc.wantDev {
					t.Errorf("has-dev-changes = %q, want %q", got, tc.wantDev)
				}
				if got := res.outputs["pkg-dirs-ok"]; got != tc.wantPkgOK {
					t.Errorf("pkg-dirs-ok = %q, want %q", got, tc.wantPkgOK)
				}
				if tc.wantLog != "" && !strings.Contains(res.stdout, tc.wantLog+"\n") {
					t.Errorf("stdout missing %q:\n%s", tc.wantLog, res.stdout)
				}
				if tc.wantLog == "" && strings.Contains(res.stdout, "fallback to both sides") {
					t.Errorf("unexpected fallback line:\n%s", res.stdout)
				}
				wantArgs := []string{
					"run", "./cmd/testsplit", "classify",
					"--base", "origin/main",
					"--result-file", filepath.Join(res.runnerTemp, "testsplit-result"),
					"--pkg-dirs", filepath.Join(res.runnerTemp, "pkg-dirs"),
					"--deleted-pkg-dirs", filepath.Join(res.runnerTemp, "deleted-pkg-dirs"),
				}
				if !slices.Equal(res.goArgs, wantArgs) {
					t.Errorf("go args = %v, want %v", res.goArgs, wantArgs)
				}
				// The step's own diff of rule R1 paths: unquoted paths, no
				// rename detection (the old path of a rename counts), and the
				// whole branch range.
				wantDiff := "-c core.quotePath=false diff -z --no-renames --ignore-submodules=none --name-only origin/main...HEAD"
				if !slices.Contains(res.gitArgs, wantDiff) {
					t.Errorf("git calls = %q, want one equal to %q", res.gitArgs, wantDiff)
				}
			})
		}
	})
}

// classifyStepCase is one row of the "Classify changed files" table: the
// fakes, and the outputs and the log line the step must produce.
type classifyStepCase struct {
	name        string
	setup       classifyStepSetup
	wantProduct string
	wantDev     string
	wantPkgOK   string
	wantLog     string // a line the step must print; empty for none
}

// classifyStepSetup describes the fakes the "Classify changed files" step runs
// against: a fake go standing for testsplit, a fake git, and fake extension
// scripts.
type classifyStepSetup struct {
	// wasmScript is the body of the fake extension/scripts/wasm-dep-dirs.sh;
	// empty means a script that lists one directory.
	wasmScript string
	// splitResult is what the fake go writes to --result-file, unless noResult.
	splitResult string
	noResult    bool
	// splitExit is the exit status of the fake go.
	splitExit int
	// changedPath is the one path the fake git reports as changed.
	changedPath string
	// r1DiffFails makes the fake git fail only for the step's own diff of rule
	// R1 (the one with --ignore-submodules=none).
	r1DiffFails bool
}

type classifyStepResult struct {
	outputs    map[string]string
	stdout     string
	goArgs     []string
	gitArgs    []string // one line per fake git call, arguments joined by a space
	runnerTemp string
}

// runClassifyStep runs the "Classify changed files" step body in a temporary
// directory with fake go, git, and extension scripts first on PATH.
func runClassifyStep(t *testing.T, body string, setup classifyStepSetup) classifyStepResult {
	t.Helper()
	root := t.TempDir()
	binDir := filepath.Join(root, "bin")
	scriptsDir := filepath.Join(root, "extension", "scripts")
	runnerTemp := filepath.Join(root, "runner-temp")
	ghOutput := filepath.Join(root, "github-output")
	goArgsFile := filepath.Join(root, "go-args.log")
	gitArgsFile := filepath.Join(root, "git-args.log")
	for _, d := range []string{binDir, scriptsDir, runnerTemp} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}
	if err := os.WriteFile(ghOutput, nil, 0o600); err != nil {
		t.Fatalf("init github output: %v", err)
	}
	wasmScript := setup.wasmScript
	if wasmScript == "" {
		wasmScript = "#!/usr/bin/env bash\nprintf 'internal/writer/\\n'\n"
	}
	fakes := map[string]string{
		filepath.Join(binDir, "go"): "#!/usr/bin/env bash\n" +
			"printf '%s\\n' \"$@\" > \"$FAKE_GO_ARGS\"\n" +
			"prev=\"\"\n" +
			"for arg in \"$@\"; do\n" +
			"  if [ \"$prev\" = --result-file ] && [ -z \"${FAKE_NO_RESULT:-}\" ]; then printf '%s' \"$FAKE_SPLIT_RESULT\" > \"$arg\"; fi\n" +
			"  prev=\"$arg\"\n" +
			"done\n" +
			"exit \"$FAKE_GO_EXIT\"\n",
		filepath.Join(binDir, "git"): "#!/usr/bin/env bash\n" +
			"printf '%s\\n' \"$*\" >> \"$FAKE_GIT_ARGS\"\n" +
			"case \" $* \" in\n" +
			"  *--ignore-submodules=none*) [ -z \"${FAKE_R1_DIFF_FAILS:-}\" ] || exit 1 ;;\n" +
			"esac\n" +
			"printf '%s\\0' \"$FAKE_CHANGED_PATH\"\n",
		filepath.Join(scriptsDir, "wasm-dep-dirs.sh"):         wasmScript,
		filepath.Join(scriptsDir, "has-extension-changes.sh"): "#!/usr/bin/env bash\ncat >/dev/null\nprintf 'false\\n'\n",
	}
	for path, content := range fakes {
		if err := os.WriteFile(path, []byte(content), 0o700); err != nil {
			t.Fatalf("write fake %s: %v", filepath.Base(path), err)
		}
	}

	env := []string{
		"PATH=" + binDir + string(os.PathListSeparator) + os.Getenv("PATH"),
		"RUNNER_TEMP=" + runnerTemp,
		"GITHUB_OUTPUT=" + ghOutput,
		"FAKE_GO_ARGS=" + goArgsFile,
		"FAKE_GIT_ARGS=" + gitArgsFile,
		"FAKE_GO_EXIT=" + strconv.Itoa(setup.splitExit),
		"FAKE_SPLIT_RESULT=" + setup.splitResult,
		"FAKE_CHANGED_PATH=" + setup.changedPath,
	}
	if setup.noResult {
		env = append(env, "FAKE_NO_RESULT=1")
	}
	if setup.r1DiffFails {
		env = append(env, "FAKE_R1_DIFF_FAILS=1")
	}
	cmd := exec.CommandContext(t.Context(), "bash", "-eo", "pipefail", "-c", body)
	cmd.Dir = root
	cmd.Env = env
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		t.Fatalf("classify step script failed: %v\noutput:\n%s", err, out.String())
	}

	var goArgs []string
	if data, err := os.ReadFile(goArgsFile); err == nil {
		goArgs = strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	}
	var gitArgs []string
	if data, err := os.ReadFile(gitArgsFile); err == nil {
		gitArgs = strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	}
	return classifyStepResult{
		outputs:    readGitHubOutputs(t, ghOutput),
		stdout:     out.String(),
		goArgs:     goArgs,
		gitArgs:    gitArgs,
		runnerTemp: runnerTemp,
	}
}

func TestCIWorkflowPermissions(t *testing.T) {
	wf := readWorkflow(t)

	if !wf.hasTopPerms || wf.topPermScalar != "" {
		t.Fatalf("top-level permissions missing or scalar (%q)", wf.topPermScalar)
	}
	wantTop := map[string]string{"contents": "read"}
	if !maps.Equal(wf.topPerms, wantTop) {
		t.Errorf("top-level permissions = %v, want %v", wf.topPerms, wantTop)
	}

	checkJob := wf.jobs["check-changes"]
	if checkJob == nil {
		t.Fatal("ci.yml has no check-changes job")
	}
	if !checkJob.hasPermissions || checkJob.permScalar != "" {
		t.Fatalf("check-changes permissions missing or scalar (%q)", checkJob.permScalar)
	}
	wantCheck := map[string]string{
		"contents": "read",
		"actions":  "read",
		"checks":   "read",
	}
	if !maps.Equal(checkJob.permissions, wantCheck) {
		t.Errorf("check-changes permissions = %v, want %v", checkJob.permissions, wantCheck)
	}

	for _, id := range wf.jobOrder {
		if id == "check-changes" {
			continue
		}
		if wf.jobs[id].hasPermissions {
			t.Errorf("job %q must not declare permissions", id)
		}
	}

	forbidden := regexp.MustCompile(`(?i):\s*['"]?write\b|\bwrite-all\b|\bread-all\b`)
	for idx, line := range wf.rawLines {
		code := stripYAMLComment(line)
		if forbidden.MatchString(code) {
			t.Errorf("ci.yml:%d contains forbidden permission token: %q", idx+1, line)
		}
	}
}

// stripYAMLComment removes an unquoted '#' comment suffix from a YAML line.
func stripYAMLComment(line string) string {
	inSingle := false
	inDouble := false
	for i := range len(line) {
		c := line[i]
		if c == '\'' && !inDouble {
			inSingle = !inSingle
			continue
		}
		if c == '"' && !inSingle {
			inDouble = !inDouble
			continue
		}
		if c == '#' && !inSingle && !inDouble {
			return line[:i]
		}
	}
	return line
}

func readGitHubOutputs(t *testing.T, path string) map[string]string {
	t.Helper()
	outBytes, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read GITHUB_OUTPUT: %v", err)
	}
	outputs := make(map[string]string)
	for line := range strings.SplitSeq(strings.TrimSuffix(string(outBytes), "\n"), "\n") {
		if line == "" {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			t.Fatalf("malformed GITHUB_OUTPUT line %q", line)
		}
		if prev, dup := outputs[k]; dup {
			t.Fatalf("duplicate GITHUB_OUTPUT key %q (previous=%q, next=%q)", k, prev, v)
		}
		outputs[k] = v
	}
	return outputs
}

type checkStepRunResult struct {
	stdout  string
	stderr  string
	outputs map[string]string
	goCalls int
	goArgs  []string
	tempDir string
}

func runCheckStepScript(
	t *testing.T,
	script string,
	envOverrides map[string]string,
	fakeGoScript string,
	fakeMktempScript string,
) checkStepRunResult {
	t.Helper()

	root := t.TempDir()
	binDir := filepath.Join(root, "bin")
	runnerTemp := filepath.Join(root, "runner-temp")
	ghOutput := filepath.Join(root, "github-output")
	goLog := filepath.Join(root, "go-calls.log")
	goArgsFile := filepath.Join(root, "go-args.log")

	for _, dir := range []string{binDir, runnerTemp} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}
	if err := os.WriteFile(ghOutput, nil, 0o600); err != nil {
		t.Fatalf("init github output: %v", err)
	}

	writeExec := func(name, body string) {
		p := filepath.Join(binDir, name)
		if err := os.WriteFile(p, []byte(body), 0o700); err != nil {
			t.Fatalf("write fake %s: %v", name, err)
		}
	}
	writeExec("go", fakeGoScript)
	if fakeMktempScript != "" {
		writeExec("mktemp", fakeMktempScript)
	}

	envMap := map[string]string{
		"PATH":                    binDir + string(os.PathListSeparator) + os.Getenv("PATH"),
		"RUNNER_TEMP":             runnerTemp,
		"GITHUB_OUTPUT":           ghOutput,
		"FAKE_GO_LOG":             goLog,
		"FAKE_GO_ARGS":            goArgsFile,
		"CISKIP_NORMAL_PRODUCT":   "true",
		"CISKIP_NORMAL_DEV":       "true",
		"CISKIP_NORMAL_EXT":       "false",
		"CISKIP_WASM_DEP_DIRS_OK": "true",
		"CISKIP_PKG_DIRS_OK":      "true",
		"CISKIP_REPO":             testRepo,
		"CISKIP_HEAD_REPO":        testRepo,
		"CISKIP_BASE_REPO":        testRepo,
		"CISKIP_BASE_REF":         "main",
		"CISKIP_PR_NUMBER":        testPRNumber,
		"CISKIP_HEAD_SHA":         testSHA2,
		"CISKIP_RUN_ATTEMPT":      "1",
	}
	for k, v := range envOverrides {
		if v == "\x00UNSET" {
			delete(envMap, k)
		} else {
			envMap[k] = v
		}
	}
	env := make([]string, 0, len(envMap))
	for k, v := range envMap {
		env = append(env, k+"="+v)
	}

	cmd := exec.CommandContext(t.Context(), "bash", "-eo", "pipefail", "-c", script)
	cmd.Dir = root
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("check step script failed: %v\nstdout:\n%s\nstderr:\n%s", err, stdout.String(), stderr.String())
	}

	outputs := readGitHubOutputs(t, ghOutput)

	goCalls := 0
	if data, err := os.ReadFile(goLog); err == nil {
		for l := range strings.SplitSeq(strings.TrimSpace(string(data)), "\n") {
			if l != "" {
				goCalls++
			}
		}
	}
	var goArgs []string
	if data, err := os.ReadFile(goArgsFile); err == nil {
		for l := range strings.SplitSeq(strings.TrimSuffix(string(data), "\n"), "\n") {
			if l != "" {
				goArgs = append(goArgs, l)
			}
		}
	}

	return checkStepRunResult{
		stdout:  stdout.String(),
		stderr:  stderr.String(),
		outputs: outputs,
		goCalls: goCalls,
		goArgs:  goArgs,
		tempDir: runnerTemp,
	}
}

// fakeGoHelper builds a fake `go` executable that logs calls and arguments,
// extracts --result-file, runs extraBody, and exits with exitCode.
func fakeGoHelper(extraBody string, exitCode int) string {
	return "#!/usr/bin/env bash\n" +
		"set -eu\n" +
		"echo called >> \"$FAKE_GO_LOG\"\n" +
		"printf '%s\\n' \"$@\" > \"$FAKE_GO_ARGS\"\n" +
		"result_file=\"\"\n" +
		"for arg in \"$@\"; do\n" +
		"  case \"$arg\" in\n" +
		"    --result-file=*) result_file=\"${arg#--result-file=}\" ;;\n" +
		"  esac\n" +
		"done\n" +
		extraBody + "\n" +
		"exit " + strconv.Itoa(exitCode) + "\n"
}

func assertOutputs(t *testing.T, got map[string]string, wantProduct, wantDev, wantExt string) {
	t.Helper()
	want := map[string]string{
		"has-product-changes":   wantProduct,
		"has-dev-changes":       wantDev,
		"has-extension-changes": wantExt,
	}
	if !maps.Equal(got, want) {
		t.Errorf("GITHUB_OUTPUT = %v, want %v", got, want)
	}
}

func assertTempDirEmpty(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read tempDir: %v", err)
	}
	if len(entries) != 0 {
		t.Errorf("temporary file leaked in RUNNER_TEMP: %v", entries)
	}
}

func TestCIWorkflowCheckStepExecution(t *testing.T) {
	wf := readWorkflow(t)
	checkJob := wf.jobs["check-changes"]
	if checkJob == nil {
		t.Fatal("ci.yml has no check-changes job")
	}
	checkStep := findStepByID(t, checkJob, "check")
	script := checkStep.runBody

	t.Run("both_false_skips_go_invocation", func(t *testing.T) {
		res := runCheckStepScript(
			t,
			script,
			map[string]string{
				"CISKIP_NORMAL_PRODUCT": "false",
				"CISKIP_NORMAL_DEV":     "false",
				"CISKIP_NORMAL_EXT":     "false",
			},
			fakeGoHelper("echo 'go should not be called' >&2", 1),
			"",
		)
		if res.goCalls != 0 {
			t.Errorf("go was called %d times, want 0", res.goCalls)
		}
		assertOutputs(t, res.outputs, "false", "false", "false")
		assertTempDirEmpty(t, res.tempDir)
	})

	// Any one of the three classifications that is not false is enough to
	// evaluate the skip; each of them alone must reach ciskip.
	for _, tc := range []struct {
		name                         string
		product, dev, ext            string
		wantProduct, wantDev, wantEx string
	}{
		{name: "product_only", product: "true", dev: "false", ext: "false", wantProduct: "true", wantDev: "false", wantEx: "false"},
		{name: "dev_only", product: "false", dev: "true", ext: "false", wantProduct: "false", wantDev: "true", wantEx: "false"},
		{name: "extension_only", product: "false", dev: "false", ext: "true", wantProduct: "false", wantDev: "false", wantEx: "true"},
	} {
		t.Run("only_"+tc.name+"_reaches_ciskip", func(t *testing.T) {
			res := runCheckStepScript(
				t,
				script,
				map[string]string{
					"CISKIP_NORMAL_PRODUCT": tc.product,
					"CISKIP_NORMAL_DEV":     tc.dev,
					"CISKIP_NORMAL_EXT":     tc.ext,
				},
				fakeGoHelper(`printf 'skip=false\n' > "$result_file"`, 0),
				"",
			)
			if res.goCalls != 1 {
				t.Errorf("go calls = %d, want 1", res.goCalls)
			}
			assertOutputs(t, res.outputs, tc.wantProduct, tc.wantDev, tc.wantEx)
		})
	}

	t.Run("skip_true_outputs_false_and_passes_stdout", func(t *testing.T) {
		const (
			distinctRepo     = "owner/repo"
			distinctHeadRepo = "fork-owner/fork-repo"
			distinctBaseRepo = "base-owner/base-repo"
		)
		noticeLine := "::notice title=ci-base-sha::" + testSHA1
		diagLine := "ciskip: decision=skip reason=ok parent=444444444444 run=5001 base=111111111111"
		fakeGo := fakeGoHelper(
			"printf '%s\\n' '"+noticeLine+"'\n"+
				"printf '%s\\n' '"+diagLine+"'\n"+
				`printf 'skip=true\n' > "$result_file"`,
			0,
		)
		res := runCheckStepScript(
			t,
			script,
			map[string]string{
				"CISKIP_NORMAL_PRODUCT": "true",
				"CISKIP_NORMAL_DEV":     "true",
				"CISKIP_NORMAL_EXT":     "true",
				"CISKIP_REPO":           distinctRepo,
				"CISKIP_HEAD_REPO":      distinctHeadRepo,
				"CISKIP_BASE_REPO":      distinctBaseRepo,
			},
			fakeGo,
			"",
		)
		if res.goCalls != 1 {
			t.Fatalf("go calls = %d, want 1", res.goCalls)
		}
		assertOutputs(t, res.outputs, "false", "false", "false")
		if !strings.Contains(res.stdout, noticeLine+"\n") {
			t.Errorf("stdout missing notice line %q:\n%s", noticeLine, res.stdout)
		}
		if !strings.Contains(res.stdout, diagLine+"\n") {
			t.Errorf("stdout missing diagnostic line %q:\n%s", diagLine, res.stdout)
		}

		// Verify every distinct env var lands on its own CLI flag.
		wantPrefix := []string{
			"run",
			"./cmd/ciskip",
			"--repo=" + distinctRepo,
			"--head-repo=" + distinctHeadRepo,
			"--base-repo=" + distinctBaseRepo,
			"--base-ref=main",
			"--pr-number=" + testPRNumber,
			"--head-sha=" + testSHA2,
			"--run-attempt=1",
			"--dep-dirs=" + filepath.Join(res.tempDir, "wasm-dep-dirs"),
			"--wasm-dep-dirs-ok=true",
			"--pkg-dirs=" + filepath.Join(res.tempDir, "pkg-dirs"),
			"--deleted-pkg-dirs=" + filepath.Join(res.tempDir, "deleted-pkg-dirs"),
			"--pkg-dirs-ok=true",
		}
		if len(res.goArgs) != len(wantPrefix)+1 {
			t.Fatalf("go args = %v, want %d entries", res.goArgs, len(wantPrefix)+1)
		}
		if !slices.Equal(res.goArgs[:len(wantPrefix)], wantPrefix) {
			t.Errorf("go args prefix = %v, want %v", res.goArgs[:len(wantPrefix)], wantPrefix)
		}
		if !strings.HasPrefix(res.goArgs[len(wantPrefix)], "--result-file="+filepath.Join(res.tempDir, "ciskip-result.")) {
			t.Errorf("unexpected --result-file arg: %q", res.goArgs[len(wantPrefix)])
		}
		assertTempDirEmpty(t, res.tempDir)
	})

	t.Run("skip_false_preserves_or_normalizes_normal_classification", func(t *testing.T) {
		const unset = "\x00UNSET"
		cases := []struct {
			name        string
			productEnv  string
			devEnv      string
			extEnv      string
			wasmOK      string
			pkgOK       string
			wantProduct string
			wantDev     string
			wantExt     string
		}{
			{name: "product_only", productEnv: "true", devEnv: "false", extEnv: "false", wasmOK: "true", pkgOK: "true", wantProduct: "true", wantDev: "false", wantExt: "false"},
			{name: "dev_only", productEnv: "false", devEnv: "true", extEnv: "false", wasmOK: "true", pkgOK: "true", wantProduct: "false", wantDev: "true", wantExt: "false"},
			{name: "code_true_wasm_dep_dirs_failed", productEnv: "true", devEnv: "true", extEnv: "true", wasmOK: "false", pkgOK: "true", wantProduct: "true", wantDev: "true", wantExt: "true"},
			{name: "wasm_dep_dirs_failed_ext_only", productEnv: "false", devEnv: "false", extEnv: "true", wasmOK: "false", pkgOK: "true", wantProduct: "false", wantDev: "false", wantExt: "true"},
			{name: "pkg_dirs_not_ok", productEnv: "false", devEnv: "true", extEnv: "false", wasmOK: "true", pkgOK: "false", wantProduct: "false", wantDev: "true", wantExt: "false"},
			{name: "empty_product_false_dev_ext", productEnv: "", devEnv: "false", extEnv: "false", wasmOK: "true", pkgOK: "true", wantProduct: "true", wantDev: "false", wantExt: "false"},
			{name: "false_product_invalid_ext", productEnv: "false", devEnv: "false", extEnv: "maybe", wasmOK: "true", pkgOK: "true", wantProduct: "false", wantDev: "false", wantExt: "true"},
			{name: "all_unset", productEnv: unset, devEnv: unset, extEnv: unset, wasmOK: "true", pkgOK: unset, wantProduct: "true", wantDev: "true", wantExt: "true"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				diagLine := "ciskip: decision=run reason=code_changed"
				fakeGo := fakeGoHelper(
					"printf '%s\\n' '"+diagLine+"'\n"+
						`printf 'skip=false\n' > "$result_file"`,
					0,
				)
				res := runCheckStepScript(
					t,
					script,
					map[string]string{
						"CISKIP_NORMAL_PRODUCT":   tc.productEnv,
						"CISKIP_NORMAL_DEV":       tc.devEnv,
						"CISKIP_NORMAL_EXT":       tc.extEnv,
						"CISKIP_WASM_DEP_DIRS_OK": tc.wasmOK,
						"CISKIP_PKG_DIRS_OK":      tc.pkgOK,
					},
					fakeGo,
					"",
				)
				if res.goCalls != 1 {
					t.Fatalf("go calls = %d, want 1", res.goCalls)
				}
				assertOutputs(t, res.outputs, tc.wantProduct, tc.wantDev, tc.wantExt)
				wantWasmFlag := "--wasm-dep-dirs-ok=" + tc.wasmOK
				if !slices.Contains(res.goArgs, wantWasmFlag) {
					t.Errorf("go args %v missing %q", res.goArgs, wantWasmFlag)
				}
				wantPkgFlag := "--pkg-dirs-ok=" + tc.pkgOK
				if tc.pkgOK == unset {
					wantPkgFlag = "--pkg-dirs-ok="
				}
				if !slices.Contains(res.goArgs, wantPkgFlag) {
					t.Errorf("go args %v missing %q", res.goArgs, wantPkgFlag)
				}
				if !strings.Contains(res.stdout, diagLine+"\n") {
					t.Errorf("stdout missing diagnostic line:\n%s", res.stdout)
				}
				if strings.Contains(res.stdout, "fallback to normal classification") {
					t.Errorf("unexpected fallback log on clean skip=false:\n%s", res.stdout)
				}
				assertTempDirEmpty(t, res.tempDir)
			})
		}
	})

	t.Run("fallback_preserves_normal_classification", func(t *testing.T) {
		cases := []struct {
			name        string
			codeEnv     string
			extEnv      string
			fakeGo      string
			fakeMktemp  string
			wantGoCalls int
			wantCause   string
			wantStatus  string
			secretText  string
		}{
			{
				name:        "unexpected_empty_result_file",
				codeEnv:     "true",
				extEnv:      "false",
				fakeGo:      fakeGoHelper(`: > "$result_file"`, 0),
				wantGoCalls: 1,
				wantCause:   "unexpected result file",
				wantStatus:  "1",
			},
			{
				name:        "unexpected_missing_newline",
				codeEnv:     "true",
				extEnv:      "false",
				fakeGo:      fakeGoHelper(`printf 'skip=true' > "$result_file"`, 0),
				wantGoCalls: 1,
				wantCause:   "unexpected result file",
				wantStatus:  "1",
			},
			{
				name:        "unexpected_extra_line",
				codeEnv:     "true",
				extEnv:      "false",
				fakeGo:      fakeGoHelper(`printf 'skip=true\nSECRET_VALUE\n' > "$result_file"`, 0),
				wantGoCalls: 1,
				wantCause:   "unexpected result file",
				wantStatus:  "1",
				secretText:  "SECRET_VALUE",
			},
			{
				name:        "unexpected_deleted_result_file",
				codeEnv:     "true",
				extEnv:      "false",
				fakeGo:      fakeGoHelper(`rm -f "$result_file"`, 0),
				wantGoCalls: 1,
				wantCause:   "unexpected result file",
				wantStatus:  "2",
			},
			{
				name: "go_exit_1",
				// Asymmetric normal outputs prove normal classification is preserved rather than reset to true/true.
				codeEnv: "true",
				extEnv:  "false",
				// Write skip=true before exiting non-zero to prove the exit code gates reading the file.
				fakeGo:      fakeGoHelper(`printf 'skip=true\n' > "$result_file"`, 1),
				wantGoCalls: 1,
				wantCause:   "go run failed",
				wantStatus:  "1",
			},
			{
				name:        "go_exit_2",
				codeEnv:     "false",
				extEnv:      "true",
				fakeGo:      fakeGoHelper(`printf 'skip=true\n' > "$result_file"`, 2),
				wantGoCalls: 1,
				wantCause:   "go run failed",
				wantStatus:  "2",
			},
			{
				name:        "mktemp_nonzero_exit",
				codeEnv:     "true",
				extEnv:      "false",
				fakeGo:      fakeGoHelper("echo 'go should not be called' >&2", 1),
				fakeMktemp:  "#!/usr/bin/env bash\nexit " + fakeMktempExit + "\n",
				wantGoCalls: 0,
				wantCause:   "mktemp failed",
				wantStatus:  fakeMktempExit,
			},
			{
				name:        "mktemp_empty_stdout",
				codeEnv:     "true",
				extEnv:      "false",
				fakeGo:      fakeGoHelper("echo 'go should not be called' >&2", 1),
				fakeMktemp:  "#!/usr/bin/env bash\nexit 0\n",
				wantGoCalls: 0,
				wantCause:   "mktemp failed",
				wantStatus:  "0",
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				res := runCheckStepScript(
					t,
					script,
					map[string]string{
						"CISKIP_NORMAL_PRODUCT": tc.codeEnv,
						"CISKIP_NORMAL_DEV":     tc.codeEnv,
						"CISKIP_NORMAL_EXT":     tc.extEnv,
					},
					tc.fakeGo,
					tc.fakeMktemp,
				)
				if res.goCalls != tc.wantGoCalls {
					t.Errorf("go calls = %d, want %d", res.goCalls, tc.wantGoCalls)
				}
				assertOutputs(t, res.outputs, tc.codeEnv, tc.codeEnv, tc.extEnv)
				// Assert the exact fallback cause and numeric status because the log line is the observable contract.
				wantLine := fmt.Sprintf("ciskip: fallback to normal classification (%s, status=%s)\n", tc.wantCause, tc.wantStatus)
				if !strings.Contains(res.stdout, wantLine) {
					t.Errorf("stdout missing fallback line %q:\n%s", wantLine, res.stdout)
				}
				if tc.secretText != "" && (strings.Contains(res.stdout, tc.secretText) || strings.Contains(res.stderr, tc.secretText)) {
					t.Errorf("output leaked unexpected result-file content %q:\nstdout:\n%s\nstderr:\n%s", tc.secretText, res.stdout, res.stderr)
				}
				assertTempDirEmpty(t, res.tempDir)
			})
		}
	})
}

// logicalShellLines strips inline `#` comments from each line of body and
// joins lines ending with a backslash continuation.
func logicalShellLines(body string) []string {
	var out []string
	var cur strings.Builder
	for raw := range strings.Lines(body) {
		line := strings.TrimRight(raw, "\r\n")
		line, _, _ = strings.Cut(line, "#")
		if trimmed, ok := strings.CutSuffix(strings.TrimRight(line, " \t"), `\`); ok {
			cur.WriteString(trimmed)
			cur.WriteByte(' ')
			continue
		}
		cur.WriteString(line)
		if s := strings.TrimSpace(cur.String()); s != "" {
			out = append(out, s)
		}
		cur.Reset()
	}
	if s := strings.TrimSpace(cur.String()); s != "" {
		out = append(out, s)
	}
	return out
}

// TestWorkflowDocGuardRunsMakeTarget verifies that the doc-guard job runs the
// make target for the documentation guards, and that every `go test`
// invocation the job keeps passes -count=1 so restored Go test caches cannot
// be reused.
func TestWorkflowDocGuardRunsMakeTarget(t *testing.T) {
	wf := readWorkflow(t)
	job := wf.jobs["doc-guard"]
	if job == nil {
		t.Fatalf("ci.yml is missing job %q", "doc-guard")
	}

	runsMakeTarget := false
	for _, step := range job.steps {
		if !step.hasRun {
			continue
		}
		for _, line := range logicalShellLines(step.runBody) {
			tokens := strings.Fields(line)
			if slices.Equal(tokens, []string{"make", "doc-guard-ci"}) {
				runsMakeTarget = true
			}
			for i := 0; i+1 < len(tokens); i++ {
				if tokens[i] != "go" || tokens[i+1] != "test" {
					continue
				}
				hasCount1 := false
				for j := i + 2; j < len(tokens); j++ {
					tok := tokens[j]
					if tok == "&&" || tok == "||" || tok == ";" || tok == "|" || tok == "&" {
						break
					}
					arg, hasSemi := strings.CutSuffix(tok, ";")
					if arg == "-count=1" {
						hasCount1 = true
					}
					if hasSemi {
						break
					}
				}
				if !hasCount1 {
					t.Errorf("doc-guard step %q runs `go test` without -count=1: %q", step.name, line)
				}
			}
		}
	}
	if !runsMakeTarget {
		t.Error("doc-guard job does not run `make doc-guard-ci`")
	}
}

// runSteps returns the run bodies of a job's steps, in order, trimmed of
// surrounding space.
func runSteps(job *ciJob) []string {
	var runs []string
	for _, step := range job.steps {
		if step.hasRun {
			runs = append(runs, strings.TrimSpace(step.runBody))
		}
	}
	return runs
}

// TestCIWorkflowGoTestJobs pins what the two Go test jobs run that the other
// workflow tests do not: the development job runs its make target, and the
// product job builds the CLI in a step of its own after the timing check.
// The job conditions are pinned by TestCIWorkflowCheckChangesPin and the
// timing step by internal/transcript's TestCIRunsParseNorace.
func TestCIWorkflowGoTestJobs(t *testing.T) {
	wf := readWorkflow(t)

	dev := wf.jobs["test-dev"]
	if dev == nil {
		t.Fatal("ci.yml has no test-dev job")
	}
	if !slices.Contains(runSteps(dev), "make test-dev-ci") {
		t.Errorf("test-dev runs %q, want a step that runs `make test-dev-ci`", runSteps(dev))
	}

	product := wf.jobs["test-product"]
	if product == nil {
		t.Fatal("ci.yml has no test-product job")
	}
	runs := runSteps(product)
	timing := slices.Index(runs, "make test-parse-norace")
	build := slices.Index(runs, "make build")
	if timing < 0 || build < 0 || build < timing {
		t.Errorf("test-product runs %q, want `make build` as a step of its own after `make test-parse-norace`", runs)
	}
}
