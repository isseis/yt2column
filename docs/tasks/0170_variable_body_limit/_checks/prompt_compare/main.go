// Command prompt_compare checks that the generation prompts for the first
// length tier did not change: it expands the templates of a base commit and
// the current default templates with the same material, through the public
// writer, and compares the results byte for byte.
//
// Run from the repository root: go run ./docs/tasks/0170_variable_body_limit/_checks/prompt_compare <base-commit>
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/isseis/yt2column/internal/llm"
	"github.com/isseis/yt2column/internal/transcript"
	"github.com/isseis/yt2column/internal/writer"
	"github.com/isseis/yt2column/prompts"
)

// recorder keeps the request of the generation call.
type recorder struct{ req llm.GenerateRequest }

func (r *recorder) Generate(_ context.Context, req llm.GenerateRequest) (llm.GenerateResponse, error) {
	r.req = req
	return llm.GenerateResponse{Text: "# title\nbody\n", Model: "recorder"}, nil
}

func prompt(opts writer.Options, t transcript.Transcript) (llm.GenerateRequest, error) {
	r := &recorder{}
	w, err := writer.New(r, opts)
	if err != nil {
		return llm.GenerateRequest{}, err
	}
	if _, err := w.Write(context.Background(), t); err != nil {
		return llm.GenerateRequest{}, err
	}
	return r.req, nil
}

func run(base, dir string) error {
	var opts writer.Options
	for _, tmpl := range []struct {
		name    string
		current string
		path    *string
	}{
		{"system.tmpl", prompts.System(), &opts.SystemTemplatePath},
		{"user.tmpl", prompts.User(), &opts.UserTemplatePath},
	} {
		old, err := exec.Command("git", "show", base+":prompts/"+tmpl.name).Output()
		if err != nil {
			return fmt.Errorf("read %s of %s: %w", tmpl.name, base, err)
		}
		if string(old) == tmpl.current {
			return fmt.Errorf("FAIL templates_differ: %s is the same as at %s", tmpl.name, base)
		}
		*tmpl.path = filepath.Join(dir, tmpl.name)
		if err := os.WriteFile(*tmpl.path, old, 0o600); err != nil {
			return err
		}
	}

	const videoID = "dQw4w9WgXcQ"
	url, ok := transcript.NormalizedVideoURL(videoID)
	if !ok {
		return errors.New("video ID rejected")
	}
	full := transcript.Transcript{
		VideoID: videoID, VideoURL: url,
		Title: "title", ChannelName: "channel", Description: "description",
		Segments: []transcript.Segment{{Text: "first segment"}, {Text: "second {{.Title}} segment"}},
	}
	bare := full
	bare.ChannelName, bare.Description = "", ""
	// The largest transcript of the first tier.
	long := full
	long.Segments = []transcript.Segment{{Text: strings.Repeat("a", 14000)}}

	var failed []string
	for name, material := range map[string]transcript.Transcript{"full": full, "no channel or description": bare, "14000 characters": long} {
		before, err := prompt(opts, material)
		if err != nil {
			return fmt.Errorf("%s, base templates: %w", name, err)
		}
		after, err := prompt(writer.Options{}, material)
		if err != nil {
			return fmt.Errorf("%s, default templates: %w", name, err)
		}
		if before.SystemPrompt != after.SystemPrompt {
			failed = append(failed, "FAIL system_prompt_equal: "+name)
		}
		if before.UserPrompt != after.UserPrompt {
			failed = append(failed, "FAIL user_prompt_equal: "+name)
		}
		fmt.Printf("%s: system %d bytes, user %d bytes\n", name, len(after.SystemPrompt), len(after.UserPrompt))
	}
	if len(failed) > 0 {
		return errors.New(strings.Join(failed, "\n"))
	}
	return nil
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: prompt_compare <base-commit>")
		os.Exit(2)
	}
	dir, err := os.MkdirTemp("", "prompt_compare")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	err = run(os.Args[1], dir)
	if rmErr := os.RemoveAll(dir); rmErr != nil {
		err = errors.Join(err, rmErr)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("PASS: the prompts match")
}
