schema Documents {
    principal User {}

    resource Group {
        relations {
            member: User | Group.member
        }
    }

    resource Folder {
        relations {
            viewer: Group.member
        }

        permissions {
            read: viewer
        }
    }

    resource Document {
        relations {
            owner: User
            editor: User | Group.member
            viewer: User | Group.member
            parent: Folder
            blocked: User
        }

        permissions {
            edit: owner or editor
            read: viewer or edit or parent.read
        }
    }

    prepare Document:plan read 1000
}

policy BlockAccess {
    forbid User to * on Document

    when {
        principal in resource.blocked
    }
}
