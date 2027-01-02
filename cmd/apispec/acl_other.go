// Copyright 2027 Ehab Terra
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

//go:build !linux && !darwin

package main

// hasAccessList does not read the lists of these systems, so it answers that
// there is one: a renamed file would have the folder's permissions in place of
// its own (on Windows, say). An existing file is written in place here, as
// before; only a new one is renamed to its name.
func hasAccessList(string) bool { return true }
