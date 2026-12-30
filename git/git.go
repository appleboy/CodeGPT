package git

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path"
	"strconv"
	"strings"

	"github.com/appleboy/CodeGPT/util"

	"github.com/appleboy/com/file"
)

var excludeFromDiff = []string{
	"package-lock.json",
	"pnpm-lock.yaml",
	// yarn.lock, Cargo.lock, Gemfile.lock, Pipfile.lock, etc.
	"*.lock",
	"go.sum",
}

type Command struct {
	// Generate diffs with <n> lines of context instead of the usual three
	diffUnified int
	excludeList []string
	isAmend     bool
}

// excludeFiles returns a list of files to be excluded from git operations.
// It prepends each file in the excludeList with the exclude and top options.
func (c *Command) excludeFiles() []string {
	var excludedFiles []string
	for _, f := range c.excludeList {
		excludedFiles = append(excludedFiles, ":(exclude,top)"+f)
	}
	return excludedFiles
}

// diff compares the index with the parent of the commit being created.
func (c *Command) diff(ctx context.Context, options ...string) *exec.Cmd {
	args := append([]string{"diff", "--staged"}, options...)
	if c.isAmend {
		// An amended commit keeps HEAD's parent but includes the current index.
		args = append(args, "HEAD^")
	}
	args = append(args, "--")
	args = append(args, c.excludeFiles()...)
	return exec.CommandContext(ctx, "git", args...)
}

// hookPath generates the git command to get the path of the hooks directory.
// This is used to locate where git hooks are stored.
func (c *Command) hookPath(ctx context.Context) *exec.Cmd {
	args := []string{
		"rev-parse",
		"--git-path",
		"hooks",
	}

	return exec.CommandContext(
		ctx,
		"git",
		args...,
	)
}

// gitDir generates the git command to get the path of the git directory.
// This is used to determine the location of the .git directory.
func (c *Command) gitDir(ctx context.Context) *exec.Cmd {
	args := []string{
		"rev-parse",
		"--git-dir",
	}

	return exec.CommandContext(
		ctx,
		"git",
		args...,
	)
}

// checkGitRepository generates the git command to check if the current directory is a git repository.
func (c *Command) checkGitRepository(ctx context.Context) *exec.Cmd {
	return exec.CommandContext(
		ctx,
		"git",
		"rev-parse",
		"--is-inside-work-tree",
	)
}

// commit generates the git command to create a commit with the provided message.
// It includes options to skip pre-commit hooks, sign off the commit, and handle amendments.
func (c *Command) commit(ctx context.Context, val string) *exec.Cmd {
	args := []string{
		"commit",
		"--no-verify",
		"--signoff",
		"--message=" + val,
	}

	if c.isAmend {
		args = append(args, "--amend")
	}

	return exec.CommandContext(
		ctx,
		"git",
		args...,
	)
}

// Commit creates a git commit with the provided message and returns the output or an error.
// It uses the commit method to generate the git command and execute it.
func (c *Command) Commit(ctx context.Context, val string) (string, error) {
	output, err := c.commit(ctx, val).Output()
	if err != nil {
		return "", err
	}

	return string(output), nil
}

// GitDir to show the (by default, absolute) path of the git directory of the working tree.
func (c *Command) GitDir(ctx context.Context) (string, error) {
	output, err := c.gitDir(ctx).Output()
	if err != nil {
		return "", err
	}

	return string(output), nil
}

// CanExecuteGitDiff checks if git diff can be executed in the current directory.
// It returns an error if the current directory is not a git repository or if git diff cannot be executed.
func (c *Command) CanExecuteGitDiff(ctx context.Context) error {
	output, err := c.checkGitRepository(ctx).Output()
	if err != nil {
		return errors.New("not a git repository (or any of the parent directories)")
	}

	if strings.TrimSpace(string(output)) != "true" {
		return errors.New("not inside a git working tree")
	}

	return nil
}

// DiffFiles returns the staged changes for a new or amended commit.
func (c *Command) DiffFiles(ctx context.Context) (string, error) {
	output, err := c.diff(ctx, "--name-only").Output()
	if err != nil {
		return "", err
	}
	if string(output) == "" {
		return "", errors.New("please add your staged changes using git add <files...>")
	}

	output, err = c.diff(
		ctx,
		"--ignore-all-space",
		"--diff-algorithm=minimal",
		"--unified="+strconv.Itoa(c.diffUnified),
	).Output()
	if err != nil {
		return "", err
	}

	return string(output), nil
}

// InstallHook installs the prepare-commit-msg hook if it doesn't already exist.
// It retrieves the hooks directory path, checks if the hook file exists, and writes the hook file with executable permissions.
func (c *Command) InstallHook(ctx context.Context) error {
	hookPath, err := c.hookPath(ctx).Output()
	if err != nil {
		return err
	}

	target := path.Join(strings.TrimSpace(string(hookPath)), HookPrepareCommitMessageTemplate)
	if exists, err := file.IsFile(target); err != nil {
		if !os.IsNotExist(err) {
			return err
		}
	} else if exists {
		return errors.New("hook file prepare-commit-msg exist")
	}

	content, err := util.GetTemplateByBytes(HookPrepareCommitMessageTemplate, nil)
	if err != nil {
		return err
	}

	// Write the hook file with executable permissions (0o755)
	return os.WriteFile(
		target,
		content,
		0o755,
	) //nolint:gosec // hook file needs executable permissions
}

// UninstallHook removes the prepare-commit-msg hook if it exists.
// It retrieves the hooks directory path, checks if the hook file exists, and removes the hook file.
func (c *Command) UninstallHook(ctx context.Context) error {
	hookPath, err := c.hookPath(ctx).Output()
	if err != nil {
		return err
	}

	target := path.Join(strings.TrimSpace(string(hookPath)), HookPrepareCommitMessageTemplate)
	exists, err := file.IsFile(target)
	if err != nil {
		return err
	}
	if !exists {
		return errors.New("hook file prepare-commit-msg is not exist")
	}
	return os.Remove(target)
}

// New creates a new Command object with the provided options.
// It applies each option to the config object and initializes the Command object with the configurations.
func New(opts ...Option) *Command {
	// Instantiate a new config object with default values
	cfg := &config{}

	// Loop through each option passed as argument and apply it to the config object
	for _, o := range opts {
		o.apply(cfg)
	}

	// Instantiate a new Command object with the configurations from the config object
	cmd := &Command{
		diffUnified: cfg.diffUnified,
		// Append the user-defined excludeList to the default excludeFromDiff
		excludeList: append(excludeFromDiff, cfg.excludeList...),
		isAmend:     cfg.isAmend,
	}

	return cmd
}
