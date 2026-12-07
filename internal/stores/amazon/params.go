// SPDX-License-Identifier: AGPL-3.0-or-later

// Amazon Games launcher parameters, isolated here because they mimic the
// official launcher and may need updating together.
//
// Adapted from nile (GPL-3.0), https://github.com/imLinguin/nile, files
// nile/constants.py, nile/api/authorization.py and nile/api/library.py at
// commit 5647d1532551895afc3c1ed85892e80d97abac70.

package amazon

const (
	// deviceType is the Amazon device type of the Games launcher. The OAuth
	// client id is the hex of "<serial>#<deviceType>".
	deviceType = "A2UMVHOX7UP4V7"

	signInURL     = "https://amazon.com/ap/signin"
	marketplaceID = "ATVPDKIKX0DER"
	assocHandle   = "amzn_sonic_games_launcher"
	returnTo      = "https://www.amazon.com"

	// Device registration data, as sent by nile.
	appName      = "AGSLauncher for Windows"
	appVersion   = "1.0.0"
	deviceModel  = "Windows"
	osVersion    = "10.0.19044.0"
	clientDomain = "DeviceLegacy"

	// User agents: nile's session default plus the launcher agent it sends
	// in a "UserAgent" header to the distribution service.
	userAgent         = "AGSLauncher/1.0.0"
	launcherUserAgent = "com.amazon.agslauncher.win/3.0.9202.1"

	// entitlementsTarget selects the GetEntitlements operation.
	entitlementsTarget = "com.amazon.animusdistributionservice.entitlement.AnimusEntitlementsService.GetEntitlements"
	// entitlementsKeyID is a constant key id from the launcher's
	// Amazon.Fuel.Plugin.Entitlement.dll (nile and Playnite send the same).
	entitlementsKeyID    = "d5dc8b8b-86c8-4fc4-ae93-18c0def5314d"
	entitlementsPageSize = 50
	entitlementsPath     = "/api/distribution/entitlements"

	defaultAPIBaseURL    = "https://api.amazon.com"
	defaultGamingBaseURL = "https://gaming.amazon.com"

	// launchURLFormat is the Amazon Games app deep link, from Playnite's
	// Amazon library (MIT), https://github.com/JosefNemec/PlayniteExtensions,
	// file source/Libraries/AmazonGamesLibrary/AmazonGamesLibrary.cs at
	// commit 886468f65724e6fd104f3a09847a17ba57cfb430.
	launchURLFormat = "amazon-games://play/%s"
)
