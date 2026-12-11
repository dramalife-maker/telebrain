# inbox-advice-images Specification

## Purpose

Let inbox proactive advice see the photos of the messages it analyses, within bounds, and keep those photos for the discussion of the advice.

## Requirements

### Requirement: Photos of an advice batch are downloaded within bounds

After an advice batch is created and before it is analysed, the system SHALL download through the connected user account the photos of the photo records of the batch, newest first, until the advice holds 5 photos, and SHALL store each as `inbox-media/<advice id>/<message id>.jpg` beside the database. A photo larger than 10 MB SHALL NOT be downloaded. Photos of records that a re-evaluation adds to an advice SHALL be downloaded the same way, counting toward the same 5. After telebrain starts, the first advice step SHALL wait up to 2 minutes for the user account to connect and then run regardless. When a photo download fails for a transient reason, such as the user account not being connected, the batch SHALL be postponed to the next round; only when its third attempt still fails SHALL the analysis run with the failed photos listed as not loaded. When a download fails for a permanent reason, the analysis SHALL still run and the failed photos SHALL be listed as not loaded. Stickers, videos and document attachments SHALL NOT be downloaded.

#### Scenario: Newest five are kept

- **GIVEN** a batch whose records include seven photos
- **WHEN** the batch is prepared for analysis
- **THEN** the five newest photos are stored under the folder of that advice and the prompt states that 2 more photos were not loaded

#### Scenario: Account offline

- **GIVEN** the user account is not connected
- **WHEN** a batch with a photo record is due for analysis
- **THEN** the batch is not analysed in that round and is tried again later

#### Scenario: Offline on the last attempt

- **GIVEN** a batch whose photo download failed for a transient reason on its first two attempts
- **WHEN** the third attempt also fails
- **THEN** the analysis runs and the prompt states that the photo could not be downloaded


<!-- @trace
source: advice-image-retry
updated: 2026-12-10
code:
  - views/mini/sheet.js
  - wails-update-1373256744/telebrain-desktop-v0.31.0-windows-amd64.exe
  - views/mini/app.js
-->

---
### Requirement: Analysis turns may read only the photos of their advice

The analysis and re-evaluation prompts of an advice SHALL list each stored photo with its absolute path, sender and time. The permission gate of those isolated turns SHALL allow a read request only when every requested path, after normalization, is a stored photo of that advice, and SHALL refuse every other request as before. On a codex backend the stored photos SHALL be passed with `--image` instead.

#### Scenario: Reading the advice photo is allowed

- **WHEN** the analysis turn of advice 30 asks to read `inbox-media/30/505.jpg`
- **THEN** the gate allows it

#### Scenario: Other files stay refused

- **WHEN** the same turn asks to read `inbox-media/31/600.jpg` or `telebrain.db`
- **THEN** the gate refuses it


<!-- @trace
source: inbox-advice-images
updated: 2026-12-03
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/inbox/query/photos.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/inbox/controller.go
  - docs/design/frontend.md
  - domain/inbox/advice.go
  - domain/inbox/advice_discussion.go
  - domain/inbox/advice_group.go
  - domain/inbox/advice_photos.go
  - domain/inbox/advice_snapshot.go
  - domain/userclient/userclient.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/agent/codex/backend.go
  - services/agent/isolated.go
  - services/agent/isolated_images.go
  - services/inbox/advice.go
  - services/inbox/advice_agent.go
  - services/inbox/advice_media.go
  - services/inbox/advice_reeval.go
  - services/inbox/discussion.go
  - services/inbox/photo_store.go
  - services/userclient/live.go
  - services/userclient/live_photo.go
  - views/css/pages.css
  - views/index.html
  - views/js/inbox/detail.js
  - views/js/inbox/photos.js
tests:
  - controllers/inbox/controller_test.go
  - controllers/inbox/photos_test.go
  - domain/inbox/advice_discussion_test.go
  - domain/inbox/advice_photo_test.go
  - services/agent/codex/image_test.go
  - services/agent/isolated_images_test.go
  - services/inbox/advice_photo_test.go
  - services/inbox/advice_test.go
  - services/userclient/live_photo_test.go
-->

---
### Requirement: Discussion can see the advice photos

The external reference of an advice discussion turn SHALL list the stored photos of that advice with their absolute paths.

#### Scenario: Photo listed in discussion

- **GIVEN** advice 30 holds `inbox-media/30/505.jpg`
- **WHEN** the operator discusses advice 30
- **THEN** the discussion prompt lists that photo


<!-- @trace
source: inbox-advice-images
updated: 2026-12-03
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/inbox/query/photos.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/inbox/controller.go
  - docs/design/frontend.md
  - domain/inbox/advice.go
  - domain/inbox/advice_discussion.go
  - domain/inbox/advice_group.go
  - domain/inbox/advice_photos.go
  - domain/inbox/advice_snapshot.go
  - domain/userclient/userclient.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/agent/codex/backend.go
  - services/agent/isolated.go
  - services/agent/isolated_images.go
  - services/inbox/advice.go
  - services/inbox/advice_agent.go
  - services/inbox/advice_media.go
  - services/inbox/advice_reeval.go
  - services/inbox/discussion.go
  - services/inbox/photo_store.go
  - services/userclient/live.go
  - services/userclient/live_photo.go
  - views/css/pages.css
  - views/index.html
  - views/js/inbox/detail.js
  - views/js/inbox/photos.js
