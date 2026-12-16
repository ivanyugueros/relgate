schema user doc blocked public read reader
field context.mfa bool
permit fga_1 blocked doc when resource == doc:one and context.mfa == false and principal in user:2087
permit fga_2 blocked doc when resource == doc:one and context.mfa == true and principal in user:2087
permit fga_3 public doc when resource == doc:one and context.mfa == false
permit fga_4 public doc when resource == doc:one and context.mfa == true
permit fga_5 read doc when resource == doc:one and context.mfa == false and principal notin user:2087
permit fga_6 read doc when resource == doc:one and context.mfa == true and principal notin user:2087
permit fga_7 read doc when resource == doc:two and context.mfa == false and principal in user:1042
permit fga_8 read doc when resource == doc:two and context.mfa == true and principal in user:1042,user:2087
permit fga_9 reader doc when resource == doc:two and context.mfa == false and principal in user:1042
permit fga_10 reader doc when resource == doc:two and context.mfa == true and principal in user:1042,user:2087
