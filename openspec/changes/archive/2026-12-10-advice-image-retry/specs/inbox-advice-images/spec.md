## MODIFIED Requirements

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