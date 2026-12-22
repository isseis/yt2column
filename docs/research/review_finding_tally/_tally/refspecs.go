package main

import (
	"context"
	"fmt"
	"io"
)

// refspecs prints, for each expected PR of the store, the refspec that brings
// the head of its branch into refs/tally/pull/. An unexpected PR gets no line,
// so its commits never enter the repository. It prints nothing when it stops.
func refspecs(ctx context.Context, git gitClient, dir string, w io.Writer) error {
	data, err := loadStore(dir)
	if err != nil {
		return err
	}
	if err := git.checkOrigin(ctx, data.Record.Repo); err != nil {
		return err
	}
	for _, pr := range data.PRs {
		if !pr.expected(data.Record.Owner) {
			continue
		}
		if _, err := fmt.Fprintf(w, "+refs/pull/%d/head:refs/tally/pull/%d\n", pr.Number, pr.Number); err != nil {
			return err
		}
	}
	return nil
}
