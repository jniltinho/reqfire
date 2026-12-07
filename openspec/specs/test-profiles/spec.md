# test-profiles Specification

## Purpose
Turns the usual test types (smoke, load, stress, spike, soak) into named templates, so a run of each type is started
from one base number instead of being translated into levels, durations and ramp-up by hand.

## Requirements

### Requirement: Named profiles

The system SHALL offer the profiles `smoke`, `load`, `stress`, `spike` and `soak`, each expanding a base value B
(agents, or req/s in rate mode; default 10) into levels, duration per level and ramp-up as follows:
smoke [1] 30 s no ramp; load [B] 5 min ramp 30 s; stress [B/2, B, 2B, 3B, 4B] 2 min ramp 15 s;
spike [B, 5B, B] 1 min no ramp; soak [B] 30 min ramp 1 min.

#### Scenario: Stress from 20 agents

- **WHEN** the profile `stress` is expanded with base 20 in load mode
- **THEN** the levels are 10, 20, 40, 60, 80, each 2 min long with a 15 s ramp-up

#### Scenario: Unknown profile

- **WHEN** a profile named `burst` is requested
- **THEN** the request is refused naming the five valid profiles

### Requirement: Profile limits

Expanded levels SHALL be rounded to whole numbers, at least 1, capped at the mode's maximum (agent limit, or
5000 req/s), with duplicates kept only where the profile shape needs them (spike returns to B).

#### Scenario: Cap at the limit

- **WHEN** `spike` is expanded with base 200 in load mode and an agent limit of 500
- **THEN** the levels are 200, 500, 200

#### Scenario: Small base

- **WHEN** `stress` is expanded with base 1
- **THEN** every level is at least 1

### Requirement: Explicit values win

A duration, ramp-up or request count given explicitly with a profile SHALL replace the profile's value; the levels
always come from the profile expansion of the base.

#### Scenario: Override the duration

- **WHEN** a run uses `--profile load --agents 30 --duration 1m`
- **THEN** it runs one level of 30 agents for 1 min with a 30 s ramp-up

#### Scenario: List of levels with a profile

- **WHEN** a run uses `--profile stress --agents 10,20`
- **THEN** it is refused because with a profile `--agents` is the single base value

### Requirement: Profiles over the API

The API SHALL list the profiles with their expansion for a given base and mode, so the console can fill a form
from a profile.

#### Scenario: List for the form

- **WHEN** `GET /api/profiles?base=50&mode=rate` is called by any signed-in user
- **THEN** it returns the five profiles with their levels, duration and ramp-up computed for 50 req/s
