# Roadmap

## MVP phases

| Phase | Scope |
|---|---|
| F0 | Clean slate, repository skeleton (Go module, Vite app, CI, Dockerfile, license, docs) |
| F1 | UI design directions as HTML prototypes; pick one |
| F2 | Core: config, crypto, users, sessions, invites, groups, admin panel foundations |
| F3 | Store connectors: Steam, GOG, Epic, Amazon; upstream-watch workflow |
| F4 | Sync engine, IGDB matching, image proxy |
| F5 | Frontend pages built on the chosen design |
| F6 | EN/TR translations, documentation, deployment |

Live testing with real store accounts starts once the account-linking flows work. End-user testing comes after the MVP is complete.

## After the MVP

First item after the MVP:

- Consent for group membership: adding a user by username sends a request the target must accept before they join, and nothing of their library is visible until then. The response must not reveal whether the username exists. (Security review finding; until then a group owner can add an existing user directly, as decided in D8.)

Later:

- Wishlist and price tracking (IsThereAnyDeal, subject to its terms)
- Achievements
- Installed-game detection through a small optional desktop helper
- Notifications (email, Discord)
- More stores: Ubisoft Connect, EA app, itch.io, Battle.net, Humble
- OIDC sign-in
