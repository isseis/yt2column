package chief

import (
	"fmt"

	"github.com/isseis/yt2column/internal/chief/paneinput"
)

// This file holds every fixed text chief staff shows the human, in Japanese
// (the Go Idioms exception of CLAUDE.md), and the symbols drawn with them. No
// other staff file holds a Japanese literal: each asks this one, by a kind.
// The texts are chosen by the declared kind, never by an error's wording.

// staffRowState is the state of one line of the list. The zero value is
// staffRowPending, a step never used, which claims nothing happened.
type staffRowState int

const (
	staffRowPending staffRowState = iota
	staffRowRunning
	staffRowWaitingHuman
	staffRowDone
	staffRowSkipped
	staffRowStopped
	staffRowStateCount // the number of states, not a state
)

// rowStateText is a state's mark and word. A state is shown by both, never by
// color alone.
type rowStateText struct {
	symbol, word string
}

var rowStateTexts = map[staffRowState]rowStateText{
	staffRowPending:      {"-", "未着手"},
	staffRowRunning:      {">", "処理中"},
	staffRowWaitingHuman: {"?", "人の答え待ち"},
	staffRowDone:         {"✓", "済み"},
	staffRowSkipped:      {"~", "飛ばした"},
	staffRowStopped:      {"!", "止まった"},
}

// staffRowStateText returns the mark and word of s; a state outside the list
// reads as stopped, never as done.
func staffRowStateText(s staffRowState) rowStateText {
	if t, ok := rowStateTexts[s]; ok {
		return t
	}
	return rowStateTexts[staffRowStopped]
}

// staffPhase is what the running step waits for. The zero value is
// staffPhaseNone, which shows nothing.
type staffPhase int

const (
	staffPhaseNone staffPhase = iota
	staffPhaseBeforeSend
	staffPhaseSending
	staffPhaseAwaitEnd
	staffPhaseDeciding
	staffPhaseCount // the number of phases, not a phase
)

var staffPhaseTexts = map[staffPhase]string{
	staffPhaseBeforeSend: "送る前の待ち",
	staffPhaseSending:    "依頼を送信中",
	staffPhaseAwaitEnd:   "依頼の終わりの待ち",
	staffPhaseDeciding:   "次の手順を確認中",
}

// staffPhaseText returns the words of p, nothing for no phase.
func staffPhaseText(p staffPhase) string { return staffPhaseTexts[p] }

// The names and contents of the steps, and of the two checks around them.
const (
	staffStepFixprName        = "/fixpr"
	staffStepFixprContent     = "未解決のレビューのスレッドを直す"
	staffStepRunprName        = "/runpr"
	staffStepRunprContent     = "CI を待ってマージまで進める"
	staffStepRunprGateName    = "Claude Code の /runpr"
	staffStepRunprGateContent = "マージ前の確認をしてマージまで進める"
	staffBeforeCheckName      = "始める前の確認"
	staffBeforeCheckContent   = "PR と worktree が条件を満たすことを確かめる"
	staffAfterCheckName       = "終わりの確認"
	staffAfterCheckContent    = "残った作業を確かめて記録を扱う"
)

// relayBlockKind is why a question is not relayed. The zero value is
// relayBlockUnreadable: a screen that was not read is never relayed.
type relayBlockKind int

const (
	relayBlockUnreadable relayBlockKind = iota
	relayBlockPermissionPrompt
	relayBlockMultiSelect
	relayBlockTabbed
	relayBlockUnhandledAgent
	relayBlockOutsideRoot
	relayBlockKindCount // the number of kinds, not a kind
)

var relayBlockTexts = map[relayBlockKind]string{
	relayBlockUnreadable:       "問いの画面を読めません",
	relayBlockPermissionPrompt: "権限の確認は中継しません",
	relayBlockMultiSelect:      "複数を選ぶ問いは中継しません",
	relayBlockTabbed:           "タブのある問いは中継しません",
	relayBlockUnhandledAgent:   "この種類のエージェントの問いは扱いません",
	relayBlockOutsideRoot:      "pane が worktree の root で動いていないため、画面を読みません",
}