tests:
  - controllers/inbox/controller_test.go
  - controllers/inbox/photos_test.go
  - domain/inbox/advice_discussion_test.go
  - domain/inbox/advice_photo_test.go
  - services/agent/codex/image_test.go
  - services/agent/isolated_images_test.go
  - services/inbox/advice_photo_test.go
  - services/inbox/advice_test.go
  - services/userclient/live_photo_test.go
-->

---
### Requirement: Advice photos are removed with their advice

After advice batches are pruned, the system SHALL delete every folder under `inbox-media/` whose advice no longer exists.

#### Scenario: Pruned advice loses its photos

- **WHEN** advice 30 is pruned
- **THEN** the folder `inbox-media/30` is deleted in the same pruning run


<!-- @trace
source: inbox-advice-images
updated: 2026-12-03
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/inbox/query/photos.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/inbox/controller.go
  - docs/design/frontend.md
  - domain/inbox/advice.go
  - domain/inbox/advice_discussion.go
  - domain/inbox/advice_group.go
  - domain/inbox/advice_photos.go
  - domain/inbox/advice_snapshot.go
  - domain/userclient/userclient.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/agent/codex/backend.go
  - services/agent/isolated.go
  - services/agent/isolated_images.go
  - services/inbox/advice.go
  - services/inbox/advice_agent.go
  - services/inbox/advice_media.go
  - services/inbox/advice_reeval.go
  - services/inbox/discussion.go
  - services/inbox/photo_store.go
  - services/userclient/live.go
  - services/userclient/live_photo.go
  - views/css/pages.css
  - views/index.html
  - views/js/inbox/detail.js
  - views/js/inbox/photos.js
tests:
  - controllers/inbox/controller_test.go
  - controllers/inbox/photos_test.go
  - domain/inbox/advice_discussion_test.go
  - domain/inbox/advice_photo_test.go
  - services/agent/codex/image_test.go
  - services/agent/isolated_images_test.go
  - services/inbox/advice_photo_test.go
  - services/inbox/advice_test.go
  - services/userclient/live_photo_test.go
-->

---
### Requirement: Console shows advice photos

`GET /api/inbox/advice/{id}` SHALL list the stored photos of the advice with their message ids. `GET /api/inbox/advice/{id}/images/{message id}` SHALL return the stored JPEG of that advice and message, SHALL return HTTP 404 for any other name, and SHALL only serve files inside the folder of that advice. The advice detail SHALL show the photos as thumbnails, and selecting a thumbnail SHALL open the full image in a dialog that closes with Escape.

#### Scenario: Thumbnail opens the photo

- **GIVEN** advice 30 holds the photo of message 505
- **WHEN** the operator opens advice 30 and selects its thumbnail
- **THEN** a dialog shows the image from `/api/inbox/advice/30/images/505`

#### Scenario: Path tricks are refused

- **WHEN** the console requests `/api/inbox/advice/30/images/..%2F31%2F600`
- **THEN** the response is HTTP 404

<!-- @trace
source: inbox-advice-images
updated: 2026-12-03
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/inbox/query/photos.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/inbox/controller.go
  - docs/design/frontend.md
  - domain/inbox/advice.go
  - domain/inbox/advice_discussion.go
  - domain/inbox/advice_group.go
  - domain/inbox/advice_photos.go
  - domain/inbox/advice_snapshot.go
  - domain/userclient/userclient.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/agent/codex/backend.go
  - services/agent/isolated.go
  - services/agent/isolated_images.go
  - services/inbox/advice.go
  - services/inbox/advice_agent.go
  - services/inbox/advice_media.go
  - services/inbox/advice_reeval.go
  - services/inbox/discussion.go
  - services/inbox/photo_store.go
  - services/userclient/live.go
  - services/userclient/live_photo.go
  - views/css/pages.css
  - views/index.html
  - views/js/inbox/detail.js
  - views/js/inbox/photos.js
tests:
  - controllers/inbox/controller_test.go
  - controllers/inbox/photos_test.go
  - domain/inbox/advice_discussion_test.go
  - domain/inbox/advice_photo_test.go
  - services/agent/codex/image_test.go
  - services/agent/isolated_images_test.go
  - services/inbox/advice_photo_test.go
  - services/inbox/advice_test.go
  - services/userclient/live_photo_test.go
-->

---
### Requirement: Self-destructing photos are not downloaded

A photo whose message carries a self-destruct timer SHALL NOT be downloaded or stored, SHALL NOT be retried, and SHALL be listed in the analysis prompt as a self-destructing photo that was not loaded. Other photos SHALL keep the existing download behaviour.

#### Scenario: Timed photo is skipped

- **GIVEN** a batch with a photo whose message has a self-destruct timer of 10 seconds
- **WHEN** the batch is prepared for analysis
- **THEN** no file is stored for it, no retry is scheduled, and the prompt states that a self-destructing photo was not loaded

<!-- @trace
source: ttl-photo-skip
updated: 2026-12-11
code:
  - CHANGELOG.md
  - domain/inbox/advice_photos.go
  - domain/userclient/userclient.go
  - services/inbox/advice_media.go
  - services/userclient/live_photo.go
tests:
  - domain/inbox/advice_photo_test.go
  - services/inbox/advice_photo_test.go
  - services/userclient/live_photo_test.go
-->