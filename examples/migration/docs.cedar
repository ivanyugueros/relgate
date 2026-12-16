permit(principal, action == Action::"read", resource is Doc);
permit(principal == User::"1042", action, resource == Doc::"one");
forbid(principal == User::"2087", action, resource);
forbid(principal, action == Action::"delete", resource == Doc::"one");