// relayBlockText returns why a question of kind k is not relayed.
func relayBlockText(k relayBlockKind) string {
	if t, ok := relayBlockTexts[k]; ok {
		return t
	}
	return relayBlockTexts[relayBlockUnreadable]
}

// staffNotice tells the human why the question is shown again. The zero value
// says nothing.
type staffNotice int

const (
	staffNoticeNone staffNotice = iota
	staffNoticeQuestionChanged
	staffNoticeLockBusy
	staffNoticeNotSent
	staffNoticeCount // the number of notices, not a notice
)

var staffNoticeTexts = map[staffNotice]string{
	staffNoticeQuestionChanged: "問いが変わったので、何も送らず、今の問いを示し直しました",
	staffNoticeLockBusy:        "worktree の排他を取れなかったので、何も送りませんでした。もう一度答えてください",
	staffNoticeNotSent:         "答えは送りませんでした。画面を読み直しました。もう一度答えてください",
}

// staffNoticeText returns the words of n, nothing for no notice.
func staffNoticeText(n staffNotice) string { return staffNoticeTexts[n] }

// staffCIState is the CI state of the PR as the screen shows it. The zero
// value is staffCIUnknown, a state that was not read.
type staffCIState int

const (
	staffCIUnknown staffCIState = iota
	staffCIPassed
	staffCIFailed
	staffCIRunning
	staffCINoChecks
	staffCIStateCount // the number of states, not a state
)

var staffCIStateTexts = map[staffCIState]string{
	staffCIUnknown:  staffTextUnknown,
	staffCIPassed:   "成功",
	staffCIFailed:   "失敗",
	staffCIRunning:  "実行中",
	staffCINoChecks: "チェックなし",
}

// staffCIStateText returns the words of s; a state outside the list reads as
// unknown.
func staffCIStateText(s staffCIState) string {
	if t, ok := staffCIStateTexts[s]; ok {
		return t
	}
	return staffTextUnknown
}

var staffPRStateTexts = map[PRState]string{
	PRStateOpen:   "開いている",
	PRStateMerged: "マージ済み",
	PRStateClosed: "閉じられた",
}

// staffPRStateText returns the words of s; PRStateUnknown, and a value
// outside the list, read as unknown.
func staffPRStateText(s PRState) string {
	if t, ok := staffPRStateTexts[s]; ok {
		return t
	}
	return staffTextUnknown
}

// stopText is what happened and what the human does next.
type stopText struct {
	reason, remedy string
}

// staffTextCheckPaneRelease is the remedy of the stops that leave the
// outcome of a send to be checked.
const staffTextCheckPaneRelease = "ワーカーの pane を確かめてください。記録が残っていれば chief staff release で解いてから、chief staff runpr をもう一度実行してください"

