# TFLint ruleset for provider schemas

Terraform accepts extra attributes when it converts an object to a narrower type.
This plugin reports keys that the managed resource's provider schema would
discard, including keys supplied by locals, variables and generated objects. It reads the
schemas of the providers installed in your Terraform root. [Terraform object conversion](https://developer.hashicorp.com/terraform/language/expressions/type-constraints#conversion-of-complex-types)

An opt-in rule also checks object types declared in Terraform configuration.
[Terraform type conversions](#terraform-type-conversions)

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
TFLint 0.66.0. Pin the published plugin in `.tflint.hcl`. To build it from
source, follow the [local build instructions](DEVELOPMENT.md#try-a-local-build).

```hcl
plugin "provider-schema" {
  enabled   = true
  source    = "github.com/cysp/tflint-ruleset-provider-schema"
  version   = "0.1.11" # x-release-please-version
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

## Rule scope

`provider_schema_discarded_object_attribute` is enabled by default. It checks
managed resource arguments in `.tf` and `.tf.json`. It compares the object
reaching each argument with the installed provider's target type. A known
surplus key is reportable even when the key's value is unknown or sensitive.

For example, if `local.delivery.internal` contains `{ ommitted = true }`, a Contentful
field built with `merge(local.subtitle, local.delivery.internal)` loses
`ommitted`. TFLint reports it at `local.delivery.internal` and suggests
`omitted`. Correcting the key changes the planned field from `omitted = false`
to `omitted = true`. [Contentful fixture](testdata/contentful/)

The rule follows object members and collection indexes. It also uses the values
TFLint can establish for input variables, function calls, comprehensions and
conditional expressions. Supply the inputs used by the configuration you want
to lint. When a selector is unknown, the rule can report a surplus key shared by
every possible selection. It skips keys that occur in only some alternatives.
A singleton object indexed by the public input that supplied its key selects
its sole row on every successful evaluation. The rules also recognize
`lookup`, a singleton constructed with `zipmap([key], [row])`, and the same
input normalized by `lower` on both sides, including through local aliases.
For a singleton object constructor with a public input key, `values` returns
one row on every successful evaluation. Both `one(values(local.by_key))` and
`values(local.by_key)[0]` can therefore identify the row before the key is
bound. For an unbound nullable key, a caught explicit conversion can skip it.
A later assignment or `merge` argument can replace an entire nested value.
The same precedence applies when a list or tuple supplies the final arguments
to `merge` through `...`.

For list and set conversions, both rules can check a row that is present
even when its index depends on an unknown input. This includes a surviving
iteration of a filtered tuple and a tuple passed to `concat` beside a list
of unknown length. For `values({ for … })` with a partial filter, distinct
public output keys establish the order. A required row after an optional row
can be checked in the collection even when its index is unknown.
`reverse` preserves these required rows and reverses their order. A fixed
index can select a row only when every preceding position after reversal is
also fixed. An explicit collection conversion needs compatible values for
the optional rows as well. A tuple target additionally requires the exact
length and a valid conversion at every declared position.
A full splat such as `[*].field` can project the same member from each
surviving row. Grouped comprehensions preserve input order within each
public group. `flatten` visits `values(groups)` in key order, including
through nested tuple constructors.
A partially known set can establish a required row while its iteration order
is still uncertain. A filter such as `one([for f in fields : f if f.id == "a"])`
can select a row when it is the only possible match. When all surviving rows
have fixed public values and order, the complete tuple can supply `join`,
`jsonencode`, `tolist`, equality and length checks. For example, filtering a required
`"status"` and an optional `"byline"` for `id == "status"` yields the
one-element tuple `["status"]`. A filtered-out row does not evaluate its
body. An error in a surviving body or its filter can still select a `try`
fallback. A required row proves the sequence is nonempty even when another
member's presence or position remains unresolved.
When every possible set member is a known public string, `setunion` retains
a required member from any operand. `setintersection` requires it in every operand, and
`setsubtract` requires it on the left and excludes every possible match on
the right. A fixed list or tuple of operands passed with `...` supplies the
same evidence as positional arguments. An empty numeric set can unify with a
string operand, including when its type comes from `convert([], set(number))`.
A `for` expression visits those strings in lexical order, so multiple
required members still bound the projected length even when their bodies
produce the same value. `contains` can
decide a public string is required or absent. The required and possible counts
bound `length`, so a comparison can select a branch when the whole interval
gives the same answer. `anytrue` and `alltrue` can use a required Boolean
or agreement among every possible row to establish a public result. Each
possible element must also convert to Boolean.
`sort(tolist(...))` also establishes the string order. An optional earlier
member can still move the row at a fixed index. When a member is protected,
unresolved, null or requires element coercion, these bounds are unavailable.
Lists of the same known type also preserve their elements.
When `concat` could coerce the elements first, the rules need the resulting
value. For example, concatenating a numeric list and a recovered list of
strings can convert the numbers to strings before an equality comparison. Correcting a discarded key can change the number of distinct elements
in a Terraform set. [List and set fixture](testdata/contentful/required_elements/main.tf)

For a comprehension, the rule checks the body of each element it can establish
survives the filter. For a filter that depends on one unbound public Boolean,
the complete projected value can also establish the result. For example,
guards `var.pick` and `!var.pick` can select the same row under either
binding. A list or set can also lose a key from a row that moves between
positions. The projected tuples determine which rows survive each successful
binding. A fixed index still needs evidence for its own position. Local
definitions use module scope even inside an iterator named `var` or `local`.
The check uses locally evaluable expressions, accounts for null when permitted,
and places a shared finding at the comprehension or its use.
[Complementary filter fixture](testdata/contentful/complementary_filters/main.tf)

The rule follows nested `merge` calls in the comprehension body. If only
TFLint can evaluate the filter, the result can establish that an element exists
while leaving its original iterator value unknown.

Terraform defers `uuid`, `timestamp` and `bcrypt` until apply. A value TFLint
samples from one of these functions cannot establish a discarded key, a merge
winner or an instance. The rule also treats results of `templatefile` and
`templatestring` as unknown because the rendered template can call these
functions. Independently authored keys can still be checked.

For repeated resources and dynamic blocks, a finding needs at least one
instance that would lose the key. Zero instances produce no finding. An unknown
repetition count can prevent the rule from establishing that an instance exists.
For a resource or module call, a concrete public Boolean binding that makes
the entire declaration empty can also establish that its body is optional.
The check evaluates the repetition expression, including the collection passed
to a count of the form `length(...)`. It includes null for nullable inputs.
It defers this proof in roots with custom variable validations, which may
exclude a binding through a reference to another input.
Terraform exposes the instance indexes of a directly sensitive resource count.
The rule can use those indexes when checking the corresponding arguments.
The rule also checks nested arguments inside provider-declared blocks and
Terraform's legacy block syntax for eligible list or set attributes.

The rule uses TFLint's expanded argument values for expressions such as
`jsondecode(each.value)`. TFLint 0.66 expands resources before merging override
files. The rule uses an expanded value when its source and instance still match
the effective declaration. If an override replaces the repetition or TFLint
withholds an argument, a function of an iterator can remain unresolved.

In native HCL, the diagnostic points to the inline key, the reference supplying
it, or the consuming expression when evaluation alone reveals the key. For an
expression embedded in a Terraform JSON string, the diagnostic covers that
string. Repeated instances produce one finding per discarded key at the same
source location. If a sensitive or ephemeral input selects an object, a
finding needs a name and location shared by every possible selection. A
protected value stored under a public key, including in an object generated
by a comprehension, leaves the key eligible for a finding.
A public index can establish which `try` argument supplies the object, including
when an object uses computed key names, a `for` expression builds the
collection, or `merge` expands a public argument sequence with `...`. A
public conditional and `reverse` can also preserve evidence of a missing member.
A sensitive value under a different key leaves membership public. A sibling
expression that can fail may still change which argument succeeds. If a protected
input can make an argument fail, the rule checks keys shared by every
reachable result. An argument after a guaranteed success cannot affect
the finding. When every reachable argument could fail, the rule skips the call.
When a selector can take several known values, the rules check a key shared
by every successful `try` or `lookup` result. Tuple and object constructors
retain these alternatives when their children are selected or projected.
A whole-list conversion can check a public row present in every possible
sequence, even when the alternatives place the row at different indexes.
For `coalescelist`, a finding must survive in each possible first nonempty
list or tuple. Terraform still evaluates later arguments and unused lookup defaults. A nullable Boolean guard
can fail on null while its two successful selections still share the same
discarded attribute at a declared or provider boundary. If a failure could
bypass an explicit conversion, the finding needs evidence that it succeeds.

When all keys are known, the rule suggests a close spelling if exactly one of
the nearest schema names is writable and absent. If multiple surplus keys would
receive the same suggestion, the rule reports each without a hint.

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

The rule checks conversion at managed resource arguments. A typed variable or an
earlier expression can already have removed a key before the argument receives
the object. Terraform handles ordinary argument validation and primitive
conversions.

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

The provider rule inspects resources in the directory being linted. To check a
resource inside a child module, initialize and lint the child as a root. A run
from the parent does not trace the child's resource arguments back to a caller
input. The [declared-type rule](#terraform-type-conversions) can check the
conversion at the module call itself.

## Terraform type conversions

Enable `provider_schema_discarded_typed_object_attribute` to warn when Terraform
converts a wider object to an object type declared in configuration. The
variable, output or expression supplies the target type, so this rule can run
in a root with no installed providers. Its separate warning lets teams decide
whether to flag deliberate projections at module interfaces independently of
errors at provider arguments. With a local build of this plugin, add the
following to `.tflint.hcl`.

```hcl
rule "provider_schema_discarded_typed_object_attribute" {
  enabled = true
}
```

To check declared types alone, run
`tflint --only=provider_schema_discarded_typed_object_attribute`. This also
works in a root whose managed resources use providers you have yet to install.

For example, this default silently plans `var.gallery_options.omitted = false`.
The warning points to `ommitted`. Correcting it to `omitted` changes the value
to `true`.

```hcl
variable "gallery_options" {
  type    = object({ omitted = optional(bool, false) })
  default = { ommitted = true }
}
```

The rule checks variable defaults, defaults inside `optional(type, default)`,
module call arguments, typed outputs and explicit `convert(value, type)` calls.
It follows object elements inside lists, sets, tuples and maps. A map accepts
arbitrary keys, and an absent optional attribute takes its declared default.
A surplus key can produce a warning even when there is no close spelling.

For an explicit `convert` on the right of `&&` or `||`, the rule skips the
call when a public left operand already decides the result, as in
`false && ...` or `true || ...`. It checks conversions in the guard itself.
An unknown or protected guard leaves the right operand eligible for a finding.

In a native comprehension, the rule can evaluate `lookup` and string
operations with the current iterator binding. For example, it can check
`local.flags[lower(key)]` or an object key built with `trimspace(key)` or
`format("%sled", key)` for each surviving iteration. It also handles `chomp`,
`indent`, `join`, `split`, `trim`, `trimprefix` and `trimsuffix`.
Local evaluation of `format`, `lower`, `upper`, `title`, `substr` and `strrev`
requires known scalar arguments with ASCII text to reproduce the result.
Terraform and the plugin can use different Unicode tables for case mapping
and grapheme boundaries. If local evaluation withholds the result,
the rule also leaves open whether the call succeeds. For example, it can
withhold an unbound finding guarded by `can(format("%s", local.token))`
when the possible tokens contain Unicode text. A concrete binding can let
TFLint evaluate the original expression.
Other calls, including `replace`, regular expressions and `formatlist`,
depend on what TFLint can evaluate in the enclosing expression.

In a Terraform JSON string, TFLint 0.66 can evaluate the whole expression.
For an embedded `convert(var.options, ...)`, the plugin may have no separate
value for `var.options` before conversion and can miss a surplus key. A
literal object or a local with an independently evaluable definition can
still supply the key. The warning covers the enclosing JSON string.

A similar limit applies inside repeated resources. For example, in
`convert(jsondecode(each.value), ...)` the host can supply the converted
resource argument while the decoded object and its original keys remain
unavailable. In a `try` expression, the rule follows a fallback when it can
establish that the preceding argument failed. If TFLint cannot evaluate an
operation and the cause is unknown, the fallback may go unchecked. When a
protected input can select between objects, each possible object must also
be compatible with the declared type. This also applies to a row at a
publicly fixed index. If a sensitive string in that row must convert to a
Boolean, the rule skips the warning because success depends on its contents.
If the target accepts the string directly, an independent surplus key can
still be reported.

For a list or set whose length depends on a sensitive input, a finding
needs a row present for either choice and evidence that every possible row
converts to the element type. An optional row with an invalid field can
therefore suppress a warning on a different, unconditional row. A public
attribute name or fixed tuple index can select these rows through a local.
An index into a `concat` or filtered tuple can also identify a row before
the first segment of uncertain length. For example,
`concat([local.field], local.optional)[0]` always selects `local.field`
when the operands evaluate successfully. With the operands reversed, the
first row can depend on whether `local.optional` is empty.

When an unbound input can change which error `try` catches or whether
`can` succeeds, a value folded by TFLint can describe only one binding.
For example, if a recovered local can select a healthy row,
`element([local.row], 0)` cannot establish a discarded key unique to the
other row. The rule can evaluate pure functions such as `element`, `slice`
and `zipmap` across up to 32 combinations of public alternatives. Fixed
positions can survive an unknown sibling. Known collection lengths can
also bound a comparison across the possible rows.

For an inline `.tf.json` interpolation, TFLint can evaluate the entire JSON
string, but the SDK cannot separately evaluate its decoded HCL subexpressions.
If a nullable variable occurs only inside the interpolation, an unset input
and a concrete binding can yield the same folded host result. The rule skips
a finding that depends on distinguishing them. Moving the selection into a
native `.tf` local makes its variable reference independently evaluable.

An expression can supply the same value whenever it succeeds and still fail
for another binding. For example, `var.pick ? 0 : 0` fails when `pick` is
null. A public comparison such as `var.pick == true` yields a Boolean even
when `pick` is null. For an explicit `convert`, the rule considers whether
an operand error can bypass the conversion through `can` or `try`. A variable
declared `nullable = false` supplies the non-null guarantee even when
wrapped in `sensitive`. [Protected-length fixture](testdata/protected_length/main.tf)

Some functions, such as `uuid()`, produce their value at apply time. A
literal key beside `uuid()` can still be checked. A shared apply-time choice
can change two string sets while leaving a public member in their intersection.
The rule can diagnose a discarded key on that member, or on a fixed field
beside the deferred collection. When an operand combines
that call with another operation, such as `tonumber(var.text) + length(uuid())`,
the rule may have too little evidence that the operand produced a value.
A valid conversion can then go unreported.

The rule also checks each assignment in `terraform.tfvars`, `terraform.tfvars.json`
and `*.auto.tfvars[.json]`. Add `var_files = ["staging.tfvars"]` to the rule
block to inspect additional files. Relative paths start at the Terraform root.
A warning describes what that assignment would lose if used. A higher-precedence
input can supply a different value for the plan. TFLint exposes no source range
for a command-line or environment assignment. TFLint 0.66 reads ignore
annotations from module configuration files only. An ignore comment in a
variable file leaves that assignment's warning active.

Run TFLint in the module that owns the expression. For a module call the rule
reads the child module's declared variable types and reports at the argument
in the caller. Local relative sources can be read directly. For other sources,
initialize the root so the installed module and its manifest are available.
For a literal source such as a GitHub shorthand, the rule can use
`terraform modules -json` to match the address Terraform installed. An
uninstalled module elsewhere in the tree can prevent that lookup.
An unresolved source, unmatched installation or unknown instance can leave a
call unchecked. To check declarations inside the child, lint its directory as
a root. A TFLint annotation at a use site can suppress an intentional
projection in a module configuration file.

[Development and release instructions](DEVELOPMENT.md)

This ruleset is licensed under the [Mozilla Public License 2.0](LICENSE).
