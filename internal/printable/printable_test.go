// Copyright 2026 Soleex BV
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

package printable

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"log"
	"strings"
	"testing"
)

func TestString(t *testing.T) {
	for in, want := range map[string]string{
		"LICENSE":                        "LICENSE",
		"model 7B/README.md":             "model 7B/README.md",
		"Lizenz für Modelle ©":           "Lizenz für Modelle ©",
		"模型许可证":                          "模型许可证",
		"robot \U0001F916 family \u200d": "robot \U0001F916 family \u200d",
		"\u0645\u06cc\u200c\u062e\u0648\u0627\u0647\u0645": "\u0645\u06cc\u200c\u062e\u0648\u0627\u0647\u0645",
		`C:\models\llama`:             `C:\models\llama`,
		"a\nresult     identified":    `a\nresult     identified`,
		"x\r\ny\tz":                   `x\r\ny\tz`,
		"esc\x1b[2K\x1b[1Aname":       `esc\x1b[2K\x1b[1Aname`,
		"del\x7f nul\x00":             `del\x7f nul\x00`,
		"c1\u0085 \u009b":             `c1\u0085 \u009b`,
		"line\u2028para\u2029":        `line\u2028para\u2029`,
		"LICENSE\u202etxt.exe":        `LICENSE\u202etxt.exe`,
		"\u2066x\u2069 \u200f \u061c": `\u2066x\u2069 \u200f \u061c`,
		"bad\xffutf8\xc3":             `bad\xffutf8\xc3`,
	} {
		if got := String(in); got != want {
			t.Errorf("String(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestWriter checks that a log line keeps its own newline and loses the
// ones inside it.
func TestWriter(t *testing.T) {
	var b bytes.Buffer
	l := log.New(Writer{&b}, "tool: ", 0)
	l.Printf("cannot read %s", "x\nfake line")
	l.Print("second")
	if got, want := b.String(), "tool: cannot read x\\nfake line\ntool: second\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// errFull stands for the error of a full disk.
var errFull = errors.New("no space left on device")

// failAfter accepts n bytes, then fails as a full disk does.
type failAfter struct{ n int }

func (f *failAfter) Write(p []byte) (int, error) {
	if len(p) > f.n {
		n := f.n
		f.n = 0
		return n, &fs.PathError{Op: "write", Path: "/dev/stdout", Err: errFull}
	}
	f.n -= len(p)
	return len(p), nil
}

func TestChecked(t *testing.T) {
	c := &Checked{W: &failAfter{n: 6}}
	if _, err := io.WriteString(c, "first\n"); err != nil || c.Err() != nil {
		t.Fatalf("a write that fits: %v, %v", err, c.Err())
	}
	if _, err := io.WriteString(c, "second\n"); err == nil {
		t.Fatal("a write that does not fit returned no error")
	}
	if _, err := io.WriteString(c, "x"); err == nil {
		t.Error("a write after the error returned no error")
	}
	// The error does not name /dev/stdout: the message names the place.
	if err := c.Err(); !errors.Is(err, errFull) || strings.Contains(err.Error(), "/dev/stdout") {
		t.Errorf("Err() = %v", err)
	}
}
