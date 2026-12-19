"""Generate independent decision oracles for multi-entity .rg and JSON v3."""
import json
from pathlib import Path
import subprocess
from tempfile import TemporaryDirectory

CLI = "build/bin/relgate"
rows = []


def emit(source, tuples, checks):
    """Check CLI conversion and preserve the original text for native parsers."""
    with TemporaryDirectory() as work:
        policy = Path(work, "policy.rg")
        grants = Path(work, "grants.tuples")
        snapshot = Path(work, "snapshot.json")
        policy.write_text(source)
        grants.write_text(tuples)

        def encode():
            return json.loads(subprocess.check_output(
                [CLI, "to-json", "-policy", policy, "-tuples", grants]))

        doc = encode()
        assert doc["version"] == "3" and doc["tokens"]
        snapshot.write_text(json.dumps(doc))
        policy.write_bytes(subprocess.check_output([CLI, "to-policy", "-json", snapshot]))
        grants.write_bytes(subprocess.check_output([CLI, "to-tuples", "-json", snapshot]))
        assert encode() == doc, f"v3 conversion changed the policy or grants in {source}"

    # The shared runners split records on pipes. Escape type unions in each format.
    assert not any(c in source for c in "~;")
    text = source.strip().replace("\n", ";").replace("|", "~")
    data = tuples.strip().replace("\n", ";")
    encoded = json.dumps(doc, separators=(",", ":")).replace("|", r"\u007c")
    for check in checks:
        assert len(check.split("|")) == 6
        rows.extend([f"{text}|{data}|{check}", f"json:{encoded}||{check}"])


def example(name):
    return tuple(Path(f"examples/{name}.{ext}").read_text() for ext in ("rg", "tuples"))


billing, assignments = example("billing")
subprocess.run([CLI, "test", "-policy", "examples/billing.rg", "-tuples",
                "examples/billing.tuples", "examples/billing.tests"], check=True)
sample = json.loads(subprocess.check_output([
    CLI, "evaluate", "-policy", "examples/billing.rg", "-tuples", "examples/billing.tuples",
    "examples/invoice.json",
]))
assert sample["Allowed"] and sample["Permits"] == ["ApproveInvoice"] and not sample["Error"]
invoice = "Invoice:2026-001"
payment = "Payment:927"
request = f"Employee:1042 approve {invoice}"
attrs = "principal.department=finance principal.suspended=false resource.department=finance context.mfa=true"
approval = f"{request}|{attrs} resource.amount="
checks = [
    f"{approval}8500.75|allow|ApproveInvoice||",
    f"{approval}10000.000000|allow|ApproveInvoice||",
    f"{approval}10000.000001|deny|||",
    f"{approval}9223372036854.775807|deny|||",
    f"{approval}-9223372036854.775808|allow|ApproveInvoice||",
    f"{approval.replace('suspended=false', 'suspended=true')}8500|deny|ApproveInvoice|SuspendedEmployees|",
    f"{approval.replace('resource.department=finance', 'resource.department=sales')}8500|deny|||",
    f"{approval.replace('mfa=true', 'mfa=false')}8500|deny|||",
    f"{approval.replace('1042', '2087')}8500|deny|||",
    f"{request}|{attrs}|deny|||missing attribute",
    f"Employee:1042 read {invoice}|principal.suspended=false principal.role=FinanceManager|allow|role_FinanceAnalyst_Invoice_read||",
    f"Employee:1042 read {invoice}|principal.suspended=false principal.role=Visitor|deny|||",
    f"Employee:1042 read {invoice}|principal.suspended=false principal.__role=FinanceManager|deny|||",
    f"Employee:1042 read {payment}|principal.suspended=false principal.role=FinanceManager|allow|role_FinanceManager_Payment_read||",
    f"Employee:1042 read {payment}|principal.suspended=true principal.role=FinanceManager|deny|role_FinanceManager_Payment_read|SuspendedEmployees|",
    f"Employee:1042 read {payment}|principal.suspended=false principal.role=FinanceAnalyst|deny|||",
    f"Employee:2087 read {invoice}|principal.suspended=false principal.role=FinanceAnalyst|allow|role_FinanceAnalyst_Invoice_read,ReadAssignedInvoice||",
    f"ServiceAccount:ledger read {invoice}||allow|ReadAssignedInvoice||",
    f"ServiceAccount:worker read {invoice}|principal.role=FinanceManager|deny|||",
    f"ServiceAccount:worker approve {invoice}||deny|||",
    f"ServiceAccount:worker process {payment}|principal.application=settlement context.timestamp=100 resource.expires=101|allow|ProcessPayment||",
    f"ServiceAccount:worker process {payment}|principal.application=settlement context.timestamp=101 resource.expires=101|deny|||",
    f"ServiceAccount:worker process {invoice}||deny|||invalid request",
    f"Unknown:1042 read {invoice}||deny|||invalid request",
    "Employee:1042 read Bill:2026-001||deny|||invalid request",
]
for invalid in ("1.0000001", "9223372036854.775808", "-9223372036854.775809", "00.5", "1e2", ".1", "5."):
    checks.append(f"{approval}{invalid}|deny|||invalid attribute")
