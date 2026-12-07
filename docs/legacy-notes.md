# Legacy notes

Knowledge carried over from the legacy prototype (git tag `legacy-v0`) and from upstream research in December 2026. Verify every endpoint against the live service before relying on it. Store APIs used here are unofficial and change without notice.

## Steam

- Owned games: `IPlayerService/GetOwnedGames/v1?steamid=&include_appinfo=1&include_played_free_games=1`. Send the key in the `x-webapi-key` header or POST body where possible, not in a logged query string.
- An empty response usually means the profile's game details are private. A key registered by the same Steam account can read its own private library.
- `rtime_last_played == 0` means never played.
- Portrait art: `library_600x900_2x.jpg` often 404s. Fall back through `library_600x900.jpg`, then `header.jpg`. Newer apps use hashed paths under `store_item_assets/steam/apps/{appid}/{hash}/`; the hash comes from `IStoreBrowseService/GetItems`.
- `store.steampowered.com/api/appdetails` is heavily rate-limited (about 200 requests per 5 minutes). Prefer IGDB for metadata.
- Steam OpenID 2.0 at `https://steamcommunity.com/openid/login`; verify assertions server-side with `check_authentication`.

## Epic Games Store (reference: legendary `legendary/api/egs.py`, `legendary/core.py`)

- Sign-in: the user opens the Epic login page that redirects to `https://www.epicgames.com/id/api/redirect?clientId=<launcher client id>&responseType=code` and copies `authorizationCode` from the JSON shown. Accept either the bare code or the whole JSON.
- Token exchange and refresh: `POST https://account-public-service-prod03.ol.epicgames.com/account/api/oauth/token` with Basic auth using the public launcher client credentials, `token_type=eg1`.
- Library: `GET https://library-service.live.use1a.on.epicgames.com/library/api/public/items?includeMetadata=true`, paginated by `cursor`. Large libraries need generous timeouts.
- Metadata: catalog bulk items by namespace and id; `keyImages` types `DieselGameBoxTall` (portrait) and `DieselGameBox` / `Thumbnail` / `OfferImageWide` (landscape).
- Filter out non-game entitlements (Unreal/Fab assets, DLC without a base game).
- No playtime is available.
- Epic rotates launcher parameters occasionally; legendary has an update path for this.

## GOG (reference: heroic-gogdl `gogdl/auth.py`, `gogdl/api.py`)

- Galaxy client: `https://auth.gog.com/auth?client_id=<galaxy client id>&redirect_uri=https%3A%2F%2Fembed.gog.com%2Fon_login_success%3Forigin%3Dclient&response_type=code&layout=client2`. The user pastes the final redirect URL, which carries `code`.
- Token exchange and refresh: `https://auth.gog.com/token`. Access tokens last about an hour; refresh with a safety window of about 2 minutes. Send the client secret in the body, not the query string.
- Owned ids: `GET https://embed.gog.com/user/data/games` (Bearer). Details: `account/getFilteredProducts?mediaType=1&page=N`.
- Catalog: `https://api.gog.com/products?ids=` (up to 50 ids) with `expand=description`.
- Image URLs are protocol-relative (`//images-N.gog.com/...`); normalize to `https:`. Covers come from the image base plus a formatter suffix (for example `_392.jpg`, `_product_card_v2_mobile_slider_639.jpg`). `backgroundImage` is atmospheric art, not a cover.
- Login can trigger a CAPTCHA on GOG's page; nothing to do on our side.

## Amazon Games (reference: nile `nile/api/authorization.py`, `nile/api/library.py`)

- PKCE: random `code_verifier`, S256 challenge, a random device serial; the client id is the hex of `serial + "#A2UMVHOX7UP4V7"`.
- Sign-in at `https://amazon.com/ap/signin` with `openid.oa2.client_id=device:<client id>`, `openid.oa2.scope=device_auth_access`, `openid.assoc_handle=amzn_sonic_games_launcher`. The user pastes the redirect URL carrying `openid.oa2.authorization_code`.
- Register the device at `POST https://api.amazon.com/auth/register`; refresh at `POST https://api.amazon.com/auth/token`.
- Entitlements: `POST https://gaming.amazon.com/api/distribution/entitlements` with `X-Amz-Target: ...AnimusEntitlementsService.GetEntitlements`, paginated by `nextToken`.
- Keep the pending PKCE state separate from stored credentials (the prototype mixed them in one slot).
- No playtime is available.

## Launch links

- Steam: `steam://rungameid/<appid>`; store page `https://store.steampowered.com/app/<appid>`.
- Epic: `com.epicgames.launcher://apps/<appName>?action=launch&silent=true`.
- GOG Galaxy: `goggalaxy://openGameView/<productId>` opens the game page; no verified direct-run URI.
- Amazon: `amazon-games://play/<productId>`.
- These only work when the client is installed; browsers ask before opening them.

## Mistakes not to repeat

- Authentication must never be optional or off by default, and secrets must never have literal defaults.
- An empty fetch must never delete a library (see D13).
- Never return raw exception text to clients.
- Never write decrypted credentials to temp files.
- Health checks must not depend on tools missing from the runtime image.
- `NEXT_PUBLIC_*`-style build-time variables do not apply here; the SPA reads runtime config from the API.
- FTS query input must be escaped as a phrase; raw user input in `MATCH` throws syntax errors.