var stopTexts = map[StaffStopReason]stopText{
	StaffStopUnreadable:    {"読めない値がありました（記録、Herdr、PR、定義のいずれか）", "詳細の示すものを確かめてから、chief staff runpr をもう一度実行してください"},
	StaffStopRunprNoMerge:  {"/runpr がマージせずに終わりました", "ワーカーの pane の報告を読んで、次にすることを決めてください"},
	StaffStopNoClass:       {"PR の /fixpr の区分が決まりません", "次のコマンドをワーカーの pane で決めて実行してください"},
	StaffStopDefinition:    {"/fixpr か /runpr の定義、または設定が、起動のときか origin/main と違います。worktree に未コミットの変更や追跡していないファイル、index の印がある場合も含みます", "違いを確かめてから、chief staff runpr をもう一度実行してください"},
	StaffStopNoPane:        {"次の手順を送るワーカーの pane（Claude Code か OpenCode）が、この workspace にちょうど 1 つではありません", "種類ごとにワーカーの pane をちょうど 1 つにしてから、chief staff runpr をもう一度実行してください"},
	StaffStopRoutingTable:  {"_context.md の送り先の表を読めません", "まず main でこの表を直してください"},
	StaffStopModelOrEffort: {"ワーカーのモデルか effort が送り先の表と違うか、切り替えを確かめられません", "OpenCode の pane はその pane で切り替えてください（表が {version} を持つときは、数字だけの版ならどれでも一致します）。記録が残っていれば chief staff release で解いてから、もう一度実行してください"},
	StaffStopHumanInput:    {"最後のコマンドの後に、人がワーカーのセッションに入力しました", "その会話を確かめてください。記録が残っていれば chief staff release で解いてから、もう一度実行してください"},
	StaffStopUnknownSend:   {"入力がワーカーに届いたかどうかが分かりません", staffTextCheckPaneRelease},
	StaffStopThreadsLeft:   {"/fixpr の後もレビューのスレッドが残っています", "スレッドは人の判断が必要です。ワーカーの pane で /runpr を実行してください"},
	StaffStopFixprCap:      {"/fixpr を上限の回数まで実行しました", "ワーカーの pane で次にすることを決めてください"},
	StaffStopInputLeft:     {"ワーカーの入力欄に、送っていない文が残っています", "入力欄を消してから、chief staff runpr をもう一度実行してください"},
	StaffStopNotStarted:    {"送ったコマンドが始まりませんでした", staffTextCheckPaneRelease},
	StaffStopTimeout:       {"待ちの上限を超えました", staffTextCheckPaneRelease},
	StaffStopConflict:      {"PR にマージの競合があります", "/mergemain で競合を解いてから、chief staff runpr をもう一度実行してください"},
	StaffStopDrift:         {"ブランチ、HEAD、ベースが起動の条件から外れたか、記録が別の実行を指しています", "worktree を確かめてから、chief staff runpr をもう一度実行してください"},
}

// staffStopText returns the words of r; a reason outside the list reads as
// unreadable.
func staffStopText(r StaffStopReason) stopText {
	if t, ok := stopTexts[r]; ok {
		return t
	}
	return stopTexts[StaffStopUnreadable]
}

// The start conditions' meanings, by condition number (0 for a check outside
// the numbered ones).
var staffConditionTexts = map[int]string{
	staffCondOther:          "番号のない確かめ（git の取得、送り先の表、PR や定義の読み取りなど）",
	staffCondPROpen:         "PR が開いている",
	staffCondBaseMain:       "PR のベースが main である",
	staffCondSameRepository: "PR がこのリポジトリのブランチから出ている",
	staffCondBranch:         "worktree のブランチが PR の head のブランチである",
	staffCondHead:           "worktree の HEAD が PR の head のコミットである",
	staffCondWorkTree:       "worktree に未コミットの変更と skip-worktree などの印がない",
	staffCondNoActive:       "staff のワークフローが動いていない",
	staffCondNoUnfinished:   "終わりの記録のない依頼が残っていない",
	staffCondNoChiefSend:    "chief の送信に実行中、停止、終わりのないものがなく、worktree の排他が空いている",
}

// staffConditionText returns the meaning of the start condition n.
func staffConditionText(n int) string {
	if t, ok := staffConditionTexts[n]; ok {
		return t
	}
	return staffConditionTexts[staffCondOther]
}

// staffRemedy is the kind of remedy the stop reason alone does not decide.
// The zero value is the stop reason's own remedy.
type staffRemedy int

const (
	staffRemedyOfStop staffRemedy = iota
	// staffRemedyHarnessMapping is an unreadable stop whose cause is the
	// harness model mapping table.
	staffRemedyHarnessMapping
	// staffRemedyMergeGatePane is a no-pane stop of the step that sends
	// Claude Code's /runpr, which the human may run by hand instead.
	staffRemedyMergeGatePane
	staffRemedyCount // the number of remedies, not a remedy
)

var staffRemedyTexts = map[staffRemedy]string{
	staffRemedyHarnessMapping: "まず main で _context.md の「Harness model mapping」の表を直してください",
	staffRemedyMergeGatePane:  "Claude Code のワーカーの pane をちょうど 1 つにして chief staff runpr をもう一度実行するか、Claude Code の pane で /runpr %d を自分で実行してください",
}

