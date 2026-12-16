schema user doc read
field principal.role string
field context.mfa bool
relation group member user
relation folder viewer group#member
relation doc parent folder
relation doc editor user
relation doc blocked user
computed doc viewer
derive doc viewer editor
derive doc viewer viewer from parent
permit read_docs read doc when rel viewer and principal.role == reviewer and context.mfa == true
forbid blocked read doc when rel blocked
