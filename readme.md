# rauc api using go

**DISCLAIMER**: This package was produced using AI (Gemini 3.1 Pro).

This package is a wrapper for the rauc dbus api. The intended use case is for a
custom linux image running just a single golang to manage updates by itself.

The package implements the full dbus api (as of 2026-04-25) and provides the 
functionality for installing update, making slots good/bad/active and 
monitoring the status of the installer.

## example usage
```bash
go run cmd/rauc-example/main.go install /home/gunter/test.rauc
```