// staffRemedyText returns what the human does for a stop of r with remedy m,
// for the PR numbered pr.
func staffRemedyText(r StaffStopReason, m staffRemedy, pr int) string {
	t, ok := staffRemedyTexts[m]
	switch {
	case m == staffRemedyOfStop || !ok:
		return staffStopText(r).remedy
	case m == staffRemedyMergeGatePane:
		return fmt.Sprintf(t, pr)
	default:
		return t
	}
}

// staffRefusalKind is why the tool refused without changing anything. The
// zero value is staffRefusalUnverified, a check that could not be made.
type staffRefusalKind int

const (
	staffRefusalUnverified staffRefusalKind = iota
	staffRefusalTerminal
	staffRefusalCaller
	staffRefusalAgentPane
	staffRefusalNotForeground
	staffRefusalWorkspaceCount
	staffRefusalStartConditions
	staffRefusalOldRecords
	staffRefusalStillRunning
	staffRefusalAgentsBusy
	staffRefusalWorkspaceBusy
	staffRefusalNothingToRelease
	staffRefusalKindCount // the number of kinds, not a kind
)

var staffRefusalTexts = map[staffRefusalKind]string{
	staffRefusalUnverified:       "必要な値を読めず、確かめられませんでした。詳細を確かめてから、もう一度実行してください",
	staffRefusalTerminal:         "標準入力と標準出力が端末ではありません。シェルの pane で直接実行してください",
	staffRefusalCaller:           "この worktree の workspace にある pane のシェルから呼ばれていません。その workspace の、エージェントのいない pane のシェルで、直接実行してください",
	staffRefusalAgentPane:        "この pane ではエージェントが動いています。エージェントのいない pane のシェルで、直接実行してください",
	staffRefusalWorkspaceCount:   "この worktree を開いている workspace が 1 つに決まりません。worktree の root で動く pane を 1 つの workspace だけに置いてから、もう一度実行してください",
	staffRefusalNotForeground:    "chief が pane の前面で直接動いていません。スクリプトやほかのプログラムを通さず、背面にも回さずに、pane のシェルで直接実行してください",
	staffRefusalStartConditions:  "起動の条件を満たしていないので、何も送っていません",
	staffRefusalOldRecords:       "古い版の staff が残した記録があります。ワーカーの pane の会話が終わっていることを確かめてから、下のファイルを消してください",
	staffRefusalStillRunning:     "この workspace で staff がまだ動いています。Ctrl-Z で止まったままのジョブがないか確かめてください",
	staffRefusalAgentsBusy:       "入力を待っていないエージェントがあります。下の pane が入力を待つ状態に戻ってから、もう一度実行してください",
	staffRefusalWorkspaceBusy:    "chief の送信などが worktree の排他を持っています。少し待ってから、もう一度実行してください",
	staffRefusalNothingToRelease: "解くものがありません",
}

// staffRefusalText returns the words of k.
func staffRefusalText(k staffRefusalKind) string {
	if t, ok := staffRefusalTexts[k]; ok {
		return t
	}
	return staffRefusalTexts[staffRefusalUnverified]
}

// staffRefusalOfCaller is the refusal that shows why the check of the caller
// refused. Contract: a reason without words of its own is a check that could
// not be made.
func staffRefusalOfCaller(r AncestryRefusal) staffRefusalKind {
	switch r {
	case AncestryNotAncestor:
		return staffRefusalCaller
	case AncestryAgentPane:
		return staffRefusalAgentPane
	case AncestryNotForeground:
		return staffRefusalNotForeground
	case AncestryWorkspaceCount:
		return staffRefusalWorkspaceCount
	default:
		return staffRefusalUnverified
	}
}

