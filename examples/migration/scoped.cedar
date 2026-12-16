permit(principal in Group::"review", action == Action::"read", resource is Doc) when { context.mfa == true && context.level >= 2 || context.level >= 5 };
forbid(principal is User, action, resource == Doc::"two") unless { context.level >= 5 };
permit(principal == ?principal, action == Action::"write", resource == ?resource);
