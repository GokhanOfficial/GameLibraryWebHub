// SPDX-License-Identifier: AGPL-3.0-or-later

// Epic launcher parameters, isolated here because Epic rotates them now and
// then (legendary ships an update path for exactly this, see
// apply_lgd_config / update_egs_params in legendary/core.py and
// legendary/api/egs.py).
//
// Adapted from legendary (GPL-3.0), https://github.com/legendary-gl/legendary,
// file legendary/api/egs.py at commit
// 170964e75affc0c04be467ec2b12879376738ef5: the public launcher client id and
// secret, the user agent, the service hosts and the authorization-code login
// URL. Heroic's legendary fork
// (https://github.com/Heroic-Games-Launcher/legendary) was at the same commit
// and does not diverge. When updating, compare against the "egl_config"
// section of legendary's version API.

package epic

const (
	// Public launcher OAuth client ("launcherAppClient2") shipped by every
	// open Epic client. Not a secret.
	clientID     = "34a02cf8f4414e29b15921876da36f9a"
	clientSecret = "daafbccc737745039dffe53d94fc76cf" //nolint:gosec // G101: public Epic launcher client secret, same as legendary

	// userAgent mimics the Epic launcher like legendary does.
	userAgent = "UELauncher/11.0.1-14907503+++Portal+Release-Live Windows/10.0.19041.1.256.64bit"

	// loginURL is the Epic sign-in page; after sign-in it redirects to
	// redirectURL, which shows a JSON document carrying authorizationCode.
	loginURL    = "https://www.epicgames.com/id/login"
	redirectURL = "https://www.epicgames.com/id/api/redirect?clientId=" + clientID + "&responseType=code"

	defaultOAuthBaseURL   = "https://account-public-service-prod03.ol.epicgames.com"
	defaultLibraryBaseURL = "https://library-service.live.use1a.on.epicgames.com"
	defaultCatalogBaseURL = "https://catalog-public-service-prod06.ol.epicgames.com"

	// tokenType asks for EG1 (JWT) tokens, as the launcher does.
	tokenType = "eg1"

	// catalogCountry and catalogLocale select the catalog text and images.
	catalogCountry = "US"
	catalogLocale  = "en-US"

	// launchURLFormat is the launcher deep link Epic writes into desktop
	// shortcuts: namespace, catalog item id and app name joined by an
	// escaped colon. Confirmed by Playnite's Epic library (MIT),
	// https://github.com/JosefNemec/PlayniteExtensions, file
	// source/Libraries/EpicLibrary/EpicLauncher.cs at commit
	// 886468f65724e6fd104f3a09847a17ba57cfb430 (GameLaunchUrlMask).
	launchURLFormat = "com.epicgames.launcher://apps/%s%%3A%s%%3A%s?action=launch&silent=true"
)
