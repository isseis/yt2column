package main

import (
	"context"
	"fmt"
	"slices"
	"time"
)

// readThreads returns the findings of an expected PR's review threads, and the
// number of threads that were left out because a comment has an untrusted
// author.
func readThreads(ctx context.Context, git gitClient, owner string, pr prItem, m prMaterial) (findings []Finding, unexpected int, err error) {
	fixes := fixCommits(pr.Number, m.Commits)
	for _, t := range m.Threads {
		if !t.expected(owner) {
			unexpected++
			continue
		}
		source := SourceHuman
		if t.Comments[0].Author.isReviewer() {
			source = SourcePRReview
		}
		handling, err := threadHandling(ctx, git, owner, t, fixes)
		if err != nil {
			return nil, 0, err
		}
		findings = append(findings, Finding{Source: source, Location: t.location(), Handling: handling})
	}
	return findings, unexpected, nil
}

// fixCommits returns the commits in which /fixpr fixed review threads of PR
// number. It gives them one fixed subject.
func fixCommits(number int, commits []commitItem) []commitItem {
	subject := fmt.Sprintf("fix: address PR #%d review comments", number)
	var fixes []commitItem
	for _, c := range commits {
		if firstLine(c.Message) == subject {
			fixes = append(fixes, c)
		}
	}
	return fixes
}

// threadHandling tells how a thread was handled from the owner's replies and
// the fix commits, because a thread does not record it. A reply is any comment
// of the owner after the first comment.
func threadHandling(ctx context.Context, git gitClient, owner string, t threadItem, fixes []commitItem) (Handling, error) {
	if t.Path == "" {
		return HandlingUnknown, nil
	}
	created, replied := t.Comments[0].CreatedAt, time.Time{}
	for _, c := range t.Comments[1:] {
		if c.Author.isOwner(owner) && c.CreatedAt.After(replied) {
			replied = c.CreatedAt
		}
	}
	if replied.IsZero() {
		if t.Resolved {
			return HandlingUnknown, nil
		}
		return HandlingDeferred, nil
	}
	for _, fix := range fixes {
		if fix.CommittedAt.Before(created) || fix.CommittedAt.After(replied) {
			continue
		}
		paths, err := git.changedPaths(ctx, fix.OID)
		if err != nil {
			return "", err
		}
		if slices.Contains(paths, t.Path) {
			return HandlingFixed, nil
		}
	}
	if t.Resolved {
		return HandlingRejected, nil
	}
	return HandlingUnknown, nil
}

// location returns the thread's place: its current lines, or the original ones
// of a thread that no longer has any.
func (t threadItem) location() Location {
	if t.Path == "" {
		return Location{Reason: reasonNoPath}
	}
	start, end := t.StartLine, t.Line
	if end == 0 {
		start, end = t.OriginalStartLine, t.OriginalLine
	}
	if start == 0 {
		start = end
	}
	return Location{Path: t.Path, StartLine: start, EndLine: end}
}
