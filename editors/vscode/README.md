# Relgate for VS Code

Open a `.rg` policy or `.tuples` file for highlighting and snippets. Select
**Relgate Light** or **Relgate Dark** under **Preferences → Color Theme**.

## Block policies

Type `schema-block` and accept the snippet. Add a `policy` or `role`
snippet below the schema. Press **Ctrl+Space** on an action, field or
relation to list matching declarations. Use **Enter** to accept.
For example, after `principal in resource.` in the following policy,
the editor suggests `resource.viewer` from the Invoice schema.

```text
schema Billing {
    principal Employee { role: String }
    resource Invoice {
        relations { viewer: Employee }
    }
    actions Invoice { read }
    context { mfa: Boolean }
}

policy ReadInvoice {
    permit Employee to read on Invoice
    when { principal in resource.viewer and context.mfa }
}
```

Open `examples/billing.rg` for several entity types or
`examples/documents.rg` for usersets and inherited permissions.
In a role, action suggestions use the resource named before the list.

## Line policies

In a policy with a `schema`, press **Ctrl+Space** after `permit view ` to
choose a declared action. Use the arrow keys and **Enter** to accept.
Try the same after `when rel ` for resource relations or after `when `
for fields. Comparison operands respect field types. For a derivation,
complete the parent link after `from ` to see links supporting the target.

The Problems panel highlights unknown references, incompatible field
comparisons and duplicate declarations. Analysis reads the current
document only and runs entirely in memory. It shows up to 100 diagnostics
and skips schema analysis for tuple files, untyped policies and documents
over 524,288 UTF-16 code units. Use `relgate validate -policy policy.rg`
for full validation, including syntax and literal values.

## Format Document

For trusted VS Code workspaces, set `relgate.formatterPath` in your
**User Settings** to the absolute path of a trusted Relgate CLI binary.
The extension ignores workspace overrides. **Format Document** pipes
the current buffer to `relgate fmt -policy -` without using a shell.
A failed command leaves the document unchanged.

## Language server

Other editors can launch the standalone server with Node.js 20+.
Set the client language ID to `relgate` for `.rg` files and use stdio.
The server supports full document sync, diagnostics and completion.
No package install or CLI is needed for these features. From the repository
root, choose the first command for analysis or the second to add formatting.

```sh
node editors/vscode/server.js
node editors/vscode/server.js --formatter "$PWD/build/bin/relgate"
```

The optional formatter uses the same standard-input interface as VS Code.
The server accepts LSP messages up to 8 MiB with UTF-16 position offsets.
The VS Code extension uses this same analyzer directly.

## Development

From the repository root, run `make test` to build the CLI, then
`node --test editors/vscode/test/*.test.cjs` to compare suggestions and
diagnostics with the compiler. To check the UI, open `examples/typed.rg`
with the extension installed, try the keyboard steps in each theme,
then change `context.mfa` in a rule to `context.mff`. Confirm the diagnostic
underlines that token and clears after undo.

Run the keyboard smoke test from the repository root with Node 24 and
Google Chrome installed. Set `CHROME_BIN` to the Chromium executable if
Chrome is unavailable. The test uses Monaco 0.52.2 and Playwright Core
1.56.1, with browser assets served from the test dependencies.

```sh
npm ci --prefix editors/vscode/test --ignore-scripts
node editors/vscode/test/keyboard.cjs
```

For a separate desktop integration check, set `VSCODE_BIN` to the Linux
VS Code executable (tested with 1.151.0). This opens an untitled policy
in an isolated profile, checks automatic activation and completion, and
confirms the diagnostic disappears after a correction. Run with Xvfb
and xauth installed.

```sh
profile=$(mktemp -d)
xvfb-run -a "$VSCODE_BIN" --disable-gpu --disable-telemetry --disable-updates \
  --user-data-dir="$profile/data" --extensions-dir="$profile/extensions" \
  --extensionDevelopmentPath="$PWD/editors/vscode" \
  --extensionTestsPath="$PWD/editors/vscode/test/host.js"
```
