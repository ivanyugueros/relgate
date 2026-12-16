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

pub fn scoped() {
    use cedar_policy::SlotId;
    let mut policies: PolicySet = std::fs::read_to_string("examples/migration/scoped.cedar")
        .unwrap()
        .parse()
        .unwrap();
    let template = policies.templates().next().unwrap().id().clone();
    policies
        .link(
            template,
            "bound".parse().unwrap(),
            [
                (SlotId::principal(), r#"User::"2087""#.parse().unwrap()),
                (SlotId::resource(), r#"Doc::"one""#.parse().unwrap()),
            ]
            .into(),
        )
        .unwrap();
    let entities=Entities::from_json_str(r#"[{"uid":{"type":"User","id":"1042"},"attrs":{},"parents":[{"type":"Group","id":"staff"}]},{"uid":{"type":"Group","id":"staff"},"attrs":{},"parents":[{"type":"Group","id":"review"}]}]"#,None).unwrap();
    let auth = Authorizer::new();
    for user in ["1042", "2087"] {
        for action in ["read", "write", "export"] {
            for id in ["one", "two"] {
                for (flag, level) in [
                    (true, 1),
                    (true, 2),
                    (true, 5),
                    (false, 1),
                    (false, 2),
                    (false, 5),
                ] {
                    let ctx = Context::from_json_str(
                        &format!(r#"{{"mfa":{flag},"level":{level}}}"#),
                        None,
                    )
                    .unwrap();
                    let request = Request::new(
                        format!(r#"User::"{user}""#).parse().unwrap(),
                        format!(r#"Action::"{action}""#).parse().unwrap(),
                        format!(r#"Doc::"{id}""#).parse().unwrap(),
                        ctx,
                        None,
                    )
                    .unwrap();
                    let d = auth.is_authorized(&request, &policies, &entities);
                    assert!(d.diagnostics().errors().next().is_none());
                    let result = if d.decision() == Decision::Allow {
                        "allow"
                    } else {
                        "deny"
                    };
                    println!("User:{user} {action} Doc:{id} context.mfa={flag} context.level={level}|{result}");
                }
            }
        }
    }
}