emit(billing, assignments, checks)

documents, graph = example("documents")
read = "User:1042 read Document:plan"
for source in (documents, documents.replace("prepare Document:plan read 1000", "")):
    emit(source, graph, [
        "User:1042 read Folder:reports||allow|perm_Folder_read||",
        f"{read}||allow|perm_Document_read||",
        "User:1042 edit Document:plan||deny|||",
        "User:2087 edit Document:plan||allow|perm_Document_edit||",
        "User:2087 read Document:plan||allow|perm_Document_read||",
        "User:3010 read Document:plan||deny|perm_Document_read|BlockAccess|",
        "User:4110 read Document:plan||allow|perm_Document_read||",
        "User:4110 edit Document:plan||deny|||",
        "User:1042 read Group:research||deny|||invalid request",
    ])
    removed = graph.replace("User:1042 member Group:research\n", "")
    assert removed != graph
    emit(source, removed, [f"{read}||deny|||", "User:2087 read Document:plan||allow|perm_Document_read||"])

# A tightly scoped wildcard must ignore actions absent on other resources.
emit("""schema Review {
    principal Agent { level: Integer }
    resource Claim { amount: Decimal }
    resource Note {}
    actions Claim { approve }
    actions Note { edit }
    context { ceiling: Decimal }
    tenant org
    limit 1000
}
policy ReviewClaim {
    permit Agent to approve on *
    when { principal.level in [2, 3] and resource.amount <= context.ceiling or resource.amount < 0.01 }
}""", "", [
    "Agent:1 approve Claim:1|principal.org=x resource.org=x principal.level=2 resource.amount=1.5 context.ceiling=1.50|allow|ReviewClaim||",
    "Agent:1 approve Claim:1|principal.org=x resource.org=x principal.level=1 resource.amount=0.01 context.ceiling=1|deny|||",
    "Agent:1 approve Claim:1|principal.org=x resource.org=x principal.level=1 resource.amount=0.009999 context.ceiling=1|allow|ReviewClaim||",
    "Agent:1 approve Claim:1|principal.org=x resource.org=y|deny|||tenant mismatch",
    "Agent:1 edit Note:1|principal.org=x resource.org=x|deny|||",
])

# Replay the original role.member, tenant-independent and combined decisions
# against the automatic migration, including cases with matching forbids.
migrated = subprocess.check_output([
    CLI, "migrate", "-policy", "examples/models.rg", "-tuples", "examples/models.tuples",
], text=True)
model_cases = [case for case in Path("tests/models.txt").read_text().splitlines()
               if case and not case.startswith("//")]
emit(migrated, Path("examples/models.tuples").read_text(), model_cases)

# A matching permit alone must never escape an exhausted budget.
emit("""schema Budget {
    principal Employee {}
    resource Report {}
    actions Report { read }
    limit 1
}
policy View { permit Employee to read on Report }
policy Block { forbid Employee to read on Report }
""", "", ["Employee:1042 read Report:plan||deny|||evaluation limit"])

# "or" is a valid permission name when followed by a colon.
emit("""schema Names {
    principal User {}
    resource Doc {
        relations { owner: User }
        permissions { read: owner or: owner }
    }
}""", "User:1 owner Doc:1", [
    "User:1 or Doc:1||allow|perm_Doc_or||",
    "User:2 read Doc:1||deny|||",
])

Path("build/blocks.txt").write_text("\n".join(rows) + "\n")
print(f"{len(rows)} block syntax and JSON v3 cases per engine")
