---
"@pacto/core": minor
"@pacto/dashboard-image": minor
"@pacto/demo-bundles": minor
---

The dashboard shows composed blocks. An offering card and page list what the block needs and what it serves, read from `GET /api/block/get` (which now answers `needs` and `serves`), so a block you make yourself gets the same rows; a golden path lists the services created from it, each marked "Behind" when it came from an older revision. A service page folds the blocks a head needs under it, draws each empty need as a socket and names who sends to the service and who asks for access (`sendsHere` and `parts` on the service detail, `parts` and `slots` on a service plan). In the service builder, Shift-click two or more blocks and choose Combine into one building block: Offer something to teams opens at From blocks you combined, and publishing makes one golden path new services start from, with a copy of each block and the values you set as its defaults. Build, the catalog and the command palette ("combine", "bundle", "stack") lead to the same flow.
