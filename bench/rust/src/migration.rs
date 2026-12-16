use cedar_policy::{Authorizer, Context, Decision, Entities, PolicySet, Request};

pub fn run() {
    let policies: PolicySet = std::fs::read_to_string("examples/migration/docs.cedar")
        .unwrap()
        .parse()
        .unwrap();
    let auth = Authorizer::new();
    let entities = Entities::empty();
    for user in ["1042", "2087", "3091"] {
        for action in ["read", "write", "delete"] {
            for (kind, id) in [("Doc", "one"), ("Doc", "two"), ("Folder", "one")] {
                let request = Request::new(
                    format!(r#"User::"{user}""#).parse().unwrap(),
                    format!(r#"Action::"{action}""#).parse().unwrap(),
                    format!(r#"{kind}::"{id}""#).parse().unwrap(),
                    Context::empty(),
                    None,
                )
                .unwrap();
                let result = auth.is_authorized(&request, &policies, &entities);
                assert!(result.diagnostics().errors().next().is_none());
                let decision = if result.decision() == Decision::Allow {
                    "allow"
                } else {
                    "deny"
                };
                println!("User:{user} {action} {kind}:{id}|{decision}");
            }
        }
    }
}
