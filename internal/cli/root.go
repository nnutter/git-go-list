package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"text/template"

	"github.com/spf13/cobra"

	"github.com/nnutter/git-go-list/internal/gomod"
	"github.com/nnutter/git-go-list/internal/packages"
)

type rootOptions struct {
	changeDir string
	staged    bool
	cached    bool
	revRange  string
	format    string
	asJSON    bool
	relative  bool
	showDirs  bool
	zero      bool
	tolerate  bool
	allFiles  bool
}

func (opts *rootOptions) alternateOutput() bool {
	return opts.asJSON || opts.pathOutput()
}

func (opts *rootOptions) lineFormatter() (func(gomod.Package) (string, error), error) {
	switch {
	case opts.format != "":
		return templateFormatter(opts.format)
	case opts.relative:
		return func(pkg gomod.Package) (string, error) { return pkg.Rel, nil }, nil
	case opts.showDirs:
		return func(pkg gomod.Package) (string, error) { return pkg.Dir, nil }, nil
	default:
		return func(pkg gomod.Package) (string, error) { return pkg.ImportPath, nil }, nil
	}
}

func (opts *rootOptions) pathOutput() bool {
	if opts.relative {
		return true
	}

	return opts.showDirs
}

func (opts *rootOptions) run(cmd *cobra.Command, args []string) error {
	if err := opts.validate(); err != nil {
		return err
	}

	rng, pathspecs := packages.SplitArgs(opts.changeDir, opts.revRange, args)
	pkgs, err := packages.Collect(packages.Options{
		Dir:        opts.changeDir,
		StagedOnly: opts.stagedOnly(),
		RevRange:   rng,
		AllFiles:   opts.allFiles,
		Pathspecs:  pathspecs,
	})
	if err != nil {
		if opts.tolerate {
			fmt.Fprintf(os.Stderr, "git-go-list: %v\n", err)

			return nil
		}

		return err
	}

	return opts.writePackages(cmd.OutOrStdout(), pkgs)
}

func (opts *rootOptions) stagedOnly() bool {
	if opts.staged {
		return true
	}

	return opts.cached
}

func (opts *rootOptions) validate() error {
	if opts.revRange != "" && opts.stagedOnly() {
		return fmt.Errorf("--staged and --range are mutually exclusive")
	}

	if opts.format != "" && opts.alternateOutput() {
		return fmt.Errorf("--format cannot be combined with --json, --relative, or --dirs")
	}

	if opts.asJSON {
		if opts.pathOutput() {
			return fmt.Errorf("--json cannot be combined with --relative or --dirs")
		}

		if opts.zero {
			return fmt.Errorf("--zero cannot be combined with --json")
		}
	}

	if opts.relative {
		if opts.showDirs {
			return fmt.Errorf("--relative and --dirs are mutually exclusive")
		}
	}

	return nil
}

func (opts *rootOptions) writePackages(out io.Writer, pkgs []gomod.Package) error {
	if opts.asJSON {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")

		return enc.Encode(pkgs)
	}

	format, err := opts.lineFormatter()
	if err != nil {
		return err
	}

	delim := "\n"
	if opts.zero {
		delim = "\x00"
	}

	// Format every line before writing, so template errors never leave partial output.
	lines := make([]string, 0, len(pkgs))
	for _, pkg := range pkgs {
		line, err := format(pkg)
		if err != nil {
			return err
		}

		lines = append(lines, line)
	}

	for _, line := range lines {
		if _, err := fmt.Fprint(out, line+delim); err != nil {
			return err
		}
	}

	return nil
}

// NewRoot builds the git-go-list command.
func NewRoot() *cobra.Command {
	var opts rootOptions

	cmd := new(cobra.Command{
		Use:   "git-go-list [flags] [range] [-- pathspec...]",
		Short: "List changed Go packages in the current module",
		Long: `List Go packages with changed files, mimicking 'go list'.

By default it diffs HEAD against the working tree (staged, unstaged,
and untracked files) using go-git, without shelling out to git.
Use --staged for HEAD vs index only, or --range for commit ranges.

The range can also be given positionally, git-diff style: the first
argument is treated as a range when it contains '..' or resolves as
a revision, unless it exists on disk. Pass --range to override.

Examples:
  git-go-list
  git-go-list --staged
  git-go-list --range 'main...HEAD'
  git-go-list main...HEAD -- pkg/internal
  go test $(git-go-list)
  git-go-list -0 | xargs -0 go test`,
		Args:          cobra.ArbitraryArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE:          opts.run,
	})

	cmd.Flags().StringVarP(&opts.changeDir, "directory", "C", ".", "Run as if in directory")
	cmd.Flags().BoolVar(&opts.staged, "staged", false, "List staged changes only (HEAD vs index)")
	cmd.Flags().BoolVar(&opts.cached, "cached", false, "Alias for --staged (like git diff --cached)")
	cmd.Flags().StringVar(&opts.revRange, "range", "", "Commit range: <a>..<b>, <a>...<b>, or <rev> (= <rev>..HEAD)")
	cmd.Flags().StringVarP(&opts.format, "format", "f", "", "Go template per package (fields: ImportPath Dir Rel Module)")
	cmd.Flags().BoolVar(&opts.asJSON, "json", false, "Output JSON array of packages")
	cmd.Flags().BoolVar(&opts.relative, "relative", false, "Print module-relative paths instead of import paths")
	cmd.Flags().BoolVar(&opts.showDirs, "dirs", false, "Print absolute package directories instead of import paths")
	cmd.Flags().BoolVarP(&opts.zero, "zero", "0", false, "Use NUL delimiters instead of newlines")
	cmd.Flags().BoolVarP(&opts.tolerate, "tolerate-errors", "e", false, "Warn instead of failing on errors (like go list -e)")
	cmd.Flags().BoolVar(&opts.allFiles, "all-files", false, "Count non-Go files in Go package dirs as changes")

	return cmd
}

func templateFormatter(format string) (func(gomod.Package) (string, error), error) {
	tmpl, err := template.New("format").Parse(format)
	if err != nil {
		return nil, fmt.Errorf("parse --format: %w", err)
	}

	return func(pkg gomod.Package) (string, error) {
		var sb strings.Builder
		if err := tmpl.Execute(&sb, pkg); err != nil {
			return "", fmt.Errorf("execute --format: %w", err)
		}

		return sb.String(), nil
	}, nil
}
