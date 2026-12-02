# TFLint ruleset for provider schemas

Terraform accepts extra attributes when it converts an object to a narrower type.
This plugin reports literal keys that the managed resource's provider schema
would discard, including keys supplied by shared local values. It reads the
schemas of the providers installed in your Terraform root. [Terraform object conversion](https://developer.hashicorp.com/terraform/language/expressions/type-constraints#conversion-of-complex-types)

For example, this header in a Census custom API destination passes
`terraform validate` with `cysp/censusworkspace` v0.0.6:

```hcl
custom_headers = {
  "x-example" = {
    value     = "placeholder"
    is_secert = true
  }
}
```

Terraform plans `is_secret = false`. TFLint underlines `is_secert` and suggests
`is_secret`. The provider accepts any header name, including `"x-example"`.
[Complete fixture](testdata/census/)

## Install

Use Terraform and TFLint on your PATH. CI exercises Terraform 1.16 and 1.17 with
TFLint 0.66.0. Once a release is available, pin its version in `.tflint.hcl`. For a tag named `v0.1.0`, use:

```hcl
plugin "provider-schema" {
  enabled   = true
  source    = "github.com/cysp/tflint-ruleset-provider-schema"
  version   = "0.1.0"
  signature = "attestation"
}
```

In the Terraform root, run:

```sh
terraform init
tflint --init
tflint
```

TFLint runs `terraform providers schema -json` in that root. If the backend
stores state remotely, the lint environment may need credentials to read it.

On Terraform 1.17, if a provider source depends on a `const` input variable, give Terraform and
TFLint the same value through `TF_VAR_<name>` or a `*.auto.tfvars` file.
For a root initialized with `terraform init -var-file=custom.tfvars`, pass
the file to both tools when linting.

```sh
TF_CLI_ARGS_providers_schema="-var-file=custom.tfvars" tflint --var-file=custom.tfvars
```

To try the plugin before its first release, use the [source build](DEVELOPMENT.md#try-a-local-build).

## Rule scope

`provider_schema_discarded_object_attribute` is enabled by default. It checks
`.tf` and `.tf.json` resource arguments, including arguments inside
provider-declared nested blocks. It follows literal list and set elements and
map values. A surplus key is reportable even if its value is unknown. In
native HCL, the last assignment to a key wins. When a computed key makes
it unclear whether an earlier value survives, the rule skips its contents.

Terraform also accepts legacy block syntax for some list or set attributes.
For example, AzureRM v4.50.0 declares `azurerm_container_registry.network_rule_set`
as a list attribute. The rule checks literal `ip_rule` objects inside
`network_rule_set = [{ … }]`. It skips them inside `network_rule_set { … }`.
[AzureRM schema](https://github.com/hashicorp/terraform-provider-azurerm/blob/v4.50.0/internal/services/containers/container_registry_resource.go#L162-L202)

When every key in the object is literal, the rule suggests a close spelling
if exactly one of the nearest schema names is writable and absent. When
multiple surplus keys would receive the same suggestion, the rule reports
each of them without a hint.

The rule follows direct module-local references (`local.name`) and the arguments
of `merge`. Later arguments replace earlier values with the same key. A discarded
key supplied by a local is reported at the reference in the resource. In native
HCL, inline keys are reported where they are written. For expressions
embedded in a Terraform JSON string, the diagnostic covers the string. An
unknown argument can prevent checking a nested value that it could replace.
For a map entry with a computed key, the rule skips the value if a later merge
argument has any keys or its keys are unknown.

When a consumer deliberately accepts only part of a shared object, put a
standard TFLint annotation immediately above the reference in native HCL.

```hcl
custom_headers = {
  # tflint-ignore: provider_schema_discarded_object_attribute # This header uses only the provider-supported fields.
  example = merge(local.shared_header, { value = "example" })
}
```

The annotation suppresses all findings from this rule on the reference's line.
Other uses of the same local are checked independently. Terraform JSON supports
file-level exceptions only. [TFLint annotations](https://github.com/terraform-linters/tflint/blob/v0.66.0/docs/user-guide/annotations.md)

Input variables, selected members such as `local.headers.example`, computed keys,
comprehensions, expanded function arguments (`...`), other function results and
generated blocks remain outside the rule's scope. Ordinary argument validation
and primitive conversions remain Terraform's responsibility.

Each root inspection shares one result from `terraform providers schema -json`
across its managed resources. The plugin resolves each resource's provider local
name through the module's requirements. Aliases of a provider share its schema.
For a computed source such as `source = local.provider_source`, TFLint's
resolved address must identify the only installed provider that declares the
resource type. If two installed providers declare it, the rule skips that
resource. A literal source address selects the provider explicitly even in
that case.

When TFLint cannot evaluate a computed source or its result disagrees with
the installed provider, the rule skips resources using that source and
continues inspecting the others. Set `TFLINT_LOG=debug` for the reason.
For sources that depend on `path.cwd`, run TFLint from the initialized root.
Use `abspath(path.root)` when the source should follow the root directory.

To check literals authored inside a child module, initialize and lint that
directory as a root. TFLint suppresses those diagnostics when following module calls.

[Development and release instructions](DEVELOPMENT.md)

This ruleset is licensed under the [Mozilla Public License 2.0](LICENSE).
