# Membership periods

```tei
namespace organization

rule organization.department.members.periods_apart:
    organization.membership.starts_on until organization.membership.ends_on or open
    is not overlapping per organization.department.members
    for each organization.membership.person_id

rule organization.department.members.periods_apart_all:
    organization.membership.starts_on until organization.membership.ends_on
    is not overlapping per organization.department.members
```
