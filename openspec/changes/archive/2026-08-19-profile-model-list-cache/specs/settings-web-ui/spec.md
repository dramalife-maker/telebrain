## ADDED Requirements

### Requirement: Model fields use the cached profile list

The Brain model field and each Agent catalog row's model field SHALL present a selector populated from `GET /api/models` for the relevant profile (brain uses the selected brain agent's profile; an agent row uses that row's profile). The selector SHALL include an empty option meaning no override. If the current saved value is not in the list, the selector SHALL still show that value so saving does not drop it. The operator SHALL be able to save a model id that is not in the list. When the models API is unavailable, the fields SHALL fall back to a text input.

#### Scenario: Agent row model options follow profile

- **GIVEN** `/api/models?profile=kiro` returns ids `claude-haiku-4.5` and `auto`
- **WHEN** the operator sets an agent row profile to `kiro`
- **THEN** that row's model selector includes those ids and an empty default option

#### Scenario: Unknown saved model is kept

- **GIVEN** an agent row has model `my-custom-id` which is not in the cached list
- **WHEN** the Agent section renders that row
- **THEN** the model selector includes `my-custom-id`
