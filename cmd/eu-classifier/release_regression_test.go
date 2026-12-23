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

//go:build releasecheck

package main

import "testing"

// Open dev25 defects. Move each case into the default suite with its fix.
// The release check asserts the correct result, never the existing bug.
func TestLanguageReleaseRegressions(t *testing.T) {
	exe := languageCLI(t)
	const aliases = "import hashlib as h\nimport hashlib as backup\n"
	const context = "import hashlib as h\nfrom contextlib import nullcontext\n"
	for _, tc := range []struct {
		name, source string
		want         []expectedUse
	}{
		{"swap", "import hashlib as h, ssl as s\nh, s = s, h\ns.md5(b'x')\nh.SSLContext()\n",
			[]expectedUse{{"MD5", "hashlib.md5", 3, 1}, {"TLS", "ssl.SSLContext", 4, 1}}},
		{"tuple_existing", aliases + "h, saved = backup, h\nh.md5(b'x')\nsaved.sha256(b'x')\n",
			[]expectedUse{{"MD5", "hashlib.md5", 4, 1}, {"SHA-256", "hashlib.sha256", 5, 1}}},
		{"loop_alias", aliases + "for h in [backup]: pass\nh.md5(b'x')\n",
			[]expectedUse{{"MD5", "hashlib.md5", 4, 1}}},
		{"context_comma", context + "with nullcontext(h,) as h:\n    h.sha256(b'x')\n",
			[]expectedUse{{"SHA-256", "hashlib.sha256", 4, 5}}},
		{"context_keyword", context + "with nullcontext(enter_result=h) as h:\n    h.sha256(b'x')\n",
			[]expectedUse{{"SHA-256", "hashlib.sha256", 4, 5}}},
	} {
		t.Run(tc.name, func(t *testing.T) { checkPythonEvidence(t, exe, tc.source, tc.want) })
	}
}
