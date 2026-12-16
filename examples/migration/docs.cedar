permit(principal, action == Action::"read", resource is Doc);
permit(principal == User::"alice", action, resource == Doc::"one");
forbid(principal == User::"bob", action, resource);
forbid(principal, action == Action::"delete", resource == Doc::"one");
