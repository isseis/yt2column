package main

// moves maps, for each PR of the task that moves tests, a top-level test
// function of the merge-base ("<dir> <name>") to the directory it moves to
// (plan section 7, step 3-2, table A.1). A function not listed stays in its directory.
var moves = map[string]map[string]string{
	"3": prefixed("cmd/yt2column", "internal/devguard",
		// Whole files.
		"TestADRRecords", "TestCheckADRNumbersOrder", "TestCheckADRRecords", // adr_test.go
		"TestMalformedTaskEntries", "TestTaskDirectoryForms", // tasks_test.go
		"TestSettingsAllowsOnlyVettedCommands", "TestAllowsUnvetted", // settings_test.go
		"TestSkillFrontMatter", "TestSkillsMatchCommands", // skills_docs_test.go
		"TestDocGuardCommandsUseMakeTarget",                                       // doc_guard_docs_test.go
		"TestFixprDocContract", "TestRunprDocContract", "TestFixprguardCallSites", // fixpr_docs_test.go
		"TestFixprPhase6CountFilter", "TestFixprBuildChecksMatchTool", "TestContextAndCommandsAgree",
		"TestContextReviewerRowsMalformed", "TestRemovedCommandLiterals", "TestLocalReviewGuard",
		"TestHarnessAntigravityPhase6Redirect",
		"TestMentionsOnlyInAllowedRows", "TestPostingPathsCheckMention", "TestPostingCommandsInventory", // review_mention_docs_test.go
		"TestIsPost", "TestPostingCommandsMatched", "TestCodeRabbitConfigStopsReview", "TestAgentsCodeReviewRules",
		"TestGitIsNotXcrunStub", "TestGitExecPathExists", // git_env_test.go
		"TestMakeDeadcodeVerdict", "TestMakeDeadcodeScope", // deadcode_test.go
		"TestWithoutGitExecPath", // precommit_path_test.go
		// Parts of files.
		"TestInstructionDocsIncludeSkills", "TestInstructionDocPaths", // docpaths_test.go
		"TestPreCommitGoTestMatchesMakeTest", "TestMakeDocGuardTargets", "TestMakeDocGuardOutput", // makefile_test.go
		"TestCoverageCompareRecipes", "TestCoverageCompareRecipeForwardsSignal", "TestCoverageCompareDocumented",
		"TestReviewRecordsCallSite", "TestRecordLinePrefixesDistinct", "TestRecordCommitsCheckMention", // review_records_test.go
		"TestDecideToolCallForm",
		"TestHighReviewDecisionCallSite",         // high_review_decision_test.go
		"TestADRCorrectionCandidatesCallSite",    // adr_candidates_docs_test.go
		"TestDecideHasNoProtocolOrInstallTarget", // decide_launcher_test.go
	),
	"4": prefixed("cmd/yt2column", "internal/devscripts",
		"TestReviewRecordsCoverage", "TestReviewRecordsUnreviewed", "TestReviewRecordsMode", // review_records_test.go
		"TestReviewRecordsCrossCheck", "TestReviewRecordsFableAlias", "TestReviewRecordsReviewRange",
		"TestCrossCheckKindTable",
		"TestHighReviewDecision",                                                    // high_review_decision_test.go
		"TestADRCorrectionCandidates",                                               // adr_candidates_docs_test.go
		"TestCrossCheckStateCheckBlock",                                             // cross_check_state_docs_test.go
		"TestFixtureSnapshotsMatchRebuilt", "TestGitFixtureDisablesAutoMaintenance", // fixture_snapshot_test.go
		"TestDecideLauncherRealDecide", "TestDecideLauncherOfflineAndStdlibOnly", // decide_launcher_test.go
		"TestDecideLauncherTreeIsolation", "TestDecideLauncherNoWorktreeOrPathWrite",
		"TestDecideLauncherEnvAndCacheIsolation", "TestDecideLauncherExitCodes", "TestDecideLauncherBash32",
	),
	"6": {},
}

// renames maps a helper name a moved function's body used at the merge-base to
// the name it uses after the move (plan section 7, step 3-2, table A.4).
var renames = map[string]string{
	"codeTexts":              "doctestutil.CodeTexts",
	"firstCodeSpan":          "doctestutil.FirstCodeSpan",
	"markdownLinkTargets":    "doctestutil.MarkdownLinkTargets",
	"checkLinkCount":         "doctestutil.CheckLinkCount",
	"tableRowsWithFirstCell": "doctestutil.TableRowsWithFirstCell",
	"docPathRefs":            "doctestutil.DocPathRefs",
	"docRef":                 "doctestutil.DocRef",
	"requireSection":         "doctestutil.RequireSection",
	"procedureStep":          "doctestutil.ProcedureStep",
	"firstGoTestArguments":   "doctestutil.FirstGoTestArguments",
	"makeDryRun":             "doctestutil.MakeDryRun",
}

// fieldRenames maps, for each moved function that reads the fields of a moved
// helper type (docRef), a field name to its name after the move. It applies
// only to a selector's name and a composite literal's key in that function,
// never to a plain identifier such as a local variable.
var fieldRenames = map[string]map[string]string{
	"TestInstructionDocPaths": {"path": "Path", "relative": "Relative"},
}

// rootArgument names the calls that take the repository root as a new second
// argument after the move, with the name of the value passed.
var rootArgument = map[string]string{
	"makeDryRun": "repositoryRoot",
}

// relativePaths maps a string literal holding a relative path a moved
// function reads at the merge-base to the literal it holds after the move.
// The new packages sit at the same depth as cmd/yt2column, so none changes.
var relativePaths = map[string]string{}

func prefixed(from, to string, names ...string) map[string]string {
	m := make(map[string]string, len(names))
	for _, n := range names {
		m[from+" "+n] = to
	}
	return m
}
