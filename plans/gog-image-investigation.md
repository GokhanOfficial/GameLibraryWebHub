# GOG Image Investigation Notes

- Current implemented source: `GET /account/gameDetails/{id}.json` -> `backgroundImage`
- In sampled payloads stored in DB, image-related fields are limited and primarily based on `backgroundImage`.
- The tested `backgroundImage` variants appear to be atmospheric/washed visuals for many titles, not clean cover art.
- Practical implication: for clean covers, a secondary source may be needed (store page parsing or another endpoint if available).
