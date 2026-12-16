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
