// Copyright 2017 Google Inc.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// The identify_license program reports the license texts and the SPDX
// license tags found in files. Files and directories are given on the
// command line; directories are scanned recursively. Each match is printed
// with its SPDX identifier, the type of license (see package licensetype;
// "network: true" when its obligations also apply to use over a network),
// the corpus variant that matched, a confidence between the classifier
// threshold (0.8) and 1.0, and the line range of the match:
//
//	$ identify_license -headers LICENSE src/
//	/work/project/LICENSE EUPL-1.2 (type: weak-copyleft, network: true, variant: license.de.txt, confidence: 1, start: 1, end: 324)
//	/work/project/src/Main.java Copyright:Copyright (variant: , confidence: 1, start: 2, end: 2)
//	/work/project/src/Main.java EUPL-1.2 (type: weak-copyleft, network: true, variant: header.txt, confidence: 1, start: 4, end: 15)
//	/work/project/src/util.c Tag:GPL-2.0+ (type: strong-copyleft, variant: SPDX-License-Identifier, problem: GPL-2.0+ is deprecated; use GPL-2.0-or-later, confidence: 1, start: 1, end: 1)
//
// An SPDX-License-Identifier tag is reported as "Tag:" and its expression,
// with the type of the expression as a whole (see package spdx) and any
// problem with it. A tag is the author's own statement: where a file has
// both, the tag is what the file declares, and a text match is evidence.
//
// Files that look binary (images, fonts, archives, compiled code) are
// skipped unless -binary is given: decoded as text, their bytes give
// accidental copyright matches. UTF-16 text that starts with a byte order
// mark is not binary: it is decoded first. Files larger than -max_size
// (16 MiB unless set) are skipped too. Each skipped file is named on standard
// error.
//
// In a directory, a symbolic link to a regular file is read. A link that
// leads nowhere, a link to a directory and anything that is not a regular
// file (a named pipe, a socket, a device) are skipped. A file that two of the
// given paths lead to is scanned once.
//
// Paths are printed in absolute form. Use -json to also write the results to
// a file. The file is written on every run, as an empty list when nothing was
// found.
//
// The exit status is:
//
//	0  at least one match was found, and everything could be read
//	1  nothing was found; or a path or a file could not be read, the time
//	   limit passed (what was found is still printed and written), or the
//	   report could not be written to standard output
//	2  usage error
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/SoleexTech/EU_license_classifier/internal/diagnostics"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/SoleexTech/EU_license_classifier/classifier"
	"github.com/SoleexTech/EU_license_classifier/internal/backend"
	"github.com/SoleexTech/EU_license_classifier/internal/printable"
	"github.com/SoleexTech/EU_license_classifier/internal/results"
	"github.com/SoleexTech/EU_license_classifier/internal/scanpaths"
)

var (
	strict        = diagnostics.StrictFlag()
	headers       = flag.Bool("headers", false, "match license headers")
	jsonFname     = flag.String("json", "", "filename to write JSON output to; it is written on every run, as an empty list when nothing is found")
	includeText   = flag.Bool("include_text", false, "include the license text in the JSON output")
	numTasks      = flag.Int("tasks", 1000, "the number of license scanning tasks running concurrently; at least 1")
	timeout       = flag.Duration("timeout", 24*time.Hour, "time limit for the whole run; when it passes, the command reports what it has found so far and exits with status 1")
	tracePhases   = flag.String("trace_phases", "", "comma-separated list of phases of the license classifier to trace on standard error: tokenize, searchset, score, or * for all; set -trace_licenses too")
	traceLicenses = flag.String("trace_licenses", "", "comma-separated list of corpus texts to trace, such as License/MIT/pristine.txt; a name may end in * (License/MIT/*), and * alone is every text; set -trace_phases too")
	spdxTags      = flag.Bool("spdx_tags", true, "report SPDX-License-Identifier tags")
	binaryFiles   = flag.Bool("binary", false, "also classify files that look binary (a NUL byte in the first 8000 bytes), such as images and archives")
	maxSize       = flag.Int64("max_size", backend.DefaultMaxSize, "skip files larger than this number of bytes, and name them on standard error; 0 for no limit")
	ignorePaths   = flag.String("ignore_paths_re", "", "comma-separated regular expressions of paths to skip: a directory is skipped when one matches its whole name (vendor), a file when one matches its whole absolute path (.*\\.png); an expression cannot contain a comma")
)

