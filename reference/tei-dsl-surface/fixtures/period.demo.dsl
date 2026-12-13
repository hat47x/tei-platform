namespace hr

data Membership
  attribute startsOn std.date
  attribute endsOn std.date

rule hr.membership.period_in_order
  hr.membership.starts_on is not after hr.membership.ends_on if present

rule hr.membership.period_strict
  attribute hr.membership.starts_on
  compared hr.membership.ends_on
  is not-after
