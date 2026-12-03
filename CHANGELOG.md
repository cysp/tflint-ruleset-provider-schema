# Changelog

## [0.1.3](https://github.com/cysp/tflint-ruleset-provider-schema/compare/v0.1.2...v0.1.3) (2026-12-03)


### Features

* check discarded attributes in explicit convert calls ([5eac87b](https://github.com/cysp/tflint-ruleset-provider-schema/commit/5eac87b308b2830c80b2ce6982a75a40cc336910))
* check discarded attributes in module arguments ([142080c](https://github.com/cysp/tflint-ruleset-provider-schema/commit/142080c69add3f0670777f1c5d55d589700725be))
* detect discarded attributes in variable and output conversions ([d5094d3](https://github.com/cysp/tflint-ruleset-provider-schema/commit/d5094d35410a2a2df7f0bdacd89b2e66de5ebaad))


### Bug fixes

* preserve provider argument bindings across partial overrides ([41053b0](https://github.com/cysp/tflint-ruleset-provider-schema/commit/41053b0ce436da38ea039e43c12a78e839952969))

## [0.1.2](https://github.com/cysp/tflint-ruleset-provider-schema/compare/v0.1.1...v0.1.2) (2026-12-02)

### Upgrading from v0.1.1

The default-enabled rule can now report discarded keys in configurations that previously passed lint. It follows keys through variables, selected object members, comprehensions and expanded `merge` arguments, including in repeated resources and dynamic blocks.

Check new findings at the reported use site. Correct misspelled keys, or use a TFLint annotation when the resource intentionally consumes only part of a wider object.

### Features

* detect discarded keys in evaluated resource arguments ([3058f22](https://github.com/cysp/tflint-ruleset-provider-schema/commit/3058f22b3bd6faea7a647fe4e2336d56c8d424d9))


### Tests

* record host provider checksums in temporary fixtures ([3b70b90](https://github.com/cysp/tflint-ruleset-provider-schema/commit/3b70b902413e34a9d185c8da0a0abb9668bb54ea))

## [0.1.1](https://github.com/cysp/tflint-ruleset-provider-schema/compare/v0.1.0...v0.1.1) (2026-12-02)


### Features

* report discarded keys from shared locals and merge ([09d1139](https://github.com/cysp/tflint-ruleset-provider-schema/commit/09d113941ed34fba165bf4825991fd371cbb5e4a))


### Tests

* verify use-site exceptions for multiple discarded keys ([2a55c29](https://github.com/cysp/tflint-ruleset-provider-schema/commit/2a55c29eb99a011b6e7b2e775cc0ea9d6bc5e59b))


### Refactoring

* preserve authored JSON names and carry diagnostic ranges per use ([19467b4](https://github.com/cysp/tflint-ruleset-provider-schema/commit/19467b48aed2e0ef0ef0a6d5ef0035934385ea0b))

## 0.1.0 (2026-12-02)


### Features

* flag discarded object keys in managed resources ([829cdb3](https://github.com/cysp/tflint-ruleset-provider-schema/commit/829cdb3e2a753cb13974b6f4eed5d3d770263976))


### Documentation

* explain rule scope, installation and releases ([0be7436](https://github.com/cysp/tflint-ruleset-provider-schema/commit/0be7436fd25574d81bd4fa10072f9e5b0b98347d))


### Build

* include third-party notices in release archives ([1f1cb8c](https://github.com/cysp/tflint-ruleset-provider-schema/commit/1f1cb8c983e2acc0f3622f327a7f860afcbdd223))
* publish reviewed releases with attested checksums ([3724156](https://github.com/cysp/tflint-ruleset-provider-schema/commit/372415683122164062b0a361394a47beb2892376))


### Continuous integration

* test the ruleset and verify the installable archives ([0b3ba21](https://github.com/cysp/tflint-ruleset-provider-schema/commit/0b3ba21e846b2484d33e673f273e17e9e19f2aa4))


### Tests

* verify discarded keys with Terraform and TFLint ([6846b74](https://github.com/cysp/tflint-ruleset-provider-schema/commit/6846b749208773863baba2ce6c9e9373598c6eff))


### Maintenance

* create repository ([7446f32](https://github.com/cysp/tflint-ruleset-provider-schema/commit/7446f32fee158baa2625646e4083a860cda7b1bf))