// expandFiles returns the files to scan, by absolute path: the files in
// paths, and every file in the directories in paths and below them. It also
// returns the number of paths and directories that could not be read. It
// names them on standard error and goes on with the rest.
//
// Only regular files are returned, because the scanner reads every file to
// its end: reading a named pipe would wait for ever. A symbolic link to a
// regular file counts as one. A link to a directory is not followed, so a
// link that points back up the tree cannot make the walk go round in
// circles; a link given in paths is followed. A path is returned once, also
// when two of the paths lead to it. A link and the file it leads to are two
// paths, and both are returned.
func expandFiles(ctx context.Context, paths []string, ignore scanpaths.Patterns) (files []string, unread int) {
	seen := map[string]bool{}
	add := func(path string) {
		if !seen[path] && !ignore.Matches(path) {
			seen[path] = true
			files = append(files, path)
		}
	}

	var walk func(dir string)
	walk = func(dir string) {
		if ctx.Err() != nil || seen[dir] {
			return
		}
		seen[dir] = true
		entries, err := os.ReadDir(dir)
		if err != nil {
			log.Printf("cannot read input: %v", err)
			unread++
		}
		for _, e := range entries {
			if ctx.Err() != nil {
				return
			}
			path := filepath.Join(dir, e.Name())
			switch mode := e.Type(); {
			case mode.IsDir():
				if !ignore.Matches(e.Name()) {
					walk(path)
				}
			case mode.IsRegular():
				add(path)
			case ignore.Matches(path):
				// Skipped by the user: nothing to say about it.
			case mode&fs.ModeSymlink != 0:
				switch info, err := os.Stat(path); {
				case err != nil:
					log.Printf("Skipping link that cannot be followed: %s", path)
				case info.IsDir():
					log.Printf("Skipping link to a directory: %s", path)
				case info.Mode().IsRegular():
					add(path)
				default:
					log.Printf("Skipping file that is not a regular file: %s", path)
				}
			default:
				log.Printf("Skipping file that is not a regular file: %s", path)
			}
		}
	}

	for _, p := range paths {
		if ctx.Err() != nil {
			break
		}
		path, err := filepath.Abs(p)
		var info fs.FileInfo
		if err == nil {
			info, err = os.Stat(path)
		}
		switch {
		case err != nil:
			log.Printf("cannot read input: %v", err)
			unread++
		case info.IsDir():
			if !ignore.Matches(filepath.Base(path)) {
				walk(path)
			}
		case info.Mode().IsRegular():
			add(path)
		default:
			log.Printf("cannot read input: %s is not a regular file or a directory", path)
			unread++
		}
	}
	return files, unread
}

// outputJSON writes the matches as JSON to a file.
func outputJSON(filename string, matches results.Matches, scan diagnostics.Summary) error {
	var report any = results.NewJSONResult(matches)
	if *strict {
		report = map[string]any{"scan": scan, "findings": report}
	}
	fc, err := json.MarshalIndent(report, "", " ")
	if err != nil {
		return err
	}
	return os.WriteFile(filename, fc, 0644)
}

func init() {
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, `Usage: %s [flags] <file or directory> ...

Reports the license texts, license headers (with -headers), copyright
notices and SPDX-License-Identifier tags found in the given files.
Directories are scanned recursively.

Exit status: 0 when something was found and everything could be read; 1 when
nothing was found, or when a path or a file could not be read or the time
limit passed (what was found is still printed), or the report could not be
written to standard output; 2 for a usage error.

Flags:
`, filepath.Base(os.Args[0]))
		flag.PrintDefaults()
	}
}

// usageError reports a wrong flag value and returns the exit status for it.
func usageError(format string, args ...interface{}) int {
	log.Printf(format, args...)
	fmt.Fprintf(os.Stderr, "Run %s -help for the flags.\n", filepath.Base(os.Args[0]))
	return 2
}

// stdout is where the report goes. A write that fails fails the run.
var stdout = &printable.Checked{W: os.Stdout}

func main() {
	// File names come from the files scanned: a newline or an escape
	// sequence in one must not add or hide a line (package printable).
	log.SetOutput(printable.Writer{W: os.Stderr})
	os.Exit(run())
}

