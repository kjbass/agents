# Testing Conventions

## Table-driven tests
Use table-driven tests for functions with multiple input/output scenarios.

## Test naming
Use `TestFunctionName_Scenario` format.

## Integration tests
Hit real dependencies, not mocks. Mocks hide bugs at integration boundaries.
