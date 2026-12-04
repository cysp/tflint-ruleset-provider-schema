# Changelog

## [0.1.11](https://github.com/cysp/tflint-ruleset-provider-schema/compare/v0.1.10...v0.1.11) (2026-12-04)


### Bug fixes

* skip conversions in declarations with a proven empty repetition ([d4d516a](https://github.com/cysp/tflint-ruleset-provider-schema/commit/d4d516a46280d4d3eb232b7eaf135f85d6ef4185))

## [0.1.10](https://github.com/cysp/tflint-ruleset-provider-schema/compare/v0.1.9...v0.1.10) (2026-12-04)


### Bug fixes

* certify independent recovery consumers across public bindings ([a5cfd78](https://github.com/cysp/tflint-ruleset-provider-schema/commit/a5cfd78ccf305164ee65ff44c403734add22c680))
* check nested recoveries with their iterator bindings ([ac35be5](https://github.com/cysp/tflint-ruleset-provider-schema/commit/ac35be5be68c56b2740368b72b1cb3dd42e18926))
* decide public Boolean reductions from required and possible rows ([5922d9c](https://github.com/cysp/tflint-ruleset-provider-schema/commit/5922d9c35a23c0fc0851e00796998b6bd7fc5e1d))
* keep unavailable calls distinct from proven success ([a5dc6ce](https://github.com/cysp/tflint-ruleset-provider-schema/commit/a5dc6ce3f2e521629409137bd201ba771a05ca3e))
* preserve alternatives hidden by folded error recovery ([eb70d29](https://github.com/cysp/tflint-ruleset-provider-schema/commit/eb70d292eac91ae70fa95f87aa848101dca6d462))
* respect enclosing lexical bindings when checking a folded catch ([9de260b](https://github.com/cysp/tflint-ruleset-provider-schema/commit/9de260b9a04c0c6fe797ae3e0ff40655981d2338))
* retain nonempty public sets with unresolved members ([8f197b9](https://github.com/cysp/tflint-ruleset-provider-schema/commit/8f197b9c9d2084665ec4154ac9374d70de9f0c76))
* retain rows shared across correlated filter results ([c03d93c](https://github.com/cysp/tflint-ruleset-provider-schema/commit/c03d93c3174260cda6dc8539f5e06353b1737de4))
* retain rows shared by concrete fallback sequences ([f5c5392](https://github.com/cysp/tflint-ruleset-provider-schema/commit/f5c5392245fd06bfe7dbf89c0e3023f2d5c143b6))
* use the traversal name to guard recursive local definitions ([7785363](https://github.com/cysp/tflint-ruleset-provider-schema/commit/778536359a230258682e25b1fc271356a6b63d0b))


### Tests

* format recovered selection fixtures ([afc2fca](https://github.com/cysp/tflint-ruleset-provider-schema/commit/afc2fcad5ffa937973154ed1e2a3d70d663dd984))

## [0.1.9](https://github.com/cysp/tflint-ruleset-provider-schema/compare/v0.1.8...v0.1.9) (2026-12-04)


### Bug fixes

* decide public membership and cardinality predicates from finite sets ([2ff1113](https://github.com/cysp/tflint-ruleset-provider-schema/commit/2ff1113d8b72b07dfd784236dab36d1d65ad8f4c))
* preserve proven positions and membership when reversing collections ([f425dee](https://github.com/cysp/tflint-ruleset-provider-schema/commit/f425dee4c92bfdc472f4bd86acda104b0164ffa1))
* preserve public conversion evidence across deferred choices ([82710ad](https://github.com/cysp/tflint-ruleset-provider-schema/commit/82710ad0cfb5fa915ab43fd53468e1af60135275))
* preserve public set operands across expansion and typed conversion ([7d1a392](https://github.com/cysp/tflint-ruleset-provider-schema/commit/7d1a392763c123aa5ff617e37904287ea51dd4ce))
* preserve recovered children through collection projections ([0042893](https://github.com/cysp/tflint-ruleset-provider-schema/commit/0042893fe4a8b634ef6d519416c93f134d31e525))
* preserve required rows inside nested flatten operands ([36cda22](https://github.com/cysp/tflint-ruleset-provider-schema/commit/36cda22cbe32a18bed156e733a88b73d60efaf82))
* recover invariant rows from correlated Boolean filters ([6630ca5](https://github.com/cysp/tflint-ruleset-provider-schema/commit/6630ca5584fc9e6c293b2c6f3029ab863ef4651d))
* retain independent host-evaluated rows across recovered choices ([6a796dd](https://github.com/cysp/tflint-ruleset-provider-schema/commit/6a796dd0cf57497783b3401a5e4d602b289085c0))

## [0.1.8](https://github.com/cysp/tflint-ruleset-provider-schema/compare/v0.1.7...v0.1.8) (2026-12-04)


### Bug fixes

* distinguish predicate outcomes from guaranteed evaluation ([b6864e0](https://github.com/cysp/tflint-ruleset-provider-schema/commit/b6864e00f97f541373fc0b4974a082131750c3f8))
* preserve required public strings across Terraform set operations ([aff9972](https://github.com/cysp/tflint-ruleset-provider-schema/commit/aff9972a10d7427618820e40b9e73f79139cbf0d))

## [0.1.7](https://github.com/cysp/tflint-ruleset-provider-schema/compare/v0.1.6...v0.1.7) (2026-12-04)


### Bug fixes

* check discarded keys shared by Terraform fallback results ([8a134ca](https://github.com/cysp/tflint-ruleset-provider-schema/commit/8a134caaa6e80cc7475422291fa5bd9edf9b0547))
* distinguish successful choices from guaranteed conversions ([7c9acff](https://github.com/cysp/tflint-ruleset-provider-schema/commit/7c9acff067bedf14eaee933605c87a22cd09298c))
* preserve evaluation failure through constructor children ([2d027b8](https://github.com/cysp/tflint-ruleset-provider-schema/commit/2d027b8b541f5f1a76b5bc99c67666bc6fba2bed))
* preserve mandatory rows through Terraform collection projections ([8acd139](https://github.com/cysp/tflint-ruleset-provider-schema/commit/8acd13983f12027522bf51ad2cae234581e2c08b))
* validate fixed-length tuple conversions by position ([7136649](https://github.com/cysp/tflint-ruleset-provider-schema/commit/7136649f008298b2ebaee5bda47201c1a9dac067))

## [0.1.6](https://github.com/cysp/tflint-ruleset-provider-schema/compare/v0.1.5...v0.1.6) (2026-12-04)


### Bug fixes

* evaluate portable string operations in Terraform iterator scope ([47fd1fa](https://github.com/cysp/tflint-ruleset-provider-schema/commit/47fd1fadea4b2a27a914c23a89bb0107a63d9d05))
* preserve required rows through Terraform collection functions ([160eb42](https://github.com/cysp/tflint-ruleset-provider-schema/commit/160eb42ca46496ae7f0036d3b73e98d9366d4359))

## [0.1.5](https://github.com/cysp/tflint-ruleset-provider-schema/compare/v0.1.4...v0.1.5) (2026-12-04)


### Bug fixes

* evaluate normalized keys in their Terraform iterator scope ([790ab47](https://github.com/cysp/tflint-ruleset-provider-schema/commit/790ab47dd71b0edcc5de540333569e737c423c9e))
* follow singleton selections by the same public input ([f0f9979](https://github.com/cysp/tflint-ruleset-provider-schema/commit/f0f99799a4cde995f04320a5ca05fb799e508621))
* preserve guaranteed rows of filtered object values ([972d9e4](https://github.com/cysp/tflint-ruleset-provider-schema/commit/972d9e422e7d17fec38863c820871b205ee5386c))

## [0.1.4](https://github.com/cysp/tflint-ruleset-provider-schema/compare/v0.1.3...v0.1.4) (2026-12-04)


### Bug fixes

* check guaranteed collection elements across unknown lengths ([3b51dd8](https://github.com/cysp/tflint-ruleset-provider-schema/commit/3b51dd878fb304b960ad5e1e0e2dd2a979e24ef6))
* check guaranteed rows across protected collection lengths ([2f1cf2f](https://github.com/cysp/tflint-ruleset-provider-schema/commit/2f1cf2f4b759a9c1524e035fcb88bfb7cb66e049))
* check reachable results of protected try expressions ([c5bd156](https://github.com/cysp/tflint-ruleset-provider-schema/commit/c5bd1569b307fb596e231dcb1c551a1be771df02))
* distinguish public traversal errors from unavailable inputs ([2ff91cf](https://github.com/cysp/tflint-ruleset-provider-schema/commit/2ff91cf66ee48a0dbf812a1d030ff45c17cf78fc))
* follow fixed prefix indexes across protected sequence lengths ([3286c40](https://github.com/cysp/tflint-ruleset-provider-schema/commit/3286c4042b000c1da62be218cafc777fb9d09916))
* follow public conditionals and reversed sequences in try ([0b97f88](https://github.com/cysp/tflint-ruleset-provider-schema/commit/0b97f8808904e7c25a9c9471dc620be905d139ba))
* honor public Boolean guards for inline conversions ([d5bab60](https://github.com/cysp/tflint-ruleset-provider-schema/commit/d5bab6045e4aeb3e205b6b43727ac523a11566ef))
* preserve public membership evidence for computed lookups ([a6eed07](https://github.com/cysp/tflint-ruleset-provider-schema/commit/a6eed070ea5fa668127bb722c3cfe1567f7ed77b))
* propagate public evaluation failures through sensitive ([34ba430](https://github.com/cysp/tflint-ruleset-provider-schema/commit/34ba43096e3100b7567824d537794d5f32febda4))
* recover public membership from constructed collections ([1c16f1b](https://github.com/cysp/tflint-ruleset-provider-schema/commit/1c16f1be14973a0765b898e570182d9769c7af96))
* use public row values to validate fixed-index conversions ([12760db](https://github.com/cysp/tflint-ruleset-provider-schema/commit/12760db88a3ce557214722464de068bb88972de0))


### Documentation

* keep the installation pin current with Release Please ([b83da1a](https://github.com/cysp/tflint-ruleset-provider-schema/commit/b83da1a1d468b547ebefab76d807b8ff77108a6f))


### Build

* **deps:** bump github.com/zclconf/go-cty from 1.19.0 to 1.20.0 ([ae3a2eb](https://github.com/cysp/tflint-ruleset-provider-schema/commit/ae3a2ebc9f596f29c40a0672ac74e173bb4c7134))


### Continuous integration

* put the pinned GoReleaser binary on PATH ([c5ab970](https://github.com/cysp/tflint-ruleset-provider-schema/commit/c5ab970029e4cff9f4a3042f286fdf4c28e871eb))
* reuse cross-compiled packages and fold tidiness into unit tests ([cef8406](https://github.com/cysp/tflint-ruleset-provider-schema/commit/cef840674e5745dc99ba9c144891b882dd298028))


### Tests

* verify managed fields across protected collection lengths ([d689ea4](https://github.com/cysp/tflint-ruleset-provider-schema/commit/d689ea4a21131cd935df6da234eaf5480813f7d4))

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
