// Copyright 2026 Ehab Terra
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

package spec

import "testing"

func TestUnreadVerbsKeepExplicitWebSocketRoute(t *testing.T) {
	unread := func() *RouteInfo {
		return &RouteInfo{Function: "pkg.ws", Path: "/ws", Method: "POST", MethodGuessed: true, VerbsUnknown: true, Connection: ConnectionWebSocket}
	}
	explicit := func() *RouteInfo {
		return &RouteInfo{Function: "pkg.ws", Path: "/ws", Method: "GET", MethodExplicit: true, Connection: ConnectionWebSocket}
	}
	for name, routes := range map[string][]*RouteInfo{
		"unread first":   {unread(), explicit()},
		"explicit first": {explicit(), unread()},
	} {
		t.Run(name, func(t *testing.T) {
			kept, reports := dropUnresolvedPathRoutes(mergeSettledDuplicates(applyUpgradeMethod(routes)))
			if len(kept) != 1 || !kept[0].MethodExplicit || kept[0].Method != "GET" {
				t.Errorf("kept = %+v, want the explicit GET", kept)
			}
			if len(reports) != 1 {
				t.Errorf("reports = %d, want 1", len(reports))
			}
		})
	}
}