// run is the command. It returns the exit status.
func run() int {
	flag.Parse()
	if flag.NArg() == 0 {
		flag.Usage()
		return 2
	}
	ignore, err := scanpaths.Parse(*ignorePaths)
	if err != nil {
		return usageError("could not parse ignore paths: %v", err)
	}
	if *numTasks < 1 {
		return usageError("-tasks must be at least 1, not %d", *numTasks)
	}
	if *maxSize < 0 {
		return usageError("-max_size must be 0 (no limit) or more, not %d", *maxSize)
	}

	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	be, err := backend.New()
	if err != nil {
		log.Fatalf("cannot create license classifier: %v", err)
	}
	be.SetSPDXTags(*spdxTags)
	be.SetBinaryFiles(*binaryFiles)
	be.SetMaxSize(*maxSize)
	be.SetIncludeText(*includeText && *jsonFname != "")
	if *tracePhases != "" || *traceLicenses != "" {
		be.SetTraceConfiguration(&classifier.TraceConfiguration{
			TracePhases:   *tracePhases,
			TraceLicenses: *traceLicenses,
		})
	}

	paths, failed := expandFiles(ctx, flag.Args(), ignore)
	var scan diagnostics.Summary
	if failed > 0 {
		scan.Add("INPUT_UNREADABLE", "", 0, fmt.Sprintf("%d input paths failed discovery", failed))
	}
	for _, err := range be.ClassifyLicensesWithContext(ctx, *numTasks, paths, *headers) {
		failed++
		if errors.Is(err, context.DeadlineExceeded) {
			scan.Add("SCAN_TIMEOUT", "", 0, err.Error())
			log.Printf("classify license failed: the time limit of %v (-timeout) has passed", *timeout)
			continue
		}
		scan.Add("INPUT_UNREADABLE", "", 0, err.Error())
		log.Printf("classify license failed: %v", err)
	}

	// What was found is printed and written also when something failed:
	// the exit status and the lines above say that it is not complete.
	matches, analyzed, large := be.Snapshot()
	if *strict {
		for _, path := range large {
			scan.Add("INPUT_TOO_LARGE", path, 0, "")
		}
		verified := matches[:0]
		for _, m := range matches {
			if m.MatchType == "Tag" && (len(m.Problems) > 0 || m.Type == "unknown") {
				code := "SPDX_REVIEW"
				if len(m.Licenses) == 0 && len(m.Problems) > 0 {
					code = "SPDX_INVALID_EXPRESSION"
				}
				scan.Add(code, m.Filename, m.StartLine, m.Name+" "+strings.Join(m.Problems, "; "))
				continue
			}
			verified = append(verified, m)
		}
		matches = verified
		scan.Finish(analyzed, failed > 0 || len(large) > 0)
		scan.Print()
	}
	// Highest confidence first, then by file name and line: the matches of
	// one file are not kept together (see results.Matches.Less).
	sort.Sort(matches)
	for _, r := range matches {
		name := r.Name
		if r.MatchType != "License" && r.MatchType != "Header" {
			name = fmt.Sprintf("%s:%s", r.MatchType, r.Name)
		}
		kind := ""
		if r.Type != "" {
			kind = "type: " + r.Type + ", "
			if r.Network {
				kind += "network: true, "
			}
		}
		problem := ""
		if len(r.Problems) > 0 {
			problem = "problem: " + strings.Join(r.Problems, "; ") + ", "
		}
		fmt.Fprintln(stdout, printable.String(fmt.Sprintf("%s %s (%svariant: %v, %sconfidence: %v, start: %v, end: %v)",
			r.Filename, name, kind, r.Variant, problem, r.Confidence, r.StartLine, r.EndLine)))
	}
	if *jsonFname != "" {
		if err := outputJSON(*jsonFname, matches, scan); err != nil {
			log.Fatalf("Couldn't write JSON output to file %s: %v", *jsonFname, err)
		}
	}

	if err := stdout.Err(); err != nil {
		log.Printf("cannot write the report to standard output: %v", err)
		return 1
	}
	if *strict {
		return scan.Exit()
	}
	status := 0
	if len(matches) == 0 {
		log.Printf("no license, header, copyright notice or SPDX tag found in %d file(s)", len(paths))
		status = 1
	}
	if failed > 0 {
		log.Printf("cannot classify licenses: the results are not complete")
		status = 1
	}
	return status
}
