// Editors can read. A document inherits viewers from its folder.
derive doc viewer editor
derive doc viewer viewer from parent
permit read_docs read doc when rel viewer and principal.tenant == resource.tenant and context.mfa == true
forbid blocked * doc when rel blocked
