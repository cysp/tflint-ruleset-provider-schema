# Repository guidance

- For rule changes, start with the [rule scope](README.md#rule-scope). Use the installed provider schema to establish the target type and the authored expression to establish the key and its source range. Keep provider examples in fixtures.
- When a change affects what users see, exercise it through the TFLint executable. For conversion behavior, compare the finding with a Terraform plan from an isolated root using a pinned released provider and placeholder values. Check the corrected input and intentional wider-object projections. [Test commands](DEVELOPMENT.md#test)
- When changing packaging, preserve the plugin name, archive names, executable names and attested checksum manifest used by pinned TFLint installations. Test a snapshot through TFLint discovery. Pin external GitHub Actions to full commit SHAs. [Release instructions](DEVELOPMENT.md#release)
