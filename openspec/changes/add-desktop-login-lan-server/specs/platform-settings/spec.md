# Spec Delta

## MODIFIED Requirements

### Requirement: Settings page

The Settings page SHALL group: Log connections, Authorized targets, Run defaults and limits, Reports and branding,
Retention, and General (application name, default language, time zone). In the desktop window, and only there, it
SHALL also show the Network group to administrators.

#### Scenario: Administrator opens Settings

- **WHEN** an administrator opens Settings
- **THEN** each group is shown with its current values and can be saved independently

#### Scenario: Non-administrator

- **WHEN** an operator or viewer opens Settings
- **THEN** access is refused

#### Scenario: Network group in the window

- **WHEN** an administrator opens Settings in the desktop window
- **THEN** the Network group is shown beside the others

#### Scenario: Network group in a browser

- **WHEN** an administrator opens Settings in a browser, on `reqfire serve` or on the window's network address
- **THEN** there is no Network group

### Requirement: Settings export and import

An administrator SHALL export all settings, scenarios and plans as one JSON file without secret values, and import it
into another installation, which then lists the secrets to fill in. What belongs to one computer, the desktop
window's network serving choice, SHALL NOT be exported nor changed by an import.

#### Scenario: Move installation

- **WHEN** a settings export is imported on a new installation
- **THEN** connections, targets, defaults, scenarios and plans are recreated and each missing secret is flagged

#### Scenario: Network serving left out

- **WHEN** an installation whose window serves the console on the network is exported and the file imported elsewhere
- **THEN** the file names no listening address and the other installation's network serving is unchanged
