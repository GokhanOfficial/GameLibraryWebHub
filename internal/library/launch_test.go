// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import "testing"

// The launch refs below are exactly what the store connectors emit; a scheme
// mismatch silently drops the launch button.
func TestSafeLaunchURLAcceptsConnectorSchemes(t *testing.T) {
	for _, ref := range []string{
		"steam://rungameid/620",
		"goggalaxy://openGameView/1207658930",
		"com.epicgames.launcher://apps/ns%3Aitem%3Aapp?action=launch&silent=true",
		"amazon-games://play/amzn1.adg.product.00000000-0000-0000-0000-000000000000",
	} {
		if got := safeLaunchURL(ref); got != ref {
			t.Errorf("safeLaunchURL(%q) = %q, want it kept", ref, got)
		}
	}
	for _, ref := range []string{"javascript:alert(1)", "https://example.com/", "file:///etc/passwd", "amazongames://play/x"} {
		if got := safeLaunchURL(ref); got != "" {
			t.Errorf("safeLaunchURL(%q) = %q, want empty", ref, got)
		}
	}
}
