// Package patchcover finds the lines a pull request changed that no test
// covers. It reads the coverage profile that "go test -coverprofile" writes
// and the diff that "git diff -U0" prints.
package patchcover

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
)

// A Line is one line of a source file, named by the file's path in the
// repository.
type Line struct {
	File   string
	Number int
}

// String returns the line the way a compiler names it: parse.go:12.
func (l Line) String() string {
	return fmt.Sprintf("%s:%d", l.File, l.Number)
}

// Uncovered returns the lines that diff adds or changes and that profile
// holds in a block of statements no test ran, in the order of the diff. Diff
// is the output of "git diff -U0", which has no context lines.
//
// A line outside every block, such as a comment between functions, is never
// returned. Neither is a line of a file the profile does not hold, such as a
// test file. The profile names a file by its import path, so module is the
// module path that every one of its names starts with.
func Uncovered(profile, diff io.Reader, module string) ([]Line, error) {
	unrun, err := unrunLines(profile, module)
	if err != nil {
		return nil, err
	}
	changed, err := changedLines(diff)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(changed, func(line Line) bool { return !unrun[line] }), nil
}

// unrunLines returns every line of a block that the profile counts zero
// times. A line that two blocks share is unrun when either block is.
func unrunLines(profile io.Reader, module string) (map[Line]bool, error) {
	unrun := map[Line]bool{}
	scanner := bufio.NewScanner(profile)

	// A profile starts with "mode: atomic". An empty file is a test run that
	// did not finish, and it must not read as "every line ran".
	if !scanner.Scan() || !strings.HasPrefix(scanner.Text(), "mode:") {
		if err := scanner.Err(); err != nil {
			return nil, err
		}
		return nil, errors.New("patchcover: the profile does not start with a mode line")
	}

	for scanner.Scan() {
		text := scanner.Text()

		// "example.com/mod/parse.go:12.34,15.2 3 0": the file, the block's
		// start and end as line.column, its statements, and its count.
		colon := strings.LastIndex(text, ":")
		if colon < 0 {
			return nil, fmt.Errorf("patchcover: malformed profile line %q", text)
		}
		var startLine, startColumn, endLine, endColumn, statements, count int
		if _, err := fmt.Sscanf(text[colon+1:], "%d.%d,%d.%d %d %d", &startLine, &startColumn, &endLine, &endColumn, &statements, &count); err != nil {
			return nil, fmt.Errorf("patchcover: malformed profile line %q", text)
		}

		// A name outside the module would match no file of the diff, and the
		// check would pass without checking anything.
		file, inModule := strings.CutPrefix(text[:colon], module+"/")
		if !inModule {
			return nil, fmt.Errorf("patchcover: profile file %q is not in module %q", text[:colon], module)
		}
		if count > 0 {
			continue
		}
		for number := startLine; number <= endLine; number++ {
			unrun[Line{File: file, Number: number}] = true
		}
	}
	return unrun, scanner.Err()
}

// changedLines returns the lines that a "git diff -U0" adds, in order.
func changedLines(diff io.Reader) ([]Line, error) {
	var lines []Line
	var file string
	// inHunk counts the lines of the open hunk that are still to come. They
	// are content, whatever they start with.
	inHunk := 0
	scanner := bufio.NewScanner(diff)
	for scanner.Scan() {
		text := scanner.Text()
		switch {
		case inHunk > 0:
			// "\ No newline at end of file" is a note about the line before
			// it, and the header does not count it.
			if !strings.HasPrefix(text, `\`) {
				inHunk--
			}
		case strings.HasPrefix(text, "+++ "):
			// "+++ b/parse.go". A deleted file has "+++ /dev/null" and adds no lines.
			file = strings.TrimPrefix(text[len("+++ "):], "b/")
		case strings.HasPrefix(text, "@@ "):
			// "@@ -12,3 +14,2 @@" removes lines 12 to 14 and adds lines 14 and 15.
			fields := strings.Fields(text)
			if len(fields) < 3 {
				return nil, fmt.Errorf("patchcover: malformed hunk header %q", text)
			}
			_, removed, err := hunkRange(fields[1])
			if err != nil {
				return nil, fmt.Errorf("patchcover: malformed hunk header %q", text)
			}
			start, added, err := hunkRange(fields[2])
			if err != nil {
				return nil, fmt.Errorf("patchcover: malformed hunk header %q", text)
			}
			inHunk = removed + added
			for number := start; number < start+added; number++ {
				lines = append(lines, Line{File: file, Number: number})
			}
		}
	}
	return lines, scanner.Err()
}

// hunkRange reads one range of a hunk header, "-12,3" or "+14": where it
// starts and how many lines it holds. A range with no count holds one line.
func hunkRange(text string) (start, count int, err error) {
	first, rest, hasCount := strings.Cut(text[1:], ",")
	if start, err = strconv.Atoi(first); err != nil {
		return 0, 0, err
	}
	if !hasCount {
		return start, 1, nil
	}
	count, err = strconv.Atoi(rest)
	return start, count, err
}
