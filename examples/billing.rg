schema Billing {
    principal Employee {
        department: String
        role: String
        suspended: Boolean
    }

    principal ServiceAccount {
        application: String
    }

    resource Invoice {
        amount: Decimal
        department: String

        relations {
            approver: Employee
            viewer: Employee | ServiceAccount
        }
    }

    resource Payment {
        expires: DateTime
    }

    actions Invoice {
        read
        approve
    }

    actions Payment {
        read
        process
    }

    context {
        mfa: Boolean
        timestamp: DateTime
    }
}

role FinanceAnalyst {
    permissions {
        Invoice: [read]
    }
}

role FinanceManager {
    inherits FinanceAnalyst

    permissions {
        Payment: [read]
    }
}

policy ReadAssignedInvoice {
    permit * to read on Invoice

    when {
        principal in resource.viewer
    }
}

// Read access alone never authorizes approval.
policy ApproveInvoice {
    permit Employee to approve on Invoice

    when {
        principal in resource.approver
        and principal.department == resource.department
        and resource.amount <= 10000
        and context.mfa
    }
}

policy ProcessPayment {
    permit ServiceAccount to process on Payment

    when {
        principal.application == settlement
        and context.timestamp < resource.expires
    }
}

policy SuspendedEmployees {
    forbid Employee to * on *

    when {
        principal.suspended
    }
}
