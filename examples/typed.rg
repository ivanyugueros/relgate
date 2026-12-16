// One principal and resource type per snapshot.
schema user doc read edit
tenant tenant
limit 10000
field context.mfa bool
field context.level int
field context.now time
field resource.expires time
field principal.role string
relation group member user group#member
relation folder viewer user group#member
relation doc parent folder
relation doc editor user
relation doc viewer user group#member
relation doc blocked user
derive doc viewer editor
derive doc viewer viewer from parent
permit read_docs read doc when rel viewer and context.mfa == true
permit edit_docs edit doc when rel editor and principal.role in owner,manager and context.level >= 2
forbid blocked * doc when rel blocked or context.now >= resource.expires
