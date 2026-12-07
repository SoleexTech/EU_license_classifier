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

//go:build unix

package modellicense

import "syscall"

// openFlags are added to every open of a file or a folder that was checked
// first. O_NONBLOCK: a pipe put in the file's place is opened at once, and
// then refused, where a plain open would wait for a writer. O_NOFOLLOW: a
// link put in the file's place is not followed.
const openFlags = syscall.O_NONBLOCK | syscall.O_NOFOLLOW