// The words of the list, the question, and the last output.
const (
	staffTextHeader         = "staff  PR #%d  runpr のワークフロー"
	staffTextElapsed        = "経過 "
	staffTextRounds         = "%d 回目"
	staffTextRoundsLimit    = "%d 回目 / 上限 %d"
	staffTextAgentModel     = "（%s・%s）"
	staffTextDestination    = "送り先: %s・%s"
	staffTextPhase          = "待ち: "
	staffTextSkippedRows    = "（ほか %d 行は省いています）"
	staffTextClaudeCode     = "Claude Code"
	staffTextOpenCode       = "OpenCode"
	staffTextUnknownAgent   = "不明のエージェント"
	staffTextAboveHeading   = "ワーカーの画面の写し（信頼できない文。staff の表示ではありません。これより前の文は示していません）"
	staffTextAboveEmpty     = "問いの上に見えている文はありません（これより前の文は示していません）"
	staffTextAboveMissing   = "問いの上の文は読めませんでした（これより前の文は示していません）"
	staffTextAboveOmitted   = "（前の文と %d 行は未表示）"
	staffTextQuestionFrom   = "問い: pane %s の %s"
	staffTextRemaining      = "ほかに問いで止まっているワーカー: %d"
	staffTextNumberRule     = "打つ番号は、示した選択肢の番号です。上の文がスレッドの番号などで答えるよう案内していても、それは自由に書く答えなので、ワーカーの pane で打ってください"
	staffTextFreeAnswer     = "自由に書いて答えたいときは、pane %s で答えられます"
	staffTextAnswerThere    = "pane %s で答えてください（理由: %s）"
	staffTextPrompt         = "番号を打って Enter: "
	staffTextChosenLead     = "→ %d. "
	staffTextSendHint       = "Enter で送ります"
	staffTextNotRelayable   = "（上の選択肢はここでは選べません。ワーカーの pane で答えてください）"
	staffTextNotOption      = "示した選択肢の番号を 1 つだけ打ってください（Backspace で消せます）"
	staffTextSending        = "答えを送っています"
	staffTextTooSmall       = "画面が小さく、問いと選択肢を全部示せないので、答えを受け付けていません。pane を広げるか、pane %s で答えてください"
	staffTextSizeUnreadable = "画面の大きさを読めないので、答えを受け付けていません。pane %s で答えてください"
	staffTextUnknown        = "不明"
	staffTextStatusPR       = "PR の状態: "
	staffTextStatusThreads  = "未解決のスレッド: "
	staffTextStatusCI       = "CI: "
	staffTextMarkAbove      = "│ "
	staffTextMarkQuestion   = "┃ "
	staffTextEllipsis       = "…"

	staffTextEndEnded      = "PR #%d がマージされたか閉じられたので、ワークフローは終わりました"
	staffTextEndMerged     = "PR #%d はマージされました。ワークフローは終わりました"
	staffTextEndClosed     = "PR #%d はマージされずに閉じられました。ワークフローは終わりました"
	staffTextEndReleased   = "解く操作を終えました。終わりの記録のない依頼は、人が解いたとして閉じています"
	staffTextEndRefused    = "拒みました。何も変えていません"
	staffTextEndStopped    = "ワークフローは止まりました"
	staffTextEndFailure    = "ツールが失敗しました"
	staffTextStopReason    = "理由: "
	staffTextStopRemedy    = "対処: "
	staffTextDetail        = "詳細: "
	staffTextCondition     = "条件 %d: %s（%s）"
	staffTextUnchecked     = "前の条件が成り立たないため確かめていない条件: "
	staffTextUncheckedItem = "%d（%s）"
	staffTextSeparator     = "、"
	staffTextFile          = "ファイル: "
	staffTextBusyPane      = "入力を待っていない pane: "
	staffTextWorkPanes     = "作業が残っている pane: "
	staffTextRecordKept    = "staff 稼働中の記録を残しました。ワーカーの pane が入力を待つ状態に戻ってから、chief staff release で解いてください"
	staffTextRecordNone    = "記録は何も変えていません"
	staffTextRecordDone    = "staff 稼働中を解きました"
)

// staffEndedText is the format of the line of a run that ended with the PR in
// state s; a state not read says only that it was merged or closed.
func staffEndedText(s PRState) string {
	switch s {
	case PRStateMerged:
		return staffTextEndMerged
	case PRStateClosed:
		return staffTextEndClosed
	default:
		return staffTextEndEnded
	}
}

// staffAgentText names an agent kind for the human.
func staffAgentText(k paneinput.AgentKind) string {
	switch k {
	case paneinput.AgentClaudeCode:
		return staffTextClaudeCode
	case paneinput.AgentOpenCode:
		return staffTextOpenCode
	default:
		return staffTextUnknownAgent
	}
}
