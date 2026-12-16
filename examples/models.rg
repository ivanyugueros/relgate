schema user doc approve export read publish
field principal.clearance int
field resource.classification int
field context.mfa bool
relation role member user role#member
relation doc approver role#member
relation doc publisher role#member
relation group member user group#member
relation folder viewer group#member
relation doc parent folder
relation doc blocked user
computed doc viewer
derive doc viewer viewer from parent
permit approve_by_role approve doc when rel approver
permit export_by_attributes export doc when principal.clearance >= resource.classification and context.mfa == true
permit read_by_relationship read doc when rel viewer
permit publish_combined publish doc when rel publisher and rel viewer and context.mfa == true
forbid blocked * doc when rel blocked
