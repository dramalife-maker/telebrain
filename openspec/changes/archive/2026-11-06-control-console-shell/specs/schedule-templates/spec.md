## REMOVED Requirements

### Requirement: Desktop template browsing tool

**Reason**: The operator removed the Template tool from the web control panel; the template catalog and HTTP API remain.
**Migration**: Apply templates through `POST /api/schedule-templates/{id}/apply`. Opening `/?view=template` resolves to the Schedule tool.
