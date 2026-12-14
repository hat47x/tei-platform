```tei
namespace organization

rule organization.membership.periods_do_not_overlap:
	organization.membership.starts_on until organization.membership.ends_on
		is not overlapping per organization.department.members
```
