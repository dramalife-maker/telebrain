## ADDED Requirements

### Requirement: Signed releases

A build with a release public key SHALL take a release only when its executable asset has a sidecar asset named `<executable>.sig` whose content is the base64 ed25519 signature, by that key, of the executable's line of `checksums.txt`: the lowercase hex SHA256, two spaces and the file name. A release without that sidecar, or with a sidecar that does not verify, SHALL be refused at check time with error `signature_invalid`. A build without a release public key SHALL ignore the sidecar and verify the SHA256 alone. The command `telebrain release keygen <file>` SHALL write a new private key to a file that does not exist yet and print the public key; `telebrain release sign --key <file> <files>...` SHALL write the sidecar of each file, and SHALL refuse a key whose public key is not the one the build pins.

#### Scenario: Signed release installs

- **GIVEN** a build with a release public key and a newer release whose executable has a sidecar signed by that key
- **WHEN** the update is checked and downloaded
- **THEN** the state is `available` and then `ready`

#### Scenario: Unsigned release refused

- **GIVEN** a build with a release public key
- **WHEN** the newer release has no sidecar, a malformed one, one signed by another key, or one that signs the file name of an older version
- **THEN** the check fails with error `signature_invalid` and the state is not `available`

#### Scenario: Build without a key ignores the signature

- **GIVEN** a build without a release public key and a newer release whose executable has a sidecar
- **WHEN** the update is checked and downloaded
- **THEN** the state is `available` and then `ready`

### Requirement: The published build always wants the release key

The release public key in the source SHALL NOT be blank, and the default update source of a build without the `updatetest` tag SHALL carry it; such a build SHALL NOT read any environment variable for a key. Only a build with the `updatetest` tag SHALL take another public key, from `TELEBRAIN_UPDATE_TEST_KEY`, and only while `TELEBRAIN_UPDATE_TEST_API` names a loopback address; with that key the update check and `telebrain release sign` SHALL use it instead of the release key. A malformed test key SHALL be an error and SHALL NOT fall back to accepting unsigned releases.

#### Scenario: Normal build keeps the release key

- **GIVEN** a build without the `updatetest` tag and both test variables set
- **WHEN** its default update source is read
- **THEN** its public key is the release public key of the source, which is not blank

#### Scenario: Test build takes the test key on loopback only

- **GIVEN** a build with the `updatetest` tag and `TELEBRAIN_UPDATE_TEST_KEY` set
- **WHEN** `TELEBRAIN_UPDATE_TEST_API` is a loopback address, then blank
- **THEN** the source wants the test key first, and the release key second